package session

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestRestoreWithoutCookieClearsSessionCookies(t *testing.T) {
	handler := New(Config{AllowedOrigins: []string{"https://app.example.test"}})
	response, err := handler.Handle(context.Background(), sessionEvent("POST", "/api/v1/auth/session/restore", "https://app.example.test"))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 401 || len(response.Cookies) != 3 {
		t.Fatalf("restore response = %d with %d cookies, want 401 and 3 clears", response.StatusCode, len(response.Cookies))
	}
	for _, cookie := range response.Cookies {
		if !strings.Contains(cookie, "Max-Age=0") || !strings.Contains(cookie, "HttpOnly") {
			t.Errorf("cookie is not cleared securely: %q", cookie)
		}
	}
}

func TestSessionRejectsDisallowedOriginAndMethod(t *testing.T) {
	handler := New(Config{AllowedOrigins: []string{"https://app.example.test"}})
	for _, test := range []struct {
		name   string
		method string
		origin string
		want   int
	}{
		{name: "foreign origin", method: "POST", origin: "https://evil.example", want: 403},
		{name: "wrong method", method: "GET", origin: "https://app.example.test", want: 405},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := handler.Handle(context.Background(), sessionEvent(test.method, "/api/v1/auth/session/logout", test.origin))
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != test.want {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.want)
			}
		})
	}
}

func TestEstablishSessionUsesHttpOnlySecureVersionedCookies(t *testing.T) {
	handler := New(Config{})
	response, err := handler.establish(oauthTokens{
		AccessToken: "access.jwt", IDToken: "id.jwt", RefreshToken: "refresh.jwt", ExpiresIn: 900,
	}, "/api/v2", "https://app.example.test")
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 204 || len(response.Cookies) != 3 {
		t.Fatalf("response = %d with %d cookies, want 204 and 3 cookies", response.StatusCode, len(response.Cookies))
	}
	for _, cookie := range response.Cookies {
		for _, required := range []string{"HttpOnly", "Secure", "SameSite=None", "Path=/api/v2"} {
			if !strings.Contains(cookie, required) {
				t.Errorf("cookie %q missing %q", cookie, required)
			}
		}
	}
}

func sessionEvent(method, path, origin string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath:        path,
		Headers:        map[string]string{"origin": origin},
		RequestContext: events.APIGatewayV2HTTPRequestContext{HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: path}},
	}
}
