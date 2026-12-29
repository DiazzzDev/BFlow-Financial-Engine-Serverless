package legal

import (
	"context"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

func TestGetLegalDocumentSupportsBothLanguages(t *testing.T) {
	handler := NewHandler(nil)
	for _, language := range []string{"en", "es"} {
		event := legalEvent("privacy", "lang="+language)
		response, err := handler.Handle(context.Background(), event)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != 200 {
			t.Fatalf("status = %d for %s, want 200", response.StatusCode, language)
		}
		var envelope struct {
			Data Document `json:"data"`
		}
		if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
			t.Fatal(err)
		}
		if envelope.Data.DocumentType != "privacy" || envelope.Data.Language != language || envelope.Data.Content == "" {
			t.Fatalf("unexpected legal response: %+v", envelope.Data)
		}
	}
}

func TestGetLegalDocumentRejectsUnknownInputs(t *testing.T) {
	handler := NewHandler(nil)
	for _, test := range []struct {
		name  string
		path  string
		query string
		want  int
	}{
		{name: "unknown document", path: "unknown", query: "lang=en", want: 404},
		{name: "unknown language", path: "privacy", query: "lang=fr", want: 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := handler.Handle(context.Background(), legalEvent(test.path, test.query))
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != test.want {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.want)
			}
		})
	}
}

func legalEvent(documentType, query string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath:        "/api/v1/legal/" + documentType,
		RawQueryString: query,
		PathParameters: map[string]string{"documentType": documentType},
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: "GET /api/v1/legal/{documentType}", HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: "GET", Path: "/api/v1/legal/" + documentType}},
	}
}
