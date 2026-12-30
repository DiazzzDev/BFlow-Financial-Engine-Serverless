package session

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf16"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/claims"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

func (handler *Handler) setPassword(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
) (events.APIGatewayV2HTTPResponse, error) {
	path := requestPath(event)
	identity, err := claims.FromHTTPAPI(event)
	if err != nil {
		return sessionFailure(http.StatusUnauthorized, "Unauthorized.", path, nil), nil
	}
	var input struct {
		Password string `json:"password"`
	}
	if json.Unmarshal([]byte(event.Body), &input) != nil {
		return sessionFailure(http.StatusBadRequest, "El cuerpo de la solicitud es inválido.", path, nil), nil
	}
	if issues := passwordValidation(input.Password); len(issues) != 0 {
		return sessionValidationFailure(path, issues), nil
	}
	if handler.password == nil {
		return sessionFailure(http.StatusServiceUnavailable, "Internal server error.", path, nil), nil
	}
	if err := handler.password.SetPermanentPassword(ctx, identity.Subject, input.Password); err != nil {
		if errors.Is(err, effects.ErrLocalPasswordNotAllowed) {
			return sessionFailure(http.StatusForbidden, "Use the current-password flow to change your password", path, nil), nil
		}
		return sessionFailure(http.StatusInternalServerError, "Internal server error.", path, nil), nil
	}
	return sessionResponse(http.StatusOK, nil, nil), nil
}

func passwordValidation(password string) []fieldValidation {
	if strings.TrimSpace(password) == "" {
		return []fieldValidation{{Field: "password", Code: "jakarta.validation.constraints.NotBlank.message", Message: "must not be blank"}}
	}
	length := len(utf16.Encode([]rune(password)))
	if length < 8 || length > 256 {
		return []fieldValidation{{Field: "password", Code: "jakarta.validation.constraints.Size.message", Message: "size must be between 8 and 256"}}
	}
	return nil
}
