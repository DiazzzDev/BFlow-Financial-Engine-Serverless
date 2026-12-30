package session

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/authn"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

// Config is the public type used by this package.
type Config struct {
	ClientID           string
	AllowedOrigins     []string
	SecureCookies      bool
	RefreshTokenMaxAge time.Duration
}

// Dependencies contains the external ports used by the authentication handler.
type Dependencies struct {
	Cognito  effects.CognitoSession
	Verifier tokenVerifier
	Password passwordSetter
}

type tokenVerifier interface {
	Verify(context.Context, string, string) (authn.Claims, error)
}

type passwordSetter interface {
	SetPermanentPassword(context.Context, string, string) error
}

// Handler serves Cognito session and federated-password operations.
type Handler struct {
	config   Config
	cognito  effects.CognitoSession
	verifier tokenVerifier
	password passwordSetter
}

// New constructs an authentication handler with its Cognito dependencies.
func New(config Config, dependencies Dependencies) *Handler {
	if config.RefreshTokenMaxAge <= 0 {
		config.RefreshTokenMaxAge = 5 * 24 * time.Hour
	}
	return &Handler{
		config: config, cognito: dependencies.Cognito,
		verifier: dependencies.Verifier, password: dependencies.Password,
	}
}

// Handle dispatches an API Gateway request to the matching auth operation.
func (handler *Handler) Handle(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
) (events.APIGatewayV2HTTPResponse, error) {
	path := requestPath(event)
	path = strings.TrimSuffix(path, "/")
	prefix := versionPrefix(path)
	if prefix == "" {
		return sessionFailure(http.StatusNotFound, "Endpoint not found.", path, nil), nil
	}
	if event.RequestContext.HTTP.Method != http.MethodPost {
		return sessionFailure(http.StatusMethodNotAllowed, "Method not allowed.", path, nil), nil
	}
	switch path {
	case prefix + "/auth/session":
		return handler.establish(ctx, event, prefix)
	case prefix + "/auth/session/restore":
		if !handler.originAllowed(header(event.Headers, "origin")) {
			return sessionFailure(http.StatusForbidden, "Untrusted session request origin.", path, nil), nil
		}
		return handler.restore(ctx, event, prefix)
	case prefix + "/auth/session/logout":
		if !handler.originAllowed(header(event.Headers, "origin")) {
			return sessionFailure(http.StatusForbidden, "Untrusted session request origin.", path, nil), nil
		}
		return handler.logout(ctx, event, prefix)
	case prefix + "/auth/password":
		return handler.setPassword(ctx, event)
	default:
		return sessionFailure(http.StatusNotFound, "Endpoint not found.", path, nil), nil
	}
}

func versionPrefix(path string) string {
	for _, prefix := range []string{"/api/v1", "/api/v2"} {
		if strings.HasPrefix(path, prefix+"/") {
			return prefix
		}
	}
	return ""
}

func (handler *Handler) originAllowed(value string) bool {
	if value == "" {
		return false
	}
	for _, allowed := range handler.config.AllowedOrigins {
		if value == allowed {
			return true
		}
	}
	return false
}
