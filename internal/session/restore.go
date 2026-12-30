package session

import (
	"context"
	"net/http"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

func (handler *Handler) restore(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
	prefix string,
) (events.APIGatewayV2HTTPResponse, error) {
	path := requestPath(event)
	refreshToken := cookie(event, "bflow_refresh")
	if refreshToken == "" {
		return sessionFailure(http.StatusUnauthorized, "No active session.", path, clearSessionCookies(prefix, handler.config.SecureCookies)), nil
	}
	accessToken, idToken := cookie(event, "bflow_access"), cookie(event, "bflow_id")
	if handler.restoreExisting(ctx, accessToken, idToken) {
		return sessionResponse(http.StatusOK, sessionTokensResponse{AccessToken: accessToken, IDToken: idToken}, nil), nil
	}
	tokens, status, clear, message := handler.refresh(ctx, refreshToken)
	if status != 0 {
		cookies := []string(nil)
		if clear {
			cookies = clearSessionCookies(prefix, handler.config.SecureCookies)
		}
		return sessionFailure(status, message, path, cookies), nil
	}
	pair, err := handler.verifyPair(ctx, tokens.AccessToken, tokens.IDToken, "")
	if err != nil {
		return sessionFailure(http.StatusUnauthorized, "Cognito returned mismatched tokens.", path, nil), nil
	}
	_, restorePath := sessionCookiePaths(prefix)
	cookies := []string{
		sessionCookie("bflow_access", tokens.AccessToken, restorePath, accessCookieAge(pair.accessExpiry, time.Now()), handler.config.SecureCookies),
		sessionCookie("bflow_id", tokens.IDToken, restorePath, accessCookieAge(pair.accessExpiry, time.Now()), handler.config.SecureCookies),
	}
	if tokens.RefreshToken != "" {
		sessionPath, _ := sessionCookiePaths(prefix)
		cookies = append(cookies, sessionCookie("bflow_refresh", tokens.RefreshToken, sessionPath, handler.config.RefreshTokenMaxAge, handler.config.SecureCookies))
	}
	return sessionResponse(http.StatusOK, sessionTokensResponse{AccessToken: tokens.AccessToken, IDToken: tokens.IDToken}, cookies), nil
}

func (handler *Handler) restoreExisting(ctx context.Context, accessToken, idToken string) bool {
	if accessToken == "" || idToken == "" {
		return false
	}
	pair, err := handler.verifyPair(ctx, accessToken, idToken, "")
	return err == nil && pair.accessExpiry.After(time.Now().Add(30*time.Second))
}

func (handler *Handler) logout(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
	prefix string,
) (events.APIGatewayV2HTTPResponse, error) {
	if refreshToken := cookie(event, "bflow_refresh"); refreshToken != "" && handler.cognito != nil {
		_ = handler.cognito.RevokeSession(ctx, handler.config.ClientID, refreshToken)
	}
	return sessionResponse(http.StatusNoContent, nil, clearSessionCookies(prefix, handler.config.SecureCookies)), nil
}
