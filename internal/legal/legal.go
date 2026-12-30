package legal

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

//go:embed documents/*.md
var documents embed.FS

// Document is the localized legal text returned by the public endpoint.
type Document struct {
	DocumentType string `json:"documentType"`
	Language     string `json:"language"`
	LastUpdated  string `json:"lastUpdated"`
	Content      string `json:"content"`
	ContactEmail string `json:"contactEmail"`
}

// Handler serves the public legal document route.
type Handler struct{ dispatcher apigw.Dispatcher }

// NewHandler constructs the legal document HTTP handler.
func NewHandler(logger *slog.Logger) *Handler {
	handler := &Handler{}
	handler.dispatcher = apigw.Dispatcher{Domain: "legal", Logger: logger, Routes: map[string]apigw.Route{
		"GET /api/v1/legal/{documentType}": {Public: true, MessageKey: "legal.document.retrieved", Handle: handler.get},
	}}
	return handler
}

// Handle dispatches a legal document request.
func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) get(_ context.Context, request apigw.Request, _ apigw.Identity) (any, error) {
	query, err := request.QueryValues()
	if err != nil {
		return nil, httpx.BadRequestError(err)
	}
	language := query.Get("lang")
	if language == "" {
		language = "en"
	}
	if !strings.EqualFold(language, "en") && !strings.EqualFold(language, "es") {
		message, err := i18n.Message("legal.language.unsupported", i18n.Language(request.Headers))
		if err != nil {
			return nil, httpx.InternalError("resolve unsupported legal language message", err)
		}
		return nil, httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", message, nil)
	}
	language = strings.ToLower(language)
	typeName := strings.ToLower(request.PathParameters["documentType"])
	if typeName != "privacy" && typeName != "terms" && typeName != "cookies" {
		message, err := i18n.Message("legal.document.notFound", i18n.Language(request.Headers))
		if err != nil {
			return nil, httpx.InternalError("resolve legal not-found message", err)
		}
		return nil, httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", message, nil)
	}
	content, err := documents.ReadFile("documents/" + typeName + "_" + language + ".md")
	if err != nil {
		return nil, httpx.InternalError("read legal document", fmt.Errorf("read %s/%s: %w", typeName, language, err))
	}
	document := Document{DocumentType: typeName, Language: language, LastUpdated: "2026-05-01", Content: string(content), ContactEmail: "support@bflow-studio.com"}
	body, err := jsonx.Marshal(document)
	if err != nil {
		return nil, httpx.InternalError("marshal legal document", err)
	}
	return apigw.RawResponse{StatusCode: http.StatusOK, Body: string(body)}, nil
}
