package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/claims"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

type establishRequest struct {
	IDToken      string `json:"idToken"`
	RefreshToken string `json:"refreshToken"`
}

type sessionTokensResponse struct {
	AccessToken string `json:"accessToken"`
	IDToken     string `json:"idToken"`
}

func (handler *Handler) establish(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
	prefix string,
) (events.APIGatewayV2HTTPResponse, error) {
	path := requestPath(event)
	identity, err := claims.FromHTTPAPI(event)
	if err != nil {
		return sessionFailure(http.StatusUnauthorized, "Unauthorized.", path, nil), nil
	}
	input, issues, parsed := parseEstablishRequest(event.Body)
	if !parsed {
		return sessionFailure(http.StatusBadRequest, "El cuerpo de la solicitud es inválido.", path, nil), nil
	}
	if len(issues) != 0 {
		return sessionValidationFailure(path, issues), nil
	}
	if handler.verifier == nil {
		return sessionFailure(http.StatusServiceUnavailable, "Cognito is temporarily unavailable. Please retry.", path, nil), nil
	}
	if !handler.idTokenMatches(ctx, input.IDToken, identity.Subject) {
		return sessionFailure(http.StatusUnauthorized, "Cognito tokens belong to different users.", path, nil), nil
	}
	tokens, status, _, message := handler.refresh(ctx, input.RefreshToken)
	if status != 0 {
		return sessionFailure(status, message, path, nil), nil
	}
	pair, err := handler.verifyPair(ctx, tokens.AccessToken, tokens.IDToken, identity.Subject)
	if err != nil {
		return sessionFailure(http.StatusUnauthorized, "Cognito returned invalid session tokens.", path, nil), nil
	}
	return handler.establishedResponse(tokens, input.RefreshToken, pair, prefix), nil
}

func parseEstablishRequest(body string) (establishRequest, []fieldValidation, bool) {
	var input establishRequest
	if json.Unmarshal([]byte(body), &input) != nil {
		return establishRequest{}, nil, false
	}
	issues := make([]fieldValidation, 0, 4)
	appendSessionFieldIssues(&issues, "idToken", input.IDToken, 8192)
	appendSessionFieldIssues(&issues, "refreshToken", input.RefreshToken, 4096)
	return input, issues, true
}

func appendSessionFieldIssues(issues *[]fieldValidation, name, value string, maxLength int) {
	if strings.TrimSpace(value) == "" {
		*issues = append(*issues, fieldValidation{Field: name, Code: "jakarta.validation.constraints.NotBlank.message", Message: "must not be blank"})
		return
	}
	if len(value) > maxLength {
		message := fmt.Sprintf("size must be between 0 and %d", maxLength)
		*issues = append(*issues, fieldValidation{Field: name, Code: "jakarta.validation.constraints.Size.message", Message: message})
	}
}

func (handler *Handler) idTokenMatches(ctx context.Context, token, subject string) bool {
	claims, err := handler.verifier.Verify(ctx, token, "id")
	return err == nil && claims["sub"] == subject
}

func (handler *Handler) establishedResponse(
	tokens effects.SessionTokens,
	originalRefresh string,
	pair verifiedPair,
	prefix string,
) events.APIGatewayV2HTTPResponse {
	refreshToken := tokens.RefreshToken
	if refreshToken == "" {
		refreshToken = originalRefresh
	}
	maxAge := accessCookieAge(pair.accessExpiry, time.Now())
	sessionPath, restorePath := sessionCookiePaths(prefix)
	cookies := []string{
		sessionCookie("bflow_access", tokens.AccessToken, restorePath, maxAge, handler.config.SecureCookies),
		sessionCookie("bflow_id", tokens.IDToken, restorePath, maxAge, handler.config.SecureCookies),
		sessionCookie("bflow_refresh", refreshToken, sessionPath, handler.config.RefreshTokenMaxAge, handler.config.SecureCookies),
	}
	body := sessionTokensResponse{AccessToken: tokens.AccessToken, IDToken: tokens.IDToken}
	return sessionResponse(http.StatusOK, body, cookies)
}

func (handler *Handler) refresh(ctx context.Context, refreshToken string) (effects.SessionTokens, int, bool, string) {
	if handler.cognito == nil {
		return effects.SessionTokens{}, http.StatusServiceUnavailable, false, "Cognito is temporarily unavailable. Please retry."
	}
	tokens, err := handler.cognito.RefreshSession(ctx, handler.config.ClientID, refreshToken)
	if err != nil {
		if errors.Is(err, effects.ErrCognitoSessionInvalid) {
			return effects.SessionTokens{}, http.StatusUnauthorized, true, "Cognito session expired. Please sign in again."
		}
		return effects.SessionTokens{}, http.StatusServiceUnavailable, false, "Cognito is temporarily unavailable. Please retry."
	}
	if tokens.AccessToken == "" || tokens.IDToken == "" || !tokens.HasExpiry {
		return effects.SessionTokens{}, http.StatusUnauthorized, false, "Cognito returned an incomplete session."
	}
	return tokens, 0, false, ""
}
