package session

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

type Config struct {
	CognitoDomain, ClientID, RedirectURI string
	AllowedOrigins                       []string
}

type Handler struct {
	config Config
	http   *http.Client
}

type oauthTokens struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

type exchangeRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"codeVerifier"`
	RedirectURI  string `json:"redirectUri"`
}

func New(config Config) *Handler {
	return &Handler{
		config: config,
		http:   &http.Client{Timeout: 8 * time.Second},
	}
}

func (h *Handler) Handle(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
) (events.APIGatewayV2HTTPResponse, error) {
	path := event.RawPath
	if path == "" {
		path = event.RequestContext.HTTP.Path
	}

	prefix := "/api/v1"
	if strings.HasPrefix(path, "/api/v2/") {
		prefix = "/api/v2"
	}

	origin := header(event.Headers, "origin")
	if !h.originAllowed(origin) {
		return response(http.StatusForbidden, nil), nil
	}
	if event.RequestContext.HTTP.Method != http.MethodPost {
		return response(http.StatusMethodNotAllowed, nil), nil
	}

	switch strings.TrimSuffix(path, "/") {
	case prefix + "/auth/session/exchange":
		return h.exchange(ctx, event, prefix, origin)
	case prefix + "/auth/session/restore":
		return h.restore(ctx, event, prefix, origin)
	case prefix + "/auth/session/logout":
		return h.logout(ctx, event, prefix, origin)
	default:
		return response(http.StatusNotFound, nil), nil
	}
}

func (h *Handler) exchange(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
	prefix, origin string,
) (events.APIGatewayV2HTTPResponse, error) {
	var input exchangeRequest
	invalidJSON := json.Unmarshal([]byte(event.Body), &input) != nil
	invalidRequest := input.Code == "" || input.CodeVerifier == ""
	wrongRedirectURI := input.RedirectURI != h.config.RedirectURI
	if invalidJSON || invalidRequest || wrongRedirectURI {
		return response(http.StatusBadRequest, nil), nil
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {h.config.ClientID},
		"redirect_uri":  {h.config.RedirectURI},
		"code":          {input.Code},
		"code_verifier": {input.CodeVerifier},
	}
	tokens, err := h.token(ctx, form)
	if err != nil || tokens.AccessToken == "" || tokens.IDToken == "" ||
		tokens.RefreshToken == "" {
		return response(http.StatusUnauthorized, nil), nil
	}

	return h.establish(tokens, prefix, origin)
}

func (h *Handler) restore(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
	prefix, origin string,
) (events.APIGatewayV2HTTPResponse, error) {
	refresh := cookie(event.Cookies, "bflow_refresh")
	if refresh == "" {
		return response(http.StatusUnauthorized, clearCookies(prefix)), nil
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {h.config.ClientID},
		"refresh_token": {refresh},
	}
	tokens, err := h.token(ctx, form)
	if err != nil || tokens.AccessToken == "" || tokens.IDToken == "" {
		return response(http.StatusUnauthorized, clearCookies(prefix)), nil
	}
	if tokens.RefreshToken == "" {
		tokens.RefreshToken = refresh
	}

	return h.establish(tokens, prefix, origin)
}

func (h *Handler) logout(
	ctx context.Context,
	event events.APIGatewayV2HTTPRequest,
	prefix, origin string,
) (events.APIGatewayV2HTTPResponse, error) {
	refresh := cookie(event.Cookies, "bflow_refresh")
	if refresh != "" {
		form := url.Values{
			"token":     {refresh},
			"client_id": {h.config.ClientID},
		}
		req, _ := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			h.endpoint("/oauth2/revoke"),
			strings.NewReader(form.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, _ = h.http.Do(req)
	}

	return response(http.StatusNoContent, clearCookies(prefix)), nil
}

func (h *Handler) token(ctx context.Context, form url.Values) (oauthTokens, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		h.endpoint("/oauth2/token"),
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return oauthTokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	result, err := h.http.Do(req)
	if err != nil {
		return oauthTokens{}, err
	}
	defer result.Body.Close()

	if result.StatusCode < http.StatusOK || result.StatusCode >= http.StatusMultipleChoices {
		return oauthTokens{}, fmt.Errorf(
			"Cognito token endpoint returned %d",
			result.StatusCode,
		)
	}

	var tokens oauthTokens
	decoder := json.NewDecoder(io.LimitReader(result.Body, 1<<20))
	err = decoder.Decode(&tokens)
	if err != nil {
		return oauthTokens{}, err
	}
	return tokens, nil
}

func (h *Handler) establish(
	tokens oauthTokens,
	prefix, origin string,
) (events.APIGatewayV2HTTPResponse, error) {
	maxAge := tokens.ExpiresIn
	if maxAge < 60 || maxAge > 3600 {
		maxAge = 900
	}
	refreshAge := 30 * 24 * 60 * 60
	cookies := []string{
		fmt.Sprintf(
			"bflow_access=%s; Path=%s; Max-Age=%d; HttpOnly; Secure; SameSite=None",
			tokens.AccessToken,
			prefix,
			maxAge,
		),
		fmt.Sprintf(
			"bflow_id=%s; Path=%s; Max-Age=%d; HttpOnly; Secure; SameSite=None",
			tokens.IDToken,
			prefix,
			maxAge,
		),
		fmt.Sprintf(
			"bflow_refresh=%s; Path=%s; Max-Age=%d; HttpOnly; Secure; SameSite=None",
			tokens.RefreshToken,
			prefix,
			refreshAge,
		),
	}
	result := response(http.StatusNoContent, cookies)
	result.Headers["cache-control"] = "no-store"
	result.Headers["access-control-allow-origin"] = origin
	result.Headers["access-control-allow-credentials"] = "true"
	return result, nil
}

func response(status int, cookies []string) events.APIGatewayV2HTTPResponse {
	return events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers: map[string]string{
			"cache-control": "no-store",
			"content-type":  "application/json",
		},
		Cookies: cookies,
	}
}

func clearCookies(prefix string) []string {
	out := make([]string, 0, 3)
	for _, name := range []string{"bflow_access", "bflow_id", "bflow_refresh"} {
		out = append(out, fmt.Sprintf(
			"%s=; Path=%s; Max-Age=0; HttpOnly; Secure; SameSite=None",
			name,
			prefix,
		))
	}
	return out
}

func cookie(values []string, name string) string {
	for _, raw := range values {
		for _, pair := range strings.Split(raw, ";") {
			key, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
			if ok && key == name {
				return value
			}
		}
	}
	return ""
}

func header(values map[string]string, name string) string {
	for key, value := range values {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}

func (h *Handler) originAllowed(value string) bool {
	if value == "" {
		return false
	}
	for _, allowed := range h.config.AllowedOrigins {
		if value == allowed {
			return true
		}
	}
	return false
}

func (h *Handler) endpoint(path string) string {
	domain := strings.TrimRight(h.config.CognitoDomain, "/")
	if !strings.HasPrefix(domain, "https://") {
		domain = "https://" + domain
	}
	return domain + path
}
