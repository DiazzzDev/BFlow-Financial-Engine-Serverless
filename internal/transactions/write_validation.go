package transactions

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type writeBody struct {
	Title             *string      `json:"title"`
	Description       *string      `json:"description"`
	Amount            *json.Number `json:"amount"`
	Date              *string      `json:"date"`
	WalletID          *string      `json:"walletId"`
	CategoryID        *string      `json:"categoryId"`
	Source            *string      `json:"source"`
	Recurring         *bool        `json:"recurring"`
	RecurrencePattern *string      `json:"recurrencePattern"`
	ReceiptFileID     *string      `json:"receiptFileId"`
}

type writeFieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

var (
	titlePattern       = regexp.MustCompile(`^[\p{L}0-9 .,'\-()!?&@#%/+:_]+$`)
	descriptionPattern = regexp.MustCompile(`^[\p{L}0-9 .,'\-()!?&@#%/+:_]*$`)
	amountPattern      = regexp.MustCompile(`^[0-9]{1,13}(?:\.[0-9]{1,2})?$`)
)

//nolint:gocyclo // Body decoding preserves the existing content-type and legacy form behavior.
func decodeWriteBody(requestBody string, encoded bool, headers map[string]string) (WriteInput, error) {
	body := []byte(requestBody)
	if encoded {
		decoded, err := base64.StdEncoding.DecodeString(requestBody)
		if err != nil {
			return WriteInput{}, invalidWriteBody(err)
		}
		body = decoded
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	var value writeBody
	if err := decoder.Decode(&value); err != nil {
		return WriteInput{}, invalidWriteBody(err)
	}
	input := WriteInput{Source: "manual", Language: i18n.Language(headers)}
	if value.Title != nil {
		input.Title = *value.Title
	}
	input.Description = value.Description
	if value.Amount != nil {
		input.Amount = value.Amount.String()
	}
	if value.Date != nil {
		input.Date = *value.Date
	}
	if value.WalletID != nil {
		input.WalletID = *value.WalletID
	}
	input.CategoryID = value.CategoryID
	if value.Source != nil && strings.TrimSpace(*value.Source) != "" {
		input.Source = *value.Source
	}
	if value.Recurring != nil {
		input.Recurring = *value.Recurring
	}
	input.RecurrencePattern = value.RecurrencePattern
	if err := validateWriteInputLocalized(input, headers); err != nil {
		return WriteInput{}, err
	}
	if input.Date == "" {
		location, err := timex.LoadBusinessLocation()
		if err != nil {
			return WriteInput{}, fmt.Errorf("load transaction business timezone: %w", err)
		}
		input.Date = time.Now().In(location).Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", input.Date); err != nil {
		return WriteInput{}, invalidWriteBody(err)
	}
	if err := validateTransactionDate(input.Date, i18n.Language(headers)); err != nil {
		return WriteInput{}, err
	}
	return input, nil
}

func validateWriteInput(input WriteInput) error {
	return validateWriteFields(input, "es")
}

func validateWriteInputLocalized(input WriteInput, headers map[string]string) error {
	return validateWriteFields(input, i18n.Language(headers))
}

//nolint:gocyclo // Field checks keep the localized validation order stable for all transaction variants.
func validateWriteFields(input WriteInput, language string) error {
	fields := make([]writeFieldError, 0, 4)
	add := func(field, key string) {
		message, err := writeValidationMessage(key, language)
		if err == nil {
			fields = append(fields, writeFieldError{Field: field, Code: key, Message: message})
		}
	}
	if strings.TrimSpace(input.Title) == "" {
		add("title", "transaction.title.required")
	} else if len([]rune(input.Title)) > 50 {
		add("title", "transaction.title.size")
	} else if !titlePattern.MatchString(input.Title) {
		add("title", "transaction.title.invalidCharacters")
	}
	if input.Description != nil {
		if len([]rune(*input.Description)) > 100 {
			add("description", "transaction.description.size")
		} else if !descriptionPattern.MatchString(*input.Description) {
			add("description", "transaction.description.invalidCharacters")
		}
	}
	if input.Amount == "" {
		add("amount", "transaction.amount.required")
	} else if !amountPattern.MatchString(input.Amount) {
		add("amount", "transaction.amount.invalidFormat")
	} else if amount, ok := new(big.Rat).SetString(input.Amount); !ok || amount.Cmp(big.NewRat(1, 100)) < 0 {
		add("amount", "transaction.amount.tooSmall")
	} else if amount.Cmp(mustRat("999999999999999.99")) > 0 {
		add("amount", "transaction.amount.tooLarge")
	}
	if input.WalletID == "" {
		add("walletId", "transaction.walletId.required")
	}
	if input.RecurrencePattern != nil && *input.RecurrencePattern != "" && !validRecurrence(*input.RecurrencePattern) {
		add("recurrencePattern", "transaction.recurrencePattern.invalid")
	}
	if len(fields) == 0 {
		return nil
	}
	message := make([]string, len(fields))
	for index, field := range fields {
		message[index] = field.Field + ": " + field.Message
	}
	return httpx.ValidationFailure(strings.Join(message, ", "), fields)
}

func writeValidationMessage(key, language string) (string, error) {
	if key == "transaction.amount.invalidFormat" {
		if language == "en" {
			return "Amount must have at most 13 integer digits and 2 decimal places.", nil
		}
		return "El monto debe tener como máximo 13 dígitos enteros y 2 decimales.", nil
	}
	return i18n.Message(key, language)
}

func mustRat(value string) *big.Rat {
	parsed, _ := new(big.Rat).SetString(value)
	return parsed
}

func validRecurrence(value string) bool {
	switch value {
	case "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
		return true
	default:
		return false
	}
}

func validateTransactionDate(date, language string) error {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return invalidWriteBody(err)
	}
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return fmt.Errorf("load transaction business timezone: %w", err)
	}
	today := time.Now().In(location)
	todayDate := today.Format("2006-01-02")
	earliestDate := today.AddDate(-50, 0, 0).Format("2006-01-02")
	if date >= earliestDate && date <= todayDate {
		return nil
	}
	message, err := i18n.Message("transaction.date.outOfRangeWithBounds", language)
	if err != nil {
		return fmt.Errorf("resolve transaction date message: %w", err)
	}
	message = strings.ReplaceAll(message, "{0}", earliestDate)
	message = strings.ReplaceAll(message, "{1}", todayDate)
	field := writeFieldError{Field: "date", Code: "INVALID_TRANSACTION_DATE", Message: message}
	return httpx.ValidationFailure("date: "+message, []writeFieldError{field})
}

func invalidWriteBody(cause error) error {
	return httpx.NewAPIError(400, "BAD_REQUEST", "The transaction request body is invalid.", cause)
}
