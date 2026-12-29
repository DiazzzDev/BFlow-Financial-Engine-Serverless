package transactions

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

func TestWriteHandlerDispatchesDeleteAndRequiresClaims(t *testing.T) {
	service := &fakeWriteService{}
	handler := NewWriteHandler(service, idempotency.Middleware{}, "income", nil)
	event := writeHandlerEvent("DELETE /api/v1/incomes/{id}", "/api/v1/incomes/00000000-0000-4000-8000-000000000501", http.MethodDelete)
	event.PathParameters = map[string]string{"id": "00000000-0000-4000-8000-000000000501"}
	response, err := handler.Handle(context.Background(), event)
	if err != nil || response.StatusCode != http.StatusNoContent || response.Body != "" || service.deleted != 1 || service.audits != 1 {
		t.Fatalf("delete response/service = %+v/%+v, error=%v", response, service, err)
	}
	event.RequestContext.Authorizer = nil
	unauthorized, err := handler.Handle(context.Background(), event)
	if err != nil || unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing claims response = %+v, error=%v", unauthorized, err)
	}
}

func TestWriteHandlerRejectsPostWithoutIdempotencyKey(t *testing.T) {
	service := &fakeWriteService{}
	handler := NewWriteHandler(service, idempotency.Middleware{}, "expense", nil)
	event := writeHandlerEvent("POST /api/v1/expenses", "/api/v1/expenses", http.MethodPost)
	event.Body = `{"title":"Lunch","amount":1.00,"walletId":"00000000-0000-4000-8000-000000000201"}`
	response, err := handler.Handle(context.Background(), event)
	if err != nil || response.StatusCode != http.StatusBadRequest || service.audits != 0 {
		t.Fatalf("missing key response/audits = %+v/%d, error=%v", response, service.audits, err)
	}
}

func TestQuickRouteRejectsMissingIdempotencyKey(t *testing.T) {
	service := &fakeWriteService{}
	handler := NewWriteHandler(service, idempotency.Middleware{}, "income", nil)
	event := writeHandlerEvent("POST /api/v1/incomes/quick", "/api/v1/incomes/quick", http.MethodPost)
	event.Body = `{"amount":12.50}`
	response, err := handler.Handle(context.Background(), event)
	if err != nil || response.StatusCode != http.StatusBadRequest || service.quickCalls != 0 || service.audits != 0 {
		t.Fatalf("quick response/calls/audits = %+v/%d/%d, error=%v", response, service.quickCalls, service.audits, err)
	}
}

type fakeWriteService struct{ deleted, audits, quickCalls int }

func (*fakeWriteService) ResolveUser(context.Context, string) (string, error) { return "user-id", nil }
func (*fakeWriteService) Create(context.Context, idempotency.Transaction, string, WriteInput, string) (WriteResponse, error) {
	return WriteResponse{}, nil
}
func (*fakeWriteService) CreateImportedBatch(context.Context, idempotency.Transaction, string, []ImportedWriteInput) ([]WriteResponse, error) {
	return nil, nil
}
func (service *fakeWriteService) CreateQuick(context.Context, idempotency.Transaction, string, QuickWriteInput, string) (WriteResponse, error) {
	service.quickCalls++
	return WriteResponse{}, nil
}
func (*fakeWriteService) Update(context.Context, string, string, WriteInput, string) (WriteResponse, error) {
	return WriteResponse{}, nil
}
func (service *fakeWriteService) Delete(context.Context, string, string, string) error {
	service.deleted++
	return nil
}
func (service *fakeWriteService) RecordAudit(context.Context, string, string, string, string, int) error {
	service.audits++
	return nil
}

func writeHandlerEvent(route, path, method string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{RawPath: path, Headers: map[string]string{"accept-language": "es"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: route, HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": "parity-owner", "token_use": "access"}}}}}
}
