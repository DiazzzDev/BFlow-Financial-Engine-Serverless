package transactions

import (
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
)

func parseFilters(values url.Values, global bool) (Filters, error) {
	filter := Filters{}
	if err := parseTextFilters(values, &filter); err != nil {
		return Filters{}, err
	}
	if err := parseUUIDFilters(values, &filter); err != nil {
		return Filters{}, err
	}
	if global {
		if err := parseGlobalFilters(values, &filter); err != nil {
			return Filters{}, err
		}
	}
	if err := parseAmountFilters(values, &filter); err != nil {
		return Filters{}, err
	}
	return filter, nil
}

func parseTextFilters(values url.Values, filter *Filters) error {
	query := strings.TrimSpace(values.Get("query"))
	if query != "" {
		pattern := "%" + strings.ToUpper(query) + "%"
		filter.QueryPattern = &pattern
	}
	if value := values.Get("type"); value != "" {
		value = strings.ToUpper(value)
		if value != "INCOME" && value != "EXPENSE" && value != "TRANSFER" {
			return fmt.Errorf("invalid transaction type")
		}
		filter.Type = &value
	}
	return nil
}

func parseUUIDFilters(values url.Values, filter *Filters) error {
	contributors, err := uuidQueryList(values["contributorIds"])
	if err != nil {
		return err
	}
	categories, err := uuidQueryList(values["categoryIds"])
	if err != nil {
		return err
	}
	filter.HasContributors = len(contributors) != 0
	filter.HasCategories = len(categories) != 0
	if filter.HasContributors {
		value := strings.Join(contributors, ",")
		filter.ContributorIDs = &value
	}
	if filter.HasCategories {
		value := strings.Join(categories, ",")
		filter.CategoryIDs = &value
	}
	return nil
}

func parseGlobalFilters(values url.Values, filter *Filters) error {
	var err error
	filter.DateFrom, err = dateQueryValue(values.Get("dateFrom"))
	if err != nil {
		return err
	}
	filter.DateTo, err = dateQueryValue(values.Get("dateTo"))
	if err != nil {
		return err
	}
	filter.DateFromInstant, err = instantQueryValue(values.Get("dateFromInstant"))
	if err != nil {
		return err
	}
	filter.DateToExclusive, err = instantQueryValue(values.Get("dateToExclusiveInstant"))
	if err != nil {
		return err
	}
	if value := values.Get("filterWalletId"); value != "" {
		if !apigw.ValidUUID(value) {
			return fmt.Errorf("filterWalletId must be a UUID")
		}
		filter.FilterWalletID = &value
	}
	return nil
}

func parseAmountFilters(values url.Values, filter *Filters) error {
	var err error
	filter.MinimumAmount, err = decimalQueryValue(values.Get("minimumAmount"))
	if err != nil {
		return err
	}
	filter.MaximumAmount, err = decimalQueryValue(values.Get("maximumAmount"))
	if err != nil {
		return err
	}
	return nil
}

func uuidQueryList(values []string) ([]string, error) {
	var result []string
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if !apigw.ValidUUID(item) {
				return nil, fmt.Errorf("query list contains an invalid UUID")
			}
			result = append(result, item)
		}
	}
	return result, nil
}

func dateQueryValue(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, fmt.Errorf("date must use YYYY-MM-DD")
	}
	normalized := parsed.Format("2006-01-02")
	return &normalized, nil
}

func instantQueryValue(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, fmt.Errorf("instant must be RFC3339")
	}
	normalized := parsed.UTC().Format(time.RFC3339Nano)
	return &normalized, nil
}

func decimalQueryValue(value string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	if _, _, err := big.ParseFloat(value, 10, 256, big.ToNearestEven); err != nil {
		return nil, fmt.Errorf("amount must be numeric")
	}
	if _, err := strconv.ParseFloat(value, 64); err != nil {
		return nil, fmt.Errorf("amount must be finite")
	}
	return &value, nil
}
