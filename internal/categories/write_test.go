package categories

import (
	"context"
	"net/http"
	"testing"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
)

//nolint:gocognit,gocyclo // This characterization keeps the monolith request/result matrix in one test.
func TestCreateCategoryCharacterization(t *testing.T) {
	type testCase struct {
		name       string
		body       string
		language   string
		wantStatus int
		wantCode   string
		wantMsg    string
	}
	tests := []testCase{
		{name: "valid create", body: `{"name":"Food","type":"EXPENSE","icon":"fork","color":"#123456"}`, wantStatus: http.StatusCreated},
		{name: "blank name", body: `{"name":"  "}`, wantStatus: http.StatusBadRequest, wantCode: "VALIDATION_ERROR", wantMsg: "name: El nombre de la categoría es obligatorio."},
		{name: "blank name English", body: `{"name":""}`, language: "en", wantStatus: http.StatusBadRequest, wantCode: "VALIDATION_ERROR", wantMsg: "name: Category name is required."},
		{name: "unknown enum", body: `{"name":"Food","type":"OTHER"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST", wantMsg: "El campo 'type' debe ser uno de: INCOME, EXPENSE, TRANSFER."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &writeService{}
			handler := NewWriteHandler(service, nil)
			response, err := handler.Handle(context.Background(), categoryRequestEvent(http.MethodPost, test.body, test.language))
			if err != nil {
				t.Fatalf("Handle() error = %v", err)
			}
			if response.StatusCode != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.wantStatus)
			}
			var envelope struct {
				Success bool     `json:"success"`
				Message string   `json:"message"`
				Code    string   `json:"code"`
				Data    Category `json:"data"`
				Errors  []struct {
					Field   string `json:"field"`
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"errors"`
			}
			if err := json.Unmarshal([]byte(response.Body), &envelope); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if test.wantCode != "" {
				if envelope.Code != test.wantCode || envelope.Message != test.wantMsg {
					t.Fatalf("validation response = %+v, want code/message %q/%q", envelope, test.wantCode, test.wantMsg)
				}
				return
			}
			if !envelope.Success || envelope.Message != "Categoría creada." || envelope.Data.Name != "Food" || envelope.Data.Type == nil || *envelope.Data.Type != "EXPENSE" {
				t.Fatalf("create response = %+v", envelope)
			}
			if service.created.Name != "Food" || service.created.Type == nil || *service.created.Type != "EXPENSE" || service.created.Icon == nil || service.created.Color == nil {
				t.Fatalf("service input = %+v", service.created)
			}
		})
	}
}

func TestWriteHandlerExposesPostOnly(t *testing.T) {
	routes := NewWriteHandler(&writeService{}, nil).routes(true)
	if len(routes) != 1 {
		t.Fatalf("write routes = %v, want only POST", routes)
	}
	if _, exists := routes["POST /api/v1/categories"]; !exists {
		t.Fatal("POST /api/v1/categories route is missing")
	}
	for _, method := range []string{"GET", "PUT", "PATCH", "DELETE"} {
		if _, exists := routes[method+" /api/v1/categories"]; exists {
			t.Errorf("unexpected %s categories route", method)
		}
	}
}

type writeService struct{ created CreateCategory }

func (*writeService) ListCategories(context.Context) ([]Category, error) { return nil, nil }
func (service *writeService) CreateCategory(_ context.Context, input CreateCategory) (Category, error) {
	service.created = input
	return Category{ID: "00000000-0000-4000-8000-000000000399", Name: input.Name, Type: input.Type, Icon: input.Icon, Color: input.Color}, nil
}

func categoryRequestEvent(method, body, language string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath: "/api/v1/categories",
		Body:    body,
		Headers: map[string]string{"accept-language": language},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey:   "POST /api/v1/categories",
			HTTP:       events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{Claims: map[string]string{"sub": "parity-owner", "token_use": "access"}}},
		},
	}
}
