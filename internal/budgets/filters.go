package budgets

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func parseFilter(values url.Values) (Filter, error) {
	walletID, err := optionalUUID(values.Get("walletId"), "walletId")
	if err != nil {
		return Filter{}, err
	}
	categoryID, err := optionalUUID(values.Get("categoryId"), "categoryId")
	if err != nil {
		return Filter{}, err
	}
	scope, err := optionalEnum(values.Get("scope"), "WALLET", "WALLET_CATEGORY", "CATEGORY_GLOBAL")
	if err != nil {
		return Filter{}, err
	}
	period, err := optionalEnum(values.Get("period"), "DAILY", "WEEKLY", "MONTHLY", "YEARLY")
	if err != nil {
		return Filter{}, err
	}
	status, err := optionalEnum(values.Get("status"), "OK", "WARNING", "CRITICAL", "EXCEEDED")
	if err != nil {
		return Filter{}, err
	}
	return Filter{
		Query: strings.TrimSpace(values.Get("query")), WalletID: walletID,
		CategoryID: categoryID, Scope: scope, Period: period, Status: status,
	}, nil
}

func optionalUUID(value, name string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	if !apigw.ValidUUID(value) {
		return nil, fmt.Errorf("%s must be a UUID", name)
	}
	return &value, nil
}

func optionalEnum(value string, accepted ...string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	normalized := strings.ToUpper(value)
	for _, option := range accepted {
		if normalized == option {
			return &normalized, nil
		}
	}
	return nil, fmt.Errorf("invalid enum value")
}
