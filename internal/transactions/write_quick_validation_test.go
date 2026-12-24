package transactions

import (
	"net/http"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func TestDecodeQuickWriteBodyValidation(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		status int
	}{
		{name: "valid amount", body: `{"amount":12.50}`},
		{name: "missing amount", body: `{}`, status: http.StatusBadRequest},
		{name: "too small", body: `{"amount":0}`, status: http.StatusBadRequest},
		{name: "too many decimals", body: `{"amount":1.234}`, status: http.StatusBadRequest},
		{name: "too many integer digits", body: `{"amount":12345678901234}`, status: http.StatusBadRequest},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeQuickWriteBody(test.body, false, map[string]string{"accept-language": "es"})
			if test.status == 0 && err != nil {
				t.Fatalf("decodeQuickWriteBody() error = %v", err)
			}
			if test.status != 0 {
				apiError, ok := err.(*httpx.APIError)
				if !ok || apiError.StatusCode() != test.status {
					t.Fatalf("decodeQuickWriteBody() error = %v, want HTTP %d", err, test.status)
				}
			}
		})
	}
}
