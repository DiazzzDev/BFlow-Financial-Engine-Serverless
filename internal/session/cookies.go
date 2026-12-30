package session

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func sessionResponse(status int, body any, cookies []string) events.APIGatewayV2HTTPResponse {
	response := events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers:    map[string]string{"cache-control": "no-store"},
		Cookies:    cookies,
	}
	if body != nil && status != http.StatusNoContent {
		encoded, err := json.Marshal(body)
		if err == nil {
			response.Body = string(encoded)
			response.Headers["content-type"] = "application/json"
		}
	}
	return response
}

func sessionFailure(status int, message, path string, cookies []string) events.APIGatewayV2HTTPResponse {
	return sessionResponse(status, httpx.Failure(message, path, ""), cookies)
}

type fieldValidation struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func sessionValidationFailure(path string, issues []fieldValidation) events.APIGatewayV2HTTPResponse {
	messages := make([]string, 0, len(issues))
	for _, issue := range issues {
		messages = append(messages, issue.Field+": "+issue.Message)
	}
	envelope := httpx.Failure(strings.Join(messages, ", "), path, "VALIDATION_ERROR")
	envelope.Errors = issues
	return sessionResponse(http.StatusBadRequest, envelope, nil)
}

func sessionCookie(name, value, path string, maxAge time.Duration, secure bool) string {
	seconds := int64(maxAge / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	secureValue := ""
	if secure {
		secureValue = "; Secure"
	}
	return fmt.Sprintf("%s=%s; Path=%s; Max-Age=%d; HttpOnly%s; SameSite=Lax", name, value, path, seconds, secureValue)
}

func clearSessionCookies(prefix string, secure bool) []string {
	sessionPath, restorePath := sessionCookiePaths(prefix)
	return []string{
		sessionCookie("bflow_access", "", restorePath, 0, secure),
		sessionCookie("bflow_id", "", restorePath, 0, secure),
		sessionCookie("bflow_refresh", "", sessionPath, 0, secure),
	}
}

func sessionCookiePaths(prefix string) (string, string) {
	sessionPath := strings.TrimSuffix(prefix, "/") + "/auth/session"
	return sessionPath, sessionPath + "/restore"
}

func cookie(event events.APIGatewayV2HTTPRequest, name string) string {
	values := event.Cookies
	if len(values) == 0 {
		values = []string{header(event.Headers, "cookie")}
	}
	for _, raw := range values {
		for _, pair := range strings.Split(raw, ";") {
			key, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
			if ok && key == name {
				return value
			}
		}
	}
	return ""
}

func requestPath(event events.APIGatewayV2HTTPRequest) string {
	if event.RawPath != "" {
		return event.RawPath
	}
	return event.RequestContext.HTTP.Path
}

func header(values map[string]string, name string) string {
	for key, value := range values {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}
