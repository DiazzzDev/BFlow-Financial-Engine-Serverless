package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

type config struct {
	v1BaseURL, v2BaseURL, accessToken, fixturesPath, mapPath string
	timeout                                                  time.Duration
}

type endpoint struct {
	Method  string `json:"method"`
	Status  string `json:"status"`
	RouteV1 string `json:"routeV1"`
	RouteV2 string `json:"routeV2"`
}

type endpointMap struct {
	Operations []endpoint `json:"operations"`
}

type routeFixtures map[string]map[string]string

type comparisonResult struct{ checked, matched, mismatched, skipped int }

type response struct {
	status int
	body   []byte
}

var templateParameter = regexp.MustCompile(`\{([^{}]+)\}`)

func compareMap(ctx context.Context, cfg config, client *http.Client) (comparisonResult, error) {
	mapBytes, err := os.ReadFile(cfg.mapPath)
	if err != nil {
		return comparisonResult{}, fmt.Errorf("read endpoint map: %w", err)
	}
	var routes endpointMap
	if err := json.Unmarshal(mapBytes, &routes); err != nil {
		return comparisonResult{}, fmt.Errorf("decode endpoint map: %w", err)
	}
	fixtures := routeFixtures{}
	if cfg.fixturesPath != "" {
		fixtureBytes, err := os.ReadFile(cfg.fixturesPath)
		if err != nil {
			return comparisonResult{}, fmt.Errorf("read route fixtures: %w", err)
		}
		if err := json.Unmarshal(fixtureBytes, &fixtures); err != nil {
			return comparisonResult{}, fmt.Errorf("decode route fixtures: %w", err)
		}
	}
	result := comparisonResult{}
	for _, route := range routes.Operations {
		result.add(compareRoute(ctx, cfg, client, route, fixtures))
	}
	return result, nil
}

func (result *comparisonResult) add(next comparisonResult) {
	result.checked += next.checked
	result.matched += next.matched
	result.mismatched += next.mismatched
	result.skipped += next.skipped
}

func compareRoute(ctx context.Context, cfg config, client *http.Client, route endpoint, fixtures routeFixtures) comparisonResult {
	if route.Method != http.MethodGet || route.Status != "implementada" {
		return comparisonResult{}
	}
	v1Path, ok := resolvePath(route.RouteV1, route.RouteV2, fixtures)
	if !ok {
		return comparisonResult{skipped: 1}
	}
	v2Path, ok := resolvePath(route.RouteV2, route.RouteV2, fixtures)
	if !ok {
		return comparisonResult{skipped: 1}
	}
	return compareRouteResponses(ctx, cfg, client, route.RouteV2, v1Path, v2Path)
}

func compareRouteResponses(ctx context.Context, cfg config, client *http.Client, route, v1Path, v2Path string) comparisonResult {
	left, leftErr := get(ctx, client, cfg.v1BaseURL, v1Path, cfg.accessToken)
	right, rightErr := get(ctx, client, cfg.v2BaseURL, v2Path, cfg.accessToken)
	if leftErr != nil || rightErr != nil {
		fmt.Printf("GET %s: request failed (v1=%t, v2=%t).\n", route, leftErr == nil, rightErr == nil)
		return comparisonResult{checked: 1, mismatched: 1}
	}
	if responsesEqual(left, right) {
		fmt.Printf("GET %s: match (HTTP %d).\n", route, left.status)
		return comparisonResult{checked: 1, matched: 1}
	}
	fmt.Printf("GET %s: mismatch (v1 HTTP %d, v2 HTTP %d or response differs).\n", route, left.status, right.status)
	return comparisonResult{checked: 1, mismatched: 1}
}

func get(ctx context.Context, client *http.Client, baseURL, path, token string) (response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+path, nil)
	if err != nil {
		return response{}, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Language", "en")
	responseValue, err := client.Do(request)
	if err != nil {
		return response{}, err
	}
	body, err := io.ReadAll(responseValue.Body)
	closeErr := responseValue.Body.Close()
	if err != nil {
		return response{}, err
	}
	if closeErr != nil {
		return response{}, fmt.Errorf("close response body: %w", closeErr)
	}
	return response{status: responseValue.StatusCode, body: body}, nil
}

func resolvePath(route, canonicalV2 string, fixtures routeFixtures) (string, bool) {
	values := fixtures["GET "+canonicalV2]
	resolved := templateParameter.ReplaceAllStringFunc(route, func(token string) string {
		name := strings.Trim(token, "{}")
		value, ok := values[name]
		if !ok || value == "" {
			return token
		}
		return url.PathEscape(value)
	})
	return resolved, !strings.ContainsAny(resolved, "{}")
}

func responsesEqual(left, right response) bool {
	if left.status != right.status {
		return false
	}
	var leftJSON, rightJSON any
	leftErr := json.Unmarshal(left.body, &leftJSON)
	rightErr := json.Unmarshal(right.body, &rightJSON)
	if leftErr == nil || rightErr == nil {
		return leftErr == nil && rightErr == nil && reflect.DeepEqual(leftJSON, rightJSON)
	}
	return reflect.DeepEqual(left.body, right.body)
}

func validateBaseURL(raw string) error {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("invalid base URL")
	}
	return nil
}
