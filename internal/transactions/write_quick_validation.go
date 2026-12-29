package transactions

import (
	"encoding/base64"
	"math/big"
	"strings"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/i18n"
)

type quickWriteBody struct {
	Amount *json.Number `json:"amount"`
}

func decodeQuickWriteBody(body string, encoded bool, headers map[string]string) (QuickWriteInput, error) {
	if encoded {
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return QuickWriteInput{}, invalidWriteBody(err)
		}
		body = string(decoded)
	}
	var value quickWriteBody
	decoder := json.NewDecoder(strings.NewReader(body))
	if err := decoder.Decode(&value); err != nil {
		return QuickWriteInput{}, invalidWriteBody(err)
	}
	input := QuickWriteInput{Language: i18n.Language(headers)}
	if value.Amount != nil {
		input.Amount = value.Amount.String()
	}
	return input, validateQuickAmount(input)
}

func validateQuickAmount(input QuickWriteInput) error {
	key := ""
	switch {
	case input.Amount == "":
		key = "transaction.amount.required"
	case !amountPattern.MatchString(input.Amount):
		key = "transaction.amount.invalidFormat"
	default:
		amount, ok := new(big.Rat).SetString(input.Amount)
		if !ok || amount.Cmp(big.NewRat(1, 100)) < 0 {
			key = "transaction.amount.tooSmall"
		}
	}
	if key == "" {
		return nil
	}
	message, err := writeValidationMessage(key, input.Language)
	if err != nil {
		return err
	}
	field := writeFieldError{Field: "amount", Code: key, Message: message}
	return httpx.ValidationFailure("amount: "+message, []writeFieldError{field})
}
