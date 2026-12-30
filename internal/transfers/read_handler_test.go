package transfers

import (
	"context"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

type readServiceFake struct {
	userID     string
	page       TransferPage
	transfer   TransferResponse
	resolved   string
	userIDArg  string
	transferID string
	walletID   string
	called     bool
}

func (service *readServiceFake) ResolveUser(_ context.Context, subject string) (string, error) {
	service.resolved = subject
	return service.userID, nil
}

func (service *readServiceFake) List(_ context.Context, userID, walletID string, _ paging.Request) (TransferPage, error) {
	service.called = true
	service.walletID = walletID
	if userID != service.userID {
		return TransferPage{}, ErrTransferWalletDenied
	}
	return service.page, nil
}

func (service *readServiceFake) Get(_ context.Context, userID, transferID string) (TransferResponse, error) {
	service.called = true
	service.userIDArg = userID
	service.transferID = transferID
	return service.transfer, nil
}

func TestReadHandlerListsTransfersAndAcceptsV2Alias(t *testing.T) {
	service := &readServiceFake{userID: "user-id", page: TransferPage{Items: []TransferResponse{{ID: "transfer-id"}}, Total: 1}}
	handler := NewReadHandler(service, nil)
	response, err := handler.Handle(context.Background(), transferReadEvent(
		"GET /api/v2/transfers", "/api/v2/transfers", "page=1&size=5", nil,
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || !service.called || service.resolved != "parity-owner" {
		t.Fatalf("status=%d called=%t subject=%q body=%s", response.StatusCode, service.called, service.resolved, response.Body)
	}
	var body struct {
		Data paging.PageResponse `json:"data"`
	}
	if err := json.Unmarshal([]byte(response.Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Number != 1 || body.Data.Size != 5 || body.Data.TotalElements != 1 {
		t.Fatalf("page metadata = %+v", body.Data)
	}
}

func TestReadHandlerPassesWalletScopeWithoutChangingMonolithAccessRule(t *testing.T) {
	service := &readServiceFake{userID: "user-id"}
	handler := NewReadHandler(service, nil)
	walletID := "00000000-0000-4000-8000-000000000201"
	response, err := handler.Handle(context.Background(), transferReadEvent(
		"GET /api/v1/tranfers/wallet/{walletId}", "/api/v1/tranfers/wallet/"+walletID, "", map[string]string{"walletId": walletID},
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || service.walletID != walletID {
		t.Fatalf("status=%d wallet=%q body=%s", response.StatusCode, service.walletID, response.Body)
	}
}

func TestReadHandlerGetsTransferUsingAuthenticatedOwnerAndV2Route(t *testing.T) {
	transferID := "00000000-0000-4000-8000-000000000601"
	service := &readServiceFake{userID: "user-id", transfer: TransferResponse{ID: transferID}}
	handler := NewReadHandler(service, nil)
	response, err := handler.Handle(context.Background(), transferReadEvent(
		"GET /api/v2/transfers/{id}", "/api/v2/transfers/"+transferID, "", map[string]string{"id": transferID},
	))
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if response.StatusCode != http.StatusOK || !service.called || service.userIDArg != "user-id" || service.transferID != transferID {
		t.Fatalf("status=%d called=%t owner=%q transfer=%q body=%s", response.StatusCode, service.called, service.userIDArg, service.transferID, response.Body)
	}
}

func transferReadEvent(route, path, query string, parameters map[string]string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{RawPath: path, RawQueryString: query, PathParameters: parameters,
		RequestContext: events.APIGatewayV2HTTPRequestContext{RouteKey: route,
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodGet, Path: path},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": "parity-owner", "token_use": "access", "client_id": "parity-web"},
			}}}}
}
