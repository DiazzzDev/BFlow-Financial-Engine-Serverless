package users

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

// Handler is the public type used by this package.
type Handler struct {
	service    *Service
	dispatcher apigw.Dispatcher
}

// NewHandler constructs a new Handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	handler := &Handler{service: service}
	handler.dispatcher = apigw.Dispatcher{Domain: "users", Logger: logger, Routes: map[string]apigw.Route{
		"POST /api/v1/auth/sync":                {MessageKey: "auth.sync", Handle: handler.sync, MapError: mapUserError},
		"GET /api/v1/users/me":                  {MessageKey: "user.profile.retrieved", Handle: handler.getProfile, MapError: mapUserError},
		"PATCH /api/v1/users/me":                {MessageKey: "user.profile.updated", Handle: handler.updateProfile, MapError: mapUserError},
		"GET /api/v1/users/{userId}/picture":    {Public: true, Middleware: []apigw.Middleware{apigw.ValidatePathUUID("userId", "user id must be a UUID")}, Handle: handler.getPicture, MapError: mapUserError},
		"PATCH /api/v1/users/me/picture":        {MessageKey: "user.picture.updated", Handle: handler.updatePicture, MapError: mapUserError},
		"GET /api/v1/users/me/export":           {Handle: handler.export, MapError: mapUserError},
		"DELETE /api/v1/users/me":               {Handle: handler.requestDeletion, MapError: mapUserError},
		"POST /api/v1/users/me/deletion/cancel": {Handle: handler.cancelDeletion, MapError: mapUserError},
	}}
	return handler
}

// Handle handles a request using this package.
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

func (handler *Handler) getPicture(ctx context.Context, request apigw.Request, _ apigw.Identity) (any, error) {
	picture, err := handler.service.GetPicture(ctx, request.PathParameters["userId"])
	if err != nil {
		return nil, err
	}
	return apigw.RawResponse{StatusCode: http.StatusOK, Body: base64.StdEncoding.EncodeToString(picture.Bytes), IsBase64Encoded: true,
		Headers: map[string]string{"content-type": picture.ContentType, "content-length": fmt.Sprint(len(picture.Bytes)), "cache-control": "public, max-age=3600"}}, nil
}

func (handler *Handler) updatePicture(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	filename, contentType, content, err := parseAvatarUpload(request, handler.service.deps.AvatarMaxBytes)
	if err != nil {
		return nil, err
	}
	url, err := handler.service.UpdatePicture(ctx, identity.Cognito.Subject, filename, contentType, content)
	if err != nil {
		return nil, err
	}
	return url, nil
}

func (handler *Handler) export(ctx context.Context, _ apigw.Request, identity apigw.Identity) (any, error) {
	data, err := handler.service.Export(ctx, identity.Cognito.Subject, time.Now())
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(data)
	if err != nil {
		return nil, httpx.InternalError("encode user data export", err)
	}
	return apigw.RawResponse{StatusCode: http.StatusOK, Body: string(body), Headers: map[string]string{
		"content-type": "application/json", "cache-control": "no-store", "content-disposition": "attachment; filename=\"bflow-data-export.json\"",
	}}, nil
}

func (handler *Handler) requestDeletion(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	if err := handler.service.RequestDeletion(ctx, identity.Cognito.Subject, time.Now()); err != nil {
		return nil, err
	}
	return lifecycleSuccess("user.deletion.requested", request)
}

func (handler *Handler) cancelDeletion(ctx context.Context, request apigw.Request, identity apigw.Identity) (any, error) {
	if err := handler.service.CancelDeletion(ctx, identity.Cognito.Subject); err != nil {
		return nil, err
	}
	return lifecycleSuccess("user.deletion.cancelled", request)
}

func lifecycleSuccess(key string, request apigw.Request) (any, error) {
	message, err := i18n.Message(key, i18n.Language(request.Headers))
	if err != nil {
		return nil, httpx.InternalError("resolve account lifecycle response", err)
	}
	body, err := json.Marshal(struct {
		Success   bool      `json:"success"`
		Message   string    `json:"message"`
		Data      any       `json:"data,omitempty"`
		Timestamp time.Time `json:"timestamp"`
		Path      string    `json:"path"`
	}{true, message, nil, time.Now().UTC(), request.Path})
	if err != nil {
		return nil, httpx.InternalError("encode account lifecycle response", err)
	}
	return apigw.RawResponse{StatusCode: http.StatusOK, Body: string(body)}, nil
}

func mapUserError(err error) error {
	switch {
	case errors.Is(err, ErrEmailRequired), errors.Is(err, ErrEmailInvalid), errors.Is(err, ErrProfileNameTooLong), errors.Is(err, ErrProfileEmailInvalid), errors.Is(err, ErrProfileLanguageInvalid):
		return httpx.ValidationFailure(err.Error(), nil)
	case errors.Is(err, ErrTokenSubjectMismatch), errors.Is(err, ErrIDTokenInvalid):
		return httpx.NewAPIError(http.StatusUnauthorized, "UNAUTHORIZED", "Cognito token subject mismatch", err)
	case errors.Is(err, ErrUserNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "User not found", err)
	case errors.Is(err, ErrPictureNotFound):
		return httpx.NewAPIError(http.StatusNotFound, "RESOURCE_NOT_FOUND", "Profile picture not found", err)
	case errors.Is(err, ErrAccountNotActive):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "User account is not active.", err)
	case errors.Is(err, ErrDeletionNotPending):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "The account does not have a pending deletion.", err)
	case errors.Is(err, ErrAvatarInvalid), errors.Is(err, ErrAvatarTooLarge):
		return httpx.ValidationFailure(err.Error(), nil)
	case errors.Is(err, ErrEmailTaken):
		return httpx.NewAPIError(http.StatusConflict, "CONFLICT", "Email already exists", err)
	default:
		return err
	}
}
