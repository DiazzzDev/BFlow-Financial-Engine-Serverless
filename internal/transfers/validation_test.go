package transfers

import (
	"errors"
	"strings"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func TestDecodeTransferValidation(t *testing.T) {
	valid := `{"fromWalletId":"00000000-0000-4000-8000-000000000201","toWalletId":"00000000-0000-4000-8000-000000000202","amount":25.50,"description":"Lunch"}`
	cases := []struct {
		name, body, wantMessage string
	}{
		{name: "valid transfer", body: valid},
		{name: "missing source", body: `{"toWalletId":"00000000-0000-4000-8000-000000000202","amount":1.00}`, wantMessage: "Source wallet id is required"},
		{name: "missing destination", body: `{"fromWalletId":"00000000-0000-4000-8000-000000000201","amount":1.00}`, wantMessage: "Destination wallet id is required"},
		{name: "missing amount", body: `{"fromWalletId":"00000000-0000-4000-8000-000000000201","toWalletId":"00000000-0000-4000-8000-000000000202"}`, wantMessage: "Transfer amount is required"},
		{name: "amount below minimum", body: strings.Replace(valid, "25.50", "0", 1), wantMessage: "Amount must be greater than 0"},
		{name: "amount exceeds maximum", body: strings.Replace(valid, "25.50", "1000000000.01", 1), wantMessage: "Amount exceeds maximum allowed"},
		{name: "amount scale exceeds digits", body: strings.Replace(valid, "25.50", "1.001", 1), wantMessage: "Amount must have up to 12 digits and 2 decimals"},
		{name: "description too long", body: strings.Replace(valid, "Lunch", strings.Repeat("x", 256), 1), wantMessage: "Description must not exceed 255 characters"},
		{name: "description invalid chars", body: strings.Replace(valid, "Lunch", "Lunch!", 1), wantMessage: "Description contains invalid characters"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := decode(test.body, false, map[string]string{"accept-language": "en"})
			if test.wantMessage == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var apiError *httpx.APIError
			if !errors.As(err, &apiError) || apiError.StatusCode() != 400 || !strings.Contains(apiError.Error(), test.wantMessage) {
				t.Fatalf("decode error=%v, want validation containing %q", err, test.wantMessage)
			}
		})
	}
}

func TestTransferDomainErrorsMatchMonolithMessages(t *testing.T) {
	cases := []struct {
		name, language, want string
		err                  error
	}{
		{name: "same wallet", language: "es", want: "No se puede transferir a la misma billetera.", err: ErrTransferSameWallet},
		{name: "currency mismatch", language: "en", want: "Origin and destination wallets must use the same currency.", err: ErrCurrencyMismatch},
		{name: "insufficient balance", language: "es", want: "Saldo insuficiente para el ajuste.", err: ErrInsufficientBalance},
		{name: "membership denied", language: "es", want: "No tienes acceso a esta billetera.", err: ErrTransferWalletDenied},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var apiError interface {
				Error() string
				StatusCode() int
			}
			mapped := mapError(test.err, test.language)
			if !errors.As(mapped, &apiError) || !strings.HasPrefix(apiError.Error(), test.want) {
				t.Fatalf("mapped error=%v, want %q", mapped, test.want)
			}
		})
	}
}
