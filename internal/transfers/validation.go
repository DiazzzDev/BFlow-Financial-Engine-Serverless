package transfers

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

type transferBody struct {
	FromWalletID *string      `json:"fromWalletId"`
	ToWalletID   *string      `json:"toWalletId"`
	Amount       *json.Number `json:"amount"`
	Description  *string      `json:"description"`
}

type fieldError struct {
	Field, Code, Message string
}

func (err fieldError) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Field   string `json:"field"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}{err.Field, err.Code, err.Message})
}

var descriptionPattern = regexp.MustCompile(`^[\p{L}0-9 .,'\-()&@#%/+:_]*$`)

func decode(body string, encoded bool, headers map[string]string) (TransferInput, error) {
	if encoded {
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return TransferInput{}, invalidBody(err)
		}
		body = string(decoded)
	}
	var value transferBody
	decoder := json.NewDecoder(strings.NewReader(body))
	if err := decoder.Decode(&value); err != nil {
		return TransferInput{}, invalidBody(err)
	}
	input := TransferInput{Language: i18n.Language(headers), Description: value.Description}
	if value.FromWalletID != nil {
		input.FromWalletID = strings.ToLower(*value.FromWalletID)
	}
	if value.ToWalletID != nil {
		input.ToWalletID = strings.ToLower(*value.ToWalletID)
	}
	if value.Amount != nil {
		input.Amount = value.Amount.String()
	}
	if err := validate(input); err != nil {
		return TransferInput{}, err
	}
	return input, nil
}

func validate(input TransferInput) error {
	fieldErrors := make([]fieldError, 0, 4)
	add := func(field, code, message string) { fieldErrors = append(fieldErrors, fieldError{field, code, message}) }
	if input.FromWalletID == "" {
		add("fromWalletId", "NotNull", "Source wallet id is required")
	} else if !apigw.ValidUUID(input.FromWalletID) {
		add("fromWalletId", "typeMismatch", "must be a valid UUID")
	}
	if input.ToWalletID == "" {
		add("toWalletId", "NotNull", "Destination wallet id is required")
	} else if !apigw.ValidUUID(input.ToWalletID) {
		add("toWalletId", "typeMismatch", "must be a valid UUID")
	}
	validateAmount(input.Amount, &fieldErrors)
	if input.Description != nil {
		if len([]rune(*input.Description)) > 255 {
			add("description", "Size", "Description must not exceed 255 characters")
		} else if !descriptionPattern.MatchString(*input.Description) {
			add("description", "Pattern", "Description contains invalid characters")
		}
	}
	if len(fieldErrors) == 0 {
		return nil
	}
	messages := make([]string, len(fieldErrors))
	for index, item := range fieldErrors {
		messages[index] = item.Field + ": " + item.Message
	}
	return httpx.ValidationFailure(strings.Join(messages, ", "), fieldErrors)
}

func validateAmount(value string, errors *[]fieldError) {
	add := func(code, message string) { *errors = append(*errors, fieldError{"amount", code, message}) }
	if value == "" {
		add("NotNull", "Transfer amount is required")
		return
	}
	amount, valid := new(big.Rat).SetString(value)
	if !valid {
		add("Digits", "Amount must have up to 12 digits and 2 decimals")
		return
	}
	if amount.Cmp(big.NewRat(1, 100)) < 0 {
		add("DecimalMin", "Amount must be greater than 0")
	}
	if amount.Cmp(big.NewRat(1000000000, 1)) > 0 {
		add("DecimalMax", "Amount exceeds maximum allowed")
	}
	if !validDigits(value) {
		add("Digits", "Amount must have up to 12 digits and 2 decimals")
	}
}

func validDigits(value string) bool {
	parts := strings.SplitN(strings.TrimPrefix(value, "+"), ".", 2)
	integer := strings.TrimPrefix(parts[0], "-")
	if len(integer) > 12 {
		return false
	}
	return len(parts) == 1 || len(parts[1]) <= 2
}

func invalidBody(cause error) error {
	return httpx.NewAPIError(400, "BAD_REQUEST", "Invalid request body", fmt.Errorf("decode transfer request: %w", cause))
}

func compareDecimal(left, right string) int {
	first, _ := new(big.Rat).SetString(left)
	second, _ := new(big.Rat).SetString(right)
	return first.Cmp(second)
}
