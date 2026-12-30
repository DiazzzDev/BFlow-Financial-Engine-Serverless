//go:build integration

package parity

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/legal"
)

func TestLegalDocumentsMatchMonolith(t *testing.T) {
	handler := legal.NewHandler(nil)
	for _, documentType := range []string{"terms", "privacy", "cookies"} {
		for _, language := range []string{"en", "es"} {
			path := "/api/v1/legal/" + documentType
			t.Run(documentType+"-"+language, func(t *testing.T) {
				assertQDEndpointParity(t, handler, http.MethodGet, path, "GET /api/v1/legal/{documentType}", "lang="+language, "", "parity-owner",
					map[string]string{"documentType": documentType}, nil)
			})
		}
	}
}

func TestLegalV2AliasUsesDocumentHandler(t *testing.T) {
	handler := legal.NewHandler(nil)
	response, err := handler.Handle(context.Background(), events.APIGatewayV2HTTPRequest{
		Version: "2.0", RawPath: "/api/v2/legal/terms", RawQueryString: "lang=en",
		PathParameters: map[string]string{"documentType": "terms"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "GET /api/v2/legal/{documentType}",
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet, Path: "/api/v2/legal/terms"},
		},
	})
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("v2 legal route response=%+v err=%v", response, err)
	}
}
