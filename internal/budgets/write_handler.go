package budgets

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

// WriteHandler is the public type used by this package.
type WriteHandler struct {
	service    WriteService
	dispatcher apigw.Dispatcher
}

// NewWriteHandler constructs a new WriteHandler.
func NewWriteHandler(service WriteService, logger *slog.Logger) *WriteHandler {
	if logger == nil {
		logger = slog.Default()
	}
	handler := &WriteHandler{service: service}
	handler.dispatcher = apigw.Dispatcher{Domain: "budgets-write", Logger: logger, Routes: handler.routes()}
	return handler
}

// Handle handles a request using this package.
func (handler *WriteHandler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *WriteHandler) routes() map[string]apigw.Route {
	resolve := apigw.ResolveUser("budgets.write", func(ctx context.Context, subject, _ string) (string, error) {
		return handler.service.ResolveUser(ctx, subject)
	})
	owner := func(ctx context.Context, request apigw.Request, identity apigw.Identity) (apigw.Identity, error) {
		return apigw.ValidatePathUUID("id", "budget id must be a UUID")(ctx, request, identity)
	}
	return map[string]apigw.Route{
		"POST /api/v1/budgets":        {Middleware: []apigw.Middleware{resolve}, MessageKey: "budget.created", StatusCode: http.StatusCreated, Handle: handler.create, MapError: budgetError("create budget"), After: handler.recordAudit},
		"PATCH /api/v1/budgets/{id}":  {Middleware: []apigw.Middleware{resolve, owner}, MessageKey: "budget.updated", Handle: handler.update, MapError: budgetError("update budget"), After: handler.recordAudit},
		"DELETE /api/v1/budgets/{id}": {Middleware: []apigw.Middleware{resolve, owner}, MessageKey: "budget.deleted", Handle: handler.delete, MapError: budgetError("delete budget"), After: handler.recordAudit},
	}
}

func (handler *WriteHandler) recordAudit(ctx context.Context, request apigw.Request, identity apigw.Identity, status int) error {
	if identity.UserID == "" {
		return nil
	}
	return handler.service.RecordAudit(ctx, identity.UserID, request.Method, request.Path, status)
}

func (handler *WriteHandler) create(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	input, err := decodeBudgetWrite(request, true)
	if err != nil {
		return nil, err
	}
	return handler.service.Create(ctx, identity.UserID, input)
}

func (handler *WriteHandler) update(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	input, err := decodeBudgetWrite(request, false)
	if err != nil {
		return nil, err
	}
	return handler.service.Update(ctx, identity.UserID, identity.PathID, input)
}

func (handler *WriteHandler) delete(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	if err := handler.service.Delete(ctx, identity.UserID, identity.PathID); err != nil {
		return nil, err
	}
	return nil, nil
}

type budgetWriteBody struct {
	Amount            *json.Number `json:"amount"`
	Period            *string      `json:"period"`
	StartDate         *string      `json:"startDate"`
	ThresholdWarning  *int         `json:"thresholdWarning"`
	ThresholdCritical *int         `json:"thresholdCritical"`
	Scope             *string      `json:"scope"`
	WalletID          *string      `json:"walletId"`
	CategoryID        *string      `json:"categoryId"`
	Currency          *string      `json:"currency"`
}

//nolint:gocyclo // This decoder keeps query, body, and create/update validation order explicit.
func decodeBudgetWrite(request apigw.Request, create bool) (BudgetWriteInput, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return BudgetWriteInput{}, invalidBudgetBody(err)
		}
		body = decoded
	}
	var value budgetWriteBody
	if err := json.Unmarshal(body, &value); err != nil {
		return BudgetWriteInput{}, invalidBudgetBody(err)
	}
	input := BudgetWriteInput{}
	if value.Amount != nil {
		input.Amount = money.Decimal(value.Amount.String())
	}
	if value.Period != nil {
		input.Period = *value.Period
	}
	if value.StartDate != nil {
		input.StartDate = *value.StartDate
	}
	if value.ThresholdWarning != nil {
		input.ThresholdWarning = *value.ThresholdWarning
	}
	if value.ThresholdCritical != nil {
		input.ThresholdCritical = *value.ThresholdCritical
	}
	if value.Scope != nil {
		input.Scope = *value.Scope
	}
	input.WalletID, input.CategoryID = value.WalletID, value.CategoryID
	if value.Currency != nil {
		input.Currency = *value.Currency
	}
	if create {
		if input.ThresholdWarning == 0 {
			input.ThresholdWarning = 70
		}
		if input.ThresholdCritical == 0 {
			input.ThresholdCritical = 90
		}
		if input.Amount == "" || input.Period == "" || input.StartDate == "" || input.Scope == "" || input.Currency == "" {
			return BudgetWriteInput{}, missingBudgetFields(request.Headers, value)
		}
	}
	return input, nil
}

type budgetFieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func missingBudgetFields(headers map[string]string, body budgetWriteBody) error {
	fields := []struct {
		name  string
		key   string
		unset bool
	}{
		{name: "amount", key: "budget.amount.required", unset: body.Amount == nil},
		{name: "period", key: "budget.period.required", unset: body.Period == nil},
		{name: "startDate", key: "budget.startDate.required", unset: body.StartDate == nil},
		{name: "scope", key: "budget.scope.required", unset: body.Scope == nil},
		{name: "currency", key: "budget.currency.required", unset: body.Currency == nil},
	}
	validationErrors := make([]budgetFieldError, 0, len(fields))
	for _, field := range fields {
		if !field.unset {
			continue
		}
		message, err := i18n.Message(field.key, i18n.Language(headers))
		if err != nil {
			return httpx.InternalError("resolve budget validation message", err)
		}
		validationErrors = append(validationErrors, budgetFieldError{Field: field.name, Code: field.key, Message: message})
	}
	message := ""
	for index, field := range validationErrors {
		if index > 0 {
			message += ", "
		}
		message += field.Field + ": " + field.Message
	}
	return httpx.ValidationFailure(message, validationErrors)
}

func invalidBudgetBody(cause error) error {
	return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "The budget request body is invalid.", cause)
}
