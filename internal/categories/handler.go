package categories

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Handler is the public type used by this package.
type Handler struct {
	service    Service
	dispatcher apigw.Dispatcher
}

// NewHandler constructs a new Handler.
func NewHandler(service Service, logger *slog.Logger) *Handler {
	return newHandler(service, logger, false)
}

// NewWriteHandler constructs a new WriteHandler.
func NewWriteHandler(service Service, logger *slog.Logger) *Handler {
	return newHandler(service, logger, true)
}

func newHandler(service Service, logger *slog.Logger, write bool) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &Handler{service: service}
	handler.dispatcher = apigw.Dispatcher{
		Domain: "categories",
		Logger: logger,
		Routes: handler.routes(write),
	}
	return handler
}

// Handle handles a request using this package.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) list(ctx context.Context, _ apigw.Request, _ apigw.Identity) (any, error) {
	return handler.service.ListCategories(ctx)
}

func (handler *Handler) create(ctx context.Context, request apigw.Request, _ apigw.Identity) (any, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return nil, httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "El cuerpo de la solicitud es inválido.", err)
		}
		body = decoded
	}
	var input categoryRequest
	if err := json.Unmarshal(body, &input); err != nil {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "El cuerpo de la solicitud es inválido.", err)
	}
	if input.Name == nil || strings.TrimSpace(*input.Name) == "" {
		message, err := i18n.Message("category.name.required", i18n.Language(request.Headers))
		if err != nil {
			return nil, httpx.InternalError("resolve category validation message", err)
		}
		return nil, httpx.ValidationFailure("name: "+message, []categoryFieldError{{Field: "name", Code: "category.name.required", Message: message}})
	}
	if input.Type != nil && !validCategoryType(*input.Type) {
		return nil, httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "El campo 'type' debe ser uno de: INCOME, EXPENSE, TRANSFER.", nil)
	}
	return handler.service.CreateCategory(ctx, CreateCategory{Name: *input.Name, Type: input.Type, Icon: input.Icon, Color: input.Color})
}

type categoryRequest struct {
	Name  *string `json:"name"`
	Type  *string `json:"type"`
	Icon  *string `json:"icon"`
	Color *string `json:"color"`
}

func validCategoryType(value string) bool {
	switch value {
	case "INCOME", "EXPENSE", "TRANSFER":
		return true
	default:
		return false
	}
}
