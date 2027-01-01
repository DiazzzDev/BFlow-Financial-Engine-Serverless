//go:build integration

package parity

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

type qDHTTPHandler interface {
	Handle(context.Context, events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error)
}

func assertQDEndpointParity(t *testing.T, handler qDHTTPHandler, method, path, routeKey, query, body, subject string, pathParameters map[string]string, headers map[string]string, normalize ...func(map[string]any)) (http.Header, events.APIGatewayV2HTTPResponse) {
	t.Helper()
	baseURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	issuer, clientID, keyPath := os.Getenv("PARITY_ISSUER_URI"), os.Getenv("PARITY_CLIENT_ID"), os.Getenv("PARITY_PRIVATE_KEY_PATH")
	if baseURL == "" || issuer == "" || clientID == "" || keyPath == "" {
		t.Fatal("isolated monolith and test token configuration are required")
	}
	privateKey, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read isolated test signing key: %v", err)
	}
	token, err := SignAccessToken(privateKey, issuer, subject, clientID, time.Now())
	if err != nil {
		t.Fatalf("sign synthetic access token: %v", err)
	}
	requestURL := baseURL + path
	if query != "" {
		requestURL += "?" + query
	}
	monolithRequest, err := http.NewRequest(method, requestURL, strings.NewReader(body))
	if err != nil {
		t.Fatalf("create monolith request: %v", err)
	}
	monolithRequest.Header.Set("Authorization", "Bearer "+token)
	monolithRequest.Header.Set("Accept-Language", "en")
	monolithRequest.Header.Set("X-Forwarded-For", parityTestSourceIP(method, path, subject))
	if body != "" {
		monolithRequest.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		monolithRequest.Header.Set(name, value)
	}
	monolithResponse, err := (&http.Client{Timeout: 20 * time.Second}).Do(monolithRequest)
	if err != nil {
		t.Fatalf("call monolith %s %s: %v", method, path, err)
	}
	defer monolithResponse.Body.Close()
	monolithBody, err := io.ReadAll(monolithResponse.Body)
	monolithCookies := monolithResponse.Header.Values("Set-Cookie")
	if err != nil {
		t.Fatalf("read monolith %s %s response status=%d content_length=%d transfer_encoding=%v headers=%v partial_body=%q: %v", method, path, monolithResponse.StatusCode, monolithResponse.ContentLength, monolithResponse.TransferEncoding, monolithResponse.Header, monolithBody, err)
	}
	eventHeaders := map[string]string{"accept-language": "en"}
	if body != "" {
		eventHeaders["content-type"] = "application/json"
	}
	eventHeaders["x-forwarded-for"] = parityTestSourceIP(method, path, subject)
	for name, value := range headers {
		eventHeaders[strings.ToLower(name)] = value
	}
	claims := map[string]string{"sub": subject, "token_use": "access", "client_id": clientID}
	event := events.APIGatewayV2HTTPRequest{
		Version: "2.0", RouteKey: routeKey, RawPath: path, RawQueryString: query,
		PathParameters: pathParameters, Headers: eventHeaders, Body: body,
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey:   routeKey,
			HTTP:       events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: path},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: claims}},
		},
	}
	goResponse, err := handler.Handle(context.Background(), event)
	if err != nil {
		t.Fatalf("call Go %s %s: %v", method, path, err)
	}
	if goResponse.StatusCode != monolithResponse.StatusCode {
		t.Fatalf("HTTP status differs for %s %s: monolith=%d Go=%d monolith_body=%s Go_body=%s", method, path, monolithResponse.StatusCode, goResponse.StatusCode, monolithBody, goResponse.Body)
	}
	if !reflect.DeepEqual(normalizeParityCookies(monolithCookies), normalizeParityCookies(goResponse.Cookies)) {
		t.Fatalf("Set-Cookie headers differ for %s %s: monolith=%v Go=%v", method, path, normalizeParityCookies(monolithCookies), normalizeParityCookies(goResponse.Cookies))
	}
	if len(monolithBody) == 0 && goResponse.Body == "" {
		return monolithResponse.Header, goResponse
	}
	var monolithJSON, goJSON map[string]any
	if err := json.Unmarshal(monolithBody, &monolithJSON); err != nil {
		t.Fatalf("decode monolith response: %v", err)
	}
	if err := json.Unmarshal([]byte(goResponse.Body), &goJSON); err != nil {
		t.Fatalf("decode Go response: %v", err)
	}
	delete(monolithJSON, "timestamp")
	delete(goJSON, "timestamp")
	normalizeValidationOrder(monolithJSON)
	normalizeValidationOrder(goJSON)
	for _, normalizeResponse := range normalize {
		normalizeResponse(monolithJSON)
		normalizeResponse(goJSON)
	}
	if !reflect.DeepEqual(monolithJSON, goJSON) {
		monolithBody, _ = json.Marshal(monolithJSON)
		goBody, _ := json.Marshal(goJSON)
		t.Fatalf("JSON differs for %s %s:\nmonolith: %s\nGo:       %s", method, path, monolithBody, goBody)
	}
	return monolithResponse.Header, goResponse
}

func parityTestSourceIP(method, path, subject string) string {
	key := sha256.Sum256([]byte(method + "\x00" + path + "\x00" + subject))
	return fmt.Sprintf("198.51.%d.%d", key[0], key[1])
}

func normalizeValidationOrder(response map[string]any) {
	if response["code"] != "VALIDATION_ERROR" {
		return
	}
	issues, ok := response["errors"].([]any)
	if !ok {
		return
	}
	sort.SliceStable(issues, func(left, right int) bool {
		leftIssue := issues[left].(map[string]any)
		rightIssue := issues[right].(map[string]any)
		if leftIssue["field"] != rightIssue["field"] {
			return leftIssue["field"].(string) < rightIssue["field"].(string)
		}
		if leftIssue["code"] != rightIssue["code"] {
			return leftIssue["code"].(string) < rightIssue["code"].(string)
		}
		return leftIssue["message"].(string) < rightIssue["message"].(string)
	})
	parts := make([]string, 0, len(issues))
	for _, value := range issues {
		issue := value.(map[string]any)
		parts = append(parts, issue["field"].(string)+": "+issue["message"].(string))
	}
	response["message"] = strings.Join(parts, ", ")
}

func normalizeParityCookies(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		parts := strings.Split(value, ";")
		if len(parts) == 0 {
			continue
		}
		cookie := strings.TrimSpace(parts[0])
		attributes := make([]string, 0, len(parts)-1)
		for _, part := range parts[1:] {
			attribute := strings.ToLower(strings.TrimSpace(part))
			if attribute == "" || strings.HasPrefix(attribute, "expires=") {
				continue
			}
			attributes = append(attributes, attribute)
		}
		sort.Strings(attributes)
		result = append(result, cookie+";"+strings.Join(attributes, ";"))
	}
	sort.Strings(result)
	return result
}
