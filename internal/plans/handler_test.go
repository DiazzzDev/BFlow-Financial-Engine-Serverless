package plans

import (
	"context"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

type planServiceFake struct {
	items []Response
	item  Response
	err   error
}

func (service planServiceFake) List(context.Context) ([]Response, error) {
	return service.items, service.err
}
func (service planServiceFake) Get(context.Context, string) (Response, error) {
	return service.item, service.err
}

func TestHandlerListsPlansPublicly(t *testing.T) {
	handler := NewHandler(planServiceFake{items: []Response{{ID: "plan-id", Code: "FREE"}}}, nil)
	response, err := handler.Handle(context.Background(), planEvent("GET /api/v2/plans", "/api/v2/plans", nil))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.StatusCode, response.Body)
	}
	var body struct {
		Data []Response `json:"data"`
	}
	if err := json.Unmarshal([]byte(response.Body), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 1 || body.Data[0].Code != "FREE" {
		t.Fatalf("data = %#v", body.Data)
	}
}

func TestHandlerRejectsInvalidPlanID(t *testing.T) {
	handler := NewHandler(planServiceFake{}, nil)
	response, err := handler.Handle(context.Background(), planEvent("GET /api/v1/plans/{id}", "/api/v1/plans/nope", map[string]string{"id": "nope"}))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", response.StatusCode, response.Body)
	}
}

func planEvent(route, path string, params map[string]string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{RawPath: path, PathParameters: params,
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: route,
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet, Path: path}}}
}
