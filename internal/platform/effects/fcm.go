package effects

import (
	"bytes"
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

// ErrDeviceUnregistered identifies an error condition reported by this package.
var ErrDeviceUnregistered = errors.New("FCM device is unregistered")

// FCMAdapter is the public type used by this package.
type FCMAdapter struct {
	account   serviceAccount
	key       *rsa.PrivateKey
	client    *http.Client
	endpoint  string
	wait      func(context.Context, time.Duration) error
	mu        sync.Mutex
	access    string
	expiresAt time.Time
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

// NewFCMAdapter constructs a new FCMAdapter.
func NewFCMAdapter(credentials []byte, client *http.Client) (*FCMAdapter, error) {
	account, key, err := parseServiceAccount(credentials)
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = http.DefaultClient
	}
	return &FCMAdapter{account: account, key: key, client: client,
		endpoint: "https://fcm.googleapis.com/v1/projects/" + url.PathEscape(account.ProjectID) + "/messages:send", wait: sleepContext}, nil
}

// Send performs the corresponding operation for this package.
func (adapter *FCMAdapter) Send(ctx context.Context, token string, message PushMessage) error {
	accessToken, err := adapter.accessToken(ctx)
	if err != nil {
		return err
	}
	payload := map[string]any{"message": map[string]any{"token": token,
		"notification": map[string]string{"title": message.Title, "body": message.Body},
		"data": map[string]string{"notificationId": message.NotificationID, "type": message.Type,
			"title": message.Title, "body": message.Body}}}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode FCM message: %w", err)
	}
	return adapter.sendMessage(ctx, body, accessToken)
}

func (adapter *FCMAdapter) sendMessage(ctx context.Context, body []byte, accessToken string) error {
	backoffStep := 0
	for attempt := 0; attempt <= 4; attempt++ {
		response, err := adapter.postMessage(ctx, body, accessToken)
		if err != nil {
			return err
		}
		if response.StatusCode >= 200 && response.StatusCode < 300 {
			if err := response.Body.Close(); err != nil {
				return fmt.Errorf("close FCM response body: %w", err)
			}
			return nil
		}
		delay, retry, advanceBackoff := retryDelay(response, backoffStep)
		if !retry || attempt == 4 {
			return responseError(response)
		}
		if err := response.Body.Close(); err != nil {
			return fmt.Errorf("close FCM retry response body: %w", err)
		}
		if advanceBackoff {
			backoffStep++
		}
		if err := adapter.wait(ctx, delay); err != nil {
			return fmt.Errorf("wait before FCM retry: %w", err)
		}
	}
	return errors.New("FCM retry limit reached")
}

func (adapter *FCMAdapter) postMessage(ctx context.Context, body []byte, accessToken string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, adapter.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create FCM request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	request.Header.Set("Content-Type", "application/json")
	response, err := adapter.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("send FCM request: %w", err)
	}
	return response, nil
}

func retryDelay(response *http.Response, backoffStep int) (time.Duration, bool, bool) {
	if response.StatusCode != http.StatusServiceUnavailable {
		return 0, false, false
	}
	if delay, valid := retryAfter(response.Header.Get("Retry-After")); valid {
		if delay > time.Minute {
			return 0, false, false
		}
		if delay > 0 {
			return delay, true, false
		}
	}
	if backoffStep > 6 {
		return time.Minute, true, true
	}
	return 500 * time.Millisecond * time.Duration(1<<backoffStep), true, true
}

func retryAfter(value string) (time.Duration, bool) {
	if seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
		return time.Duration(seconds) * time.Second, true
	}
	if parsed, err := http.ParseTime(value); err == nil {
		return time.Until(parsed), true
	}
	return 0, false
}

func responseError(response *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	closeErr := response.Body.Close()
	if unregisteredDevice(response.StatusCode, body) {
		return errors.Join(ErrDeviceUnregistered, closeResponseError(closeErr))
	}
	return errors.Join(fmt.Errorf("FCM returned status %d", response.StatusCode), closeResponseError(closeErr))
}

func closeResponseError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("close FCM response body: %w", err)
}

func unregisteredDevice(status int, body []byte) bool {
	var result struct {
		Error struct {
			Message string `json:"message"`
			Details []struct {
				Type      string `json:"@type"`
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &result)
	if strings.Contains(strings.ToLower(result.Error.Message), "notregistered") {
		return true
	}
	for _, detail := range result.Error.Details {
		if strings.HasSuffix(detail.Type, "FcmError") && detail.ErrorCode == "UNREGISTERED" {
			return true
		}
	}
	return status == http.StatusNotFound && strings.Contains(strings.ToLower(string(body)), "notregistered")
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (adapter *FCMAdapter) accessToken(ctx context.Context) (access string, returnErr error) {
	adapter.mu.Lock()
	defer adapter.mu.Unlock()
	if adapter.access != "" && time.Until(adapter.expiresAt) > time.Minute {
		return adapter.access, nil
	}
	assertion, err := signedAssertion(adapter.account, adapter.key, time.Now())
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, adapter.account.TokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("create FCM token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := adapter.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("request FCM access token: %w", err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			access = ""
			returnErr = errors.Join(returnErr, fmt.Errorf("close FCM token response body: %w", closeErr))
		}
	}()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("FCM token endpoint returned status %d", response.StatusCode)
	}
	var token tokenResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&token); err != nil {
		return "", fmt.Errorf("decode FCM access token response: %w", err)
	}
	if token.AccessToken == "" || token.ExpiresIn <= 0 {
		return "", errors.New("FCM token endpoint returned an invalid token")
	}
	adapter.access, adapter.expiresAt = token.AccessToken, time.Now().Add(time.Duration(token.ExpiresIn)*time.Second)
	return adapter.access, nil
}
