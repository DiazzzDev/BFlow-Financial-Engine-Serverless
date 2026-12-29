package subscriptions

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/polarclient"
)

type polarProvider struct {
	client           *polarclient.Client
	monthlyProductID string
	yearlyProductID  string
	appBaseURL       string
}

// NewPolarProvider adapts the Polar API client to subscription operations.
func NewPolarProvider(client *polarclient.Client, monthlyProductID, yearlyProductID, appBaseURL string) Provider {
	return &polarProvider{client: client, monthlyProductID: monthlyProductID, yearlyProductID: yearlyProductID, appBaseURL: strings.TrimRight(appBaseURL, "/")}
}

func (provider *polarProvider) CreateCheckout(ctx context.Context, user User, plan Plan) (Checkout, error) {
	productID := provider.monthlyProductID
	if strings.EqualFold(plan.BillingPeriod, "YEARLY") {
		productID = provider.yearlyProductID
	}
	if strings.TrimSpace(productID) == "" {
		return Checkout{}, fmt.Errorf("polar product is not configured")
	}
	result, err := provider.client.CreateCheckout(ctx, polarclient.CheckoutRequest{ProductID: productID, CustomerEmail: user.Email, ExternalCustomerID: user.ID, SuccessURL: provider.appBaseURL + "/billing/success?checkout_id={CHECKOUT_ID}", ReturnURL: provider.appBaseURL + "/pricing"})
	if err != nil {
		return Checkout{}, err
	}
	return Checkout{ID: result.ID, URL: result.URL}, nil
}
func (provider *polarProvider) CreatePortal(ctx context.Context, customerID string) (string, error) {
	return provider.client.CreatePortal(ctx, customerID)
}
func (provider *polarProvider) Cancel(ctx context.Context, subscriptionID string) error {
	return provider.client.Cancel(ctx, url.PathEscape(subscriptionID))
}
