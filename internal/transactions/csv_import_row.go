package transactions

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

var disallowedCSVMarkup = regexp.MustCompile(`(?i)<\s*(script|iframe|img|svg|a|object|embed|style|link)\b|javascript:|on\w+\s*=`)

func parseCSVRow(ctx context.Context, input csvRowInput, language string, lookup csvCategoryLookup) (parsedCSVRow, *string, error, error) {
	rawType, rawTypePointer := csvRowValue(input.record, input.mapping, csvType)
	title, _ := csvRowValue(input.record, input.mapping, csvTitle)
	title, err := sanitizeCSVTitle(title)
	if err != nil {
		return parsedCSVRow{}, rawTypePointer, err, nil
	}
	description, descriptionMarker := csvRowValue(input.record, input.mapping, csvDescription)
	if descriptionMarker != nil {
		description, err = sanitizeCSVField("description", description)
		if err != nil {
			return parsedCSVRow{}, rawTypePointer, err, nil
		}
	}
	amountText, _ := csvRowValue(input.record, input.mapping, csvAmount)
	amount, err := parseCSVAmount(amountText)
	if err != nil {
		return parsedCSVRow{}, rawTypePointer, err, nil
	}
	dateText, _ := csvRowValue(input.record, input.mapping, csvDate)
	date, err := parseCSVDate(dateText, language)
	if err != nil {
		return parsedCSVRow{}, rawTypePointer, err, nil
	}
	categoryName, _ := csvRowValue(input.record, input.mapping, csvCategory)
	category, kind, rowErr, fatalErr := resolveCSVCategory(ctx, lookup, categoryName)
	if rowErr != nil || fatalErr != nil {
		return parsedCSVRow{}, rawTypePointer, rowErr, fatalErr
	}
	if err := validateCSVDeclaredType(rawType, categoryName, kind); err != nil {
		return parsedCSVRow{}, rawTypePointer, err, nil
	}
	if err := validateCSVTitleLength(title); err != nil {
		return parsedCSVRow{}, rawTypePointer, err, nil
	}
	var descriptionPointer *string
	if descriptionMarker != nil {
		descriptionPointer = &description
	}
	return parsedCSVRow{rowNumber: input.rowNumber, kind: kind, title: strings.TrimSpace(title), description: descriptionPointer,
		amount: amount, date: date, categoryID: category.id}, rawTypePointer, nil, nil
}

func csvRowValue(record []string, mapping map[csvField]int, field csvField) (string, *string) {
	index, exists := mapping[field]
	if !exists {
		return "", nil
	}
	if index >= len(record) {
		return "", pointerToCSVValue("")
	}
	return record[index], pointerToCSVValue(record[index])
}

func pointerToCSVValue(value string) *string { return &value }

func sanitizeCSVTitle(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("Missing 'title' column") //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	return sanitizeCSVField("title", value)
}

func validateCSVTitleLength(value string) error {
	length := len(utf16.Encode([]rune(value)))
	if length < 5 || length > 50 {
		return fmt.Errorf("title must be between 5 and 50 characters")
	}
	return nil
}

func resolveCSVCategory(ctx context.Context, lookup csvCategoryLookup, name string) (resolvedCSVCategory, string, error, error) {
	if strings.TrimSpace(name) == "" {
		return resolvedCSVCategory{}, "", fmt.Errorf("Missing 'category' column"), nil //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	category, found, err := lookup(ctx, name)
	if err != nil {
		return resolvedCSVCategory{}, "", nil, err
	}
	if !found {
		return resolvedCSVCategory{}, "", fmt.Errorf("Category '%s' not found", name), nil //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	if category.typeName == "TRANSFER" {
		return resolvedCSVCategory{}, "", fmt.Errorf("Category '%s' is a transfer category; not supported", name), nil //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	if category.typeName == "EXPENSE" {
		return category, "EXPENSE", nil, nil
	}
	return category, "INCOME", nil, nil
}

func validateCSVDeclaredType(rawType, categoryName, kind string) error {
	if strings.TrimSpace(rawType) == "" {
		return nil
	}
	declared := strings.ToUpper(strings.TrimSpace(rawType))
	switch declared {
	case "TRANSFER":
		return fmt.Errorf("Transfers are not supported via import") //nolint:staticcheck // Keep the monolith's CSV validation text.
	case "EXPENSE", "INCOME":
		if declared != kind {
			return fmt.Errorf("type '%s' does not match category '%s' (%s)", rawType, categoryName, kind)
		}
	default:
		return fmt.Errorf("Invalid type '%s'. Expected EXPENSE or INCOME", rawType) //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	return nil
}

func sanitizeCSVField(name, value string) (string, error) {
	if disallowedCSVMarkup.MatchString(value) {
		return "", fmt.Errorf("%s contains disallowed HTML/script content", name)
	}
	if value != "" && strings.ContainsRune("=+-@\t", rune(value[0])) {
		return "'" + value, nil
	}
	return value, nil
}

func parseCSVDate(value, language string) (string, error) {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return time.Now().In(location).Format(time.DateOnly), nil
	}
	dateValue := strings.TrimSpace(value)
	date, err := time.Parse(time.DateOnly, dateValue)
	if err != nil {
		for _, pattern := range []string{"2/1/2006", "2-1-2006"} {
			if date, err = time.Parse(pattern, dateValue); err == nil {
				break
			}
		}
	}
	if err != nil {
		return "", fmt.Errorf("Invalid date '%s'. Expected yyyy-MM-dd or dd/MM/yyyy", value) //nolint:staticcheck // Keep the monolith's CSV validation text.
	}
	today := time.Now().In(location)
	earliest := today.AddDate(-50, 0, 0)
	dateText := date.Format(time.DateOnly)
	if dateText < earliest.Format(time.DateOnly) || dateText > today.Format(time.DateOnly) {
		message, messageErr := i18n.Message("transaction.date.outOfRangeWithBounds", language)
		if messageErr != nil {
			return "", messageErr
		}
		message = strings.ReplaceAll(message, "{0}", earliest.Format(time.DateOnly))
		message = strings.ReplaceAll(message, "{1}", today.Format(time.DateOnly))
		return "", fmt.Errorf("%s", message)
	}
	return dateText, nil
}
