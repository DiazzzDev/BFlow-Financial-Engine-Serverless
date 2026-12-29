package users

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

type Handler struct {
	service    *Service
	dispatcher apigw.Dispatcher
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	handler := &Handler{service: service}
	handler.dispatcher = apigw.Dispatcher{Domain: "users", Logger: logger, Routes: map[string]apigw.Route{
		"POST /api/v1/auth/sync": {MessageKey: "auth.sync", Handle: handler.sync, MapError: mapUserError},
		"GET /api/v1/users/me":   {MessageKey: "user.profile.retrieved", Handle: handler.getProfile, MapError: mapUserError},
		"PATCH /api/v1/users/me": {MessageKey: "user.profile.updated", Handle: handler.updateProfile, MapError: mapUserError},
	}}
	return handler
}

func (handler *Handler) Handle(ctx context.Context, event events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return handler.dispatcher.Handle(ctx, event)
}

func (handler *Handler) sync(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var body struct {
		IDToken string `json:"idToken"`
	}
	if request.Body != "" {
		if err := json.Unmarshal([]byte(request.Body), &body); err != nil {
			return nil, httpx.BadRequestError(err)
		}
	}
	claims := identity.Cognito
	result, err := handler.service.Sync(ctx, Identity{
		Subject: claims.Subject, Email: claims.Email, Name: claims.Raw["name"],
		Picture: claims.Raw["picture"], EmailVerified: claims.Raw["email_verified"] == "true",
	}, body.IDToken)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, httpx.InternalError("encode authentication sync response", err)
	}
	return apigw.RawResponse{StatusCode: http.StatusOK, Body: string(encoded)}, nil
}

func (handler *Handler) getProfile(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	return handler.service.Profile(ctx, identity.Cognito.Subject)
}

func (handler *Handler) updateProfile(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	var patch ProfilePatch
	if err := json.Unmarshal([]byte(request.Body), &patch); err != nil {
		return nil, httpx.BadRequestError(err)
	}
	return handler.service.UpdateProfile(ctx, identity.Cognito.Subject, patch)
}

func mapUserError(err error) error {
	switch {
	case errors.Is(err, ErrEmailRequired), errors.Is(err, ErrEmailInvalid), errors.Is(err, ErrProfileNameTooLong), errors.Is(err, ErrProfileEmailInvalid), errors.Is(err, ErrProfileLanguageInvalid):
		return httpx.ValidationFailure(err.Error(), nil)
	case errors.Is(err, ErrTokenSubjectMismatch), errors.Is(err, ErrIDTokenInvalid):
		return httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHORIZED", "Cognito token subject mismatch", err)
	case errors.Is(err, ErrUserNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "User not found", err)
	case errors.Is(err, ErrAccountNotActive):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "User account is not active", err)
	case errors.Is(err, ErrEmailTaken):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Email already exists", err)
	default:
		return err
	}
}
