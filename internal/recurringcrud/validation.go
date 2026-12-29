package recurringcrud

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
)

var titleCharacters = regexp.MustCompile(`^[\p{L}0-9 .,'\-()!?&@#%/+:_]+$`)
var descriptionCharacters = regexp.MustCompile(`^[\p{L}0-9 .,'\-()!?&@#%/+:_]*$`)
var decimalNumber = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

type fieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func decodeRequest(request apigw.Request, today time.Time) (input, error) {
	body := []byte(request.Body)
	if request.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(request.Body)
		if err != nil {
			return input{}, invalidBody(err)
		}
		body = decoded
	}
	var value requestBody
	if err := json.Unmarshal(body, &value); err != nil {
		return input{}, invalidBody(err)
	}
	result := input{Title: value.Title, Description: value.Description, WalletID: value.WalletID,
		CategoryID: value.CategoryID, Type: value.Type, Frequency: value.Frequency,
		Interval: 1, StartDate: dateOnly(today), Language: i18n.Language(request.Headers)}
	if value.Amount != nil {
		result.Amount = money.Decimal(value.Amount.String())
	}
	if value.IntervalValue != nil {
		result.Interval = *value.IntervalValue
	}
	if value.StartDate != nil {
		parsed, err := time.Parse("2006-01-02", *value.StartDate)
		if err != nil {
			return input{}, invalidBody(err)
		}
		result.StartDate, result.HasStartDate = localDate(parsed, today.Location()), true
	}
	if value.EndDate != nil {
		parsed, err := time.Parse("2006-01-02", *value.EndDate)
		if err != nil {
			return input{}, invalidBody(err)
		}
		local := localDate(parsed, today.Location())
		result.EndDate = &local
	}
	if !validOptionalUUID(value.WalletID) || !validOptionalUUID(value.CategoryID) {
		return input{}, invalidBody(fmt.Errorf("walletId and categoryId must be UUID values"))
	}
	return result, validate(result)
}

func validate(value input) error {
	validationErrors := make([]fieldError, 0, 8)
	validateTitle(value, &validationErrors)
	validateDescription(value, &validationErrors)
	validateAmount(value, &validationErrors)
	if err := validateTypeAndFrequency(value, &validationErrors); err != nil {
		return err
	}
	validateIntervalAndEndDate(value, &validationErrors)
	if len(validationErrors) == 0 {
		return nil
	}
	parts := make([]string, 0, len(validationErrors))
	for _, item := range validationErrors {
		parts = append(parts, item.Field+": "+item.Message)
	}
	return httpx.ValidationFailure(strings.Join(parts, ", "), validationErrors)
}

func validateTypeAndFrequency(value input, errors *[]fieldError) error {
	if value.Type == "" {
		addFieldError(errors, value.Language, "type", "NotNull", "recurring.type.required")
	} else if value.Type != "EXPENSE" && value.Type != "INCOME" {
		return invalidBody(fmt.Errorf("type is not a supported recurring type"))
	}
	if value.Frequency == "" {
		addFieldError(errors, value.Language, "frequency", "NotNull", "recurring.frequency.required")
	} else if !supportedFrequency(value.Frequency) {
		return invalidBody(fmt.Errorf("frequency is not a supported recurring frequency"))
	}
	return nil
}

func validateIntervalAndEndDate(value input, errors *[]fieldError) {
	if value.Interval < 1 || value.Interval > 365 {
		addFieldError(errors, value.Language, "intervalValue", "Min", "recurring.intervalValue.invalid")
	}
	if value.HasStartDate && value.EndDate != nil && value.EndDate.Before(value.StartDate) {
		addFieldError(errors, value.Language, "endDate", "AssertTrue", "recurring.endDate.beforeStart")
	}
}

func addFieldError(errors *[]fieldError, language, field, code, key string) {
	message, err := i18n.Message(key, language)
	if err == nil {
		*errors = append(*errors, fieldError{Field: field, Code: code, Message: message})
	}
}

func validateTitle(value input, errors *[]fieldError) {
	switch {
	case strings.TrimSpace(value.Title) == "":
		addFieldError(errors, value.Language, "title", "NotBlank", "transaction.title.required")
	case utf8.RuneCountInString(value.Title) < 1 || utf8.RuneCountInString(value.Title) > 50:
		addFieldError(errors, value.Language, "title", "Size", "transaction.title.size")
	case !titleCharacters.MatchString(value.Title):
		addFieldError(errors, value.Language, "title", "Pattern", "transaction.title.invalidCharacters")
	}
}

func validateDescription(value input, errors *[]fieldError) {
	if value.Description == nil {
		return
	}
	if utf8.RuneCountInString(*value.Description) > 100 {
		addFieldError(errors, value.Language, "description", "Size", "transaction.description.size")
	} else if !descriptionCharacters.MatchString(*value.Description) {
		addFieldError(errors, value.Language, "description", "Pattern", "transaction.description.invalidCharacters")
	}
}

func validateAmount(value input, errors *[]fieldError) {
	amount := string(value.Amount)
	switch {
	case amount == "":
		addFieldError(errors, value.Language, "amount", "NotNull", "transaction.amount.required")
	case !decimalNumber.MatchString(amount) || decimalDigitsInvalid(amount):
		addFieldError(errors, value.Language, "amount", "Digits", "transaction.amount.invalidFormat")
	case amountBelowMinimum(amount):
		addFieldError(errors, value.Language, "amount", "DecimalMin", "transaction.amount.tooSmall")
	}
}

func amountBelowMinimum(amount string) bool {
	parsed, ok := new(big.Rat).SetString(amount)
	return !ok || parsed.Cmp(big.NewRat(1, 100)) < 0
}

func decimalDigitsInvalid(value string) bool {
	value = strings.TrimPrefix(value, "-")
	parts := strings.SplitN(value, ".", 2)
	return len(strings.TrimLeft(parts[0], "0")) > 13 || (len(parts) == 2 && len(parts[1]) > 2)
}

func supportedFrequency(value string) bool {
	return value == "ONCE" || value == "DAILY" || value == "WEEKLY" || value == "MONTHLY" || value == "YEARLY"
}

func validOptionalUUID(value *string) bool {
	return value == nil || apigw.ValidUUID(*value)
}

func invalidBody(cause error) error {
	return httpx.NewAPIError(http.StatusBadRequest, "BAD_REQUEST", "The recurring request body is invalid.", cause)
}

func parseEndDate(body string, encoded bool) (*time.Time, error) {
	data := []byte(body)
	if encoded {
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return nil, invalidBody(err)
		}
		data = decoded
	}
	var value struct {
		EndDate *string `json:"endDate"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, invalidBody(err)
	}
	if value.EndDate == nil {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", *value.EndDate)
	if err != nil {
		return nil, invalidBody(err)
	}
	return &parsed, nil
}

func localDate(value time.Time, location *time.Location) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, location)
}
