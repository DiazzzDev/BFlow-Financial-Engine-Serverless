package polarclient

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

// Client calls Polar's checkout and subscription APIs.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// CheckoutRequest contains the values Polar needs to start a checkout.
type CheckoutRequest struct {
	ProductID, CustomerEmail, ExternalCustomerID, SuccessURL, ReturnURL string
}

// Checkout describes the checkout session returned by Polar.
type Checkout struct{ ID, URL string }

// New creates a Polar API client for the selected environment.
func New(environment, token string, client *http.Client) *Client {
	baseURL := "https://sandbox-api.polar.sh"
	if strings.EqualFold(environment, "production") {
		baseURL = "https://api.polar.sh"
	}
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	return &Client{baseURL: baseURL, token: token, http: client}
}

// CreateCheckout creates a subscription checkout session.
func (client *Client) CreateCheckout(ctx context.Context, input CheckoutRequest) (Checkout, error) {
	body := map[string]any{
		"products": []string{input.ProductID}, "customer_email": input.CustomerEmail,
		"external_customer_id": input.ExternalCustomerID,
		"metadata":             map[string]string{"userId": input.ExternalCustomerID},
		"success_url":          input.SuccessURL, "return_url": input.ReturnURL,
		"allow_trial": true, "trial_interval": "day", "trial_interval_count": 7,
	}
	var result struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := client.request(ctx, http.MethodPost, "/v1/checkouts", body, &result); err != nil {
		return Checkout{}, fmt.Errorf("create Polar checkout: %w", err)
	}
	if result.ID == "" || result.URL == "" {
		return Checkout{}, fmt.Errorf("polar returned an invalid checkout")
	}
	return Checkout{ID: result.ID, URL: result.URL}, nil
}

// CreatePortal creates a customer portal session for a Polar customer.
func (client *Client) CreatePortal(ctx context.Context, customerID string) (string, error) {
	var result struct {
		URL string `json:"url"`
	}
	if err := client.request(ctx, http.MethodPost, "/v1/customer-portal/sessions", map[string]string{"customer_id": customerID}, &result); err != nil {
		return "", fmt.Errorf("create Polar customer portal: %w", err)
	}
	if result.URL == "" {
		return "", fmt.Errorf("polar returned an invalid customer portal")
	}
	return result.URL, nil
}

// Cancel schedules a Polar subscription to cancel at the end of its period.
func (client *Client) Cancel(ctx context.Context, subscriptionID string) error {
	return client.request(ctx, http.MethodPatch, "/v1/subscriptions/"+subscriptionID, map[string]bool{"cancel_at_period_end": true}, nil)
}

func (client *Client) request(ctx context.Context, method, path string, input, output any) error {
	if client.token == "" {
		return fmt.Errorf("polar is not configured")
	}
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode Polar request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, client.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("build Polar request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.http.Do(request)
	if err != nil {
		return fmt.Errorf("send Polar request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		return fmt.Errorf("polar API returned HTTP %d", response.StatusCode)
	}
	if output != nil {
		if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(output); err != nil {
			return fmt.Errorf("decode Polar response: %w", err)
		}
	}
	return nil
}
