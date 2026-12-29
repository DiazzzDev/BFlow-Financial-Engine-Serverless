package gmail

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

const (
	authorizeEndpoint = "https://accounts.google.com/o/oauth2/auth"
	tokenEndpoint     = "https://oauth2.googleapis.com/token"
	revokeEndpoint    = "https://oauth2.googleapis.com/revoke"
	gmailScope        = "https://www.googleapis.com/auth/gmail.readonly"
)

// OAuthConfig contains provider and application URLs for Gmail OAuth.
type OAuthConfig struct {
	ClientID, ClientSecret, APIBaseURL, FrontendURL string
	AuthorizationURL, TokenURL, RevocationURL       string
}

// OAuthClient manages Gmail OAuth state, tokens, and revocation.
type OAuthClient struct {
	repository OAuthRepository
	cipher     TokenCipher
	config     OAuthConfig
	httpClient *http.Client
	now        func() time.Time
	random     io.Reader
}

// NewOAuthClient creates the Gmail OAuth client.
func NewOAuthClient(repository OAuthRepository, cipher TokenCipher, config OAuthConfig, client *http.Client) *OAuthClient {
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	if config.AuthorizationURL == "" {
		config.AuthorizationURL = authorizeEndpoint
	}
	if config.TokenURL == "" {
		config.TokenURL = tokenEndpoint
	}
	if config.RevocationURL == "" {
		config.RevocationURL = revokeEndpoint
	}
	return &OAuthClient{repository: repository, cipher: cipher, config: config, httpClient: client, now: time.Now, random: rand.Reader}
}

// AuthorizationURL creates a one-time OAuth state and provider authorization URL.
func (client *OAuthClient) AuthorizationURL(ctx context.Context, userID string) (string, error) {
	if strings.TrimSpace(client.config.ClientID) == "" || strings.TrimSpace(client.config.ClientSecret) == "" {
		return "", fmt.Errorf("gmail OAuth is not configured")
	}
	entropy := make([]byte, 32)
	if _, err := io.ReadFull(client.random, entropy); err != nil {
		return "", fmt.Errorf("generate gmail OAuth state: %w", err)
	}
	state := base64.RawURLEncoding.EncodeToString(entropy)
	clear(entropy)
	if err := client.repository.CreateOAuthState(ctx, hashState(state), userID, client.now().Add(10*time.Minute)); err != nil {
		return "", fmt.Errorf("save gmail OAuth state: %w", err)
	}
	query := url.Values{
		"client_id":     {client.config.ClientID},
		"redirect_uri":  {client.redirectURI()},
		"response_type": {"code"},
		"scope":         {gmailScope},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
		"state":         {state},
	}
	return client.config.AuthorizationURL + "?" + query.Encode(), nil
}

// CompleteCallback consumes OAuth state, exchanges the code, and stores credentials.
func (client *OAuthClient) CompleteCallback(ctx context.Context, code, state string) (string, error) {
	if code == "" || state == "" {
		return client.settingsURL("error"), nil
	}
	user, found, err := client.repository.ConsumeOAuthState(ctx, hashState(state), client.now())
	if err != nil {
		return "", fmt.Errorf("consume gmail OAuth state: %w", err)
	}
	if !found {
		return client.settingsURL("invalid_oauth"), nil
	}
	tokens, err := client.exchange(ctx, url.Values{
		"code":          {code},
		"client_id":     {client.config.ClientID},
		"client_secret": {client.config.ClientSecret},
		"redirect_uri":  {client.redirectURI()},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		return client.settingsURL("oauth_error"), nil
	}
	if strings.TrimSpace(tokens.RefreshToken) == "" {
		return client.settingsURL("missing_refresh_token"), nil
	}
	encoded, err := client.cipher.Encrypt(ctx, tokens.RefreshToken)
	if err != nil {
		return client.settingsURL("oauth_error"), nil
	}
	walletID, found, err := client.repository.DefaultWallet(ctx, user.ID)
	if err != nil {
		return "", fmt.Errorf("load default gmail wallet: %w", err)
	}
	var wallet *string
	if found {
		wallet = &walletID
	}
	if err := client.repository.UpsertIntegration(ctx, user.ID, encoded, wallet); err != nil {
		return "", fmt.Errorf("save gmail integration: %w", err)
	}
	return client.settingsURL("connected"), nil
}

// AccessToken returns a valid Gmail access token, refreshing when required.
func (client *OAuthClient) AccessToken(ctx context.Context, integration Integration) (string, error) {
	refreshToken, err := client.cipher.Decrypt(ctx, integration.EncryptedRefreshToken)
	if err != nil {
		return "", ErrAuthorizationInvalid
	}
	tokens, err := client.exchange(ctx, url.Values{
		"client_id":     {client.config.ClientID},
		"client_secret": {client.config.ClientSecret},
		"refresh_token": {refreshToken},
		"grant_type":    {"refresh_token"},
	})
	clear([]byte(refreshToken))
	if err != nil {
		if errors.Is(err, errInvalidGrant) {
			if statusErr := client.repository.UpdateIntegrationStatus(ctx, integration.ID, "REVOKED"); statusErr != nil {
				return "", errors.Join(ErrAuthorizationInvalid, statusErr)
			}
		}
		return "", ErrAuthorizationInvalid
	}
	if tokens.AccessToken == "" {
		return "", ErrAuthorizationInvalid
	}
	return tokens.AccessToken, nil
}

// Revoke asks Google to revoke the supplied refresh token.
func (client *OAuthClient) Revoke(ctx context.Context, refreshToken string) error {
	var last error
	for attempt := 1; attempt <= 3; attempt++ {
		form := url.Values{"token": {refreshToken}}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.config.RevocationURL, strings.NewReader(form.Encode()))
		if err != nil {
			return fmt.Errorf("build gmail revocation request: %w", err)
		}
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response, err := client.httpClient.Do(request)
		if err == nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
			closeErr := response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 && closeErr == nil {
				return nil
			}
			last = fmt.Errorf("google revocation returned HTTP %d", response.StatusCode)
			if closeErr != nil {
				last = errors.Join(last, closeErr)
			}
		} else {
			last = err
		}
		if attempt < 3 {
			timer := time.NewTimer(time.Duration(attempt) * 250 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("gmail token revocation failed: %w", last)
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
}

var errInvalidGrant = errors.New("google rejected the refresh token")

func (client *OAuthClient) exchange(ctx context.Context, form url.Values) (tokenResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, client.config.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, fmt.Errorf("build google token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.httpClient.Do(request)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("send google token request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	var tokens tokenResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&tokens); err != nil {
		return tokenResponse{}, fmt.Errorf("decode google token response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if tokens.Error == "invalid_grant" {
			return tokenResponse{}, errInvalidGrant
		}
		return tokenResponse{}, fmt.Errorf("google token endpoint returned HTTP %d", response.StatusCode)
	}
	return tokens, nil
}

func (client *OAuthClient) redirectURI() string {
	return strings.TrimRight(client.config.APIBaseURL, "/") + "/api/v1/integrations/gmail/callback"
}

func (client *OAuthClient) settingsURL(result string) string {
	return strings.TrimRight(client.config.FrontendURL, "/") + "/settings?gmail=" + url.QueryEscape(result)
}

func hashState(state string) string {
	digest := sha256.Sum256([]byte(state))
	return hex.EncodeToString(digest[:])
}
