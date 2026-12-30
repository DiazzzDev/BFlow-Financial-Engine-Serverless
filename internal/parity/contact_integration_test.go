//go:build integration

package parity

import (
	"context"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/contact"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

type qDContactEmailFake struct{ sent int }

func (fake *qDContactEmailFake) Send(context.Context, effects.Email) error {
	fake.sent++
	return nil
}

func TestContactPostMatchesMonolithWithIsolatedEmailStub(t *testing.T) {
	sender := &qDContactEmailFake{}
	mailer := effects.NewContactMailer(sender, "support@example.test", "http://localhost/logo.png")
	handler := contact.NewHandler(mailer, nil)
	body := `{"name":"Q-D parity","email":"q-d@example.test","subject":"Isolated parity","message":"No real user data"}`
	assertQDEndpointParity(t, handler, "POST", "/api/v1/contact", "POST /api/v1/contact", "", body, "parity-owner", nil, nil)
	if sender.sent != 1 {
		t.Fatalf("Go contact mail attempts=%d want=1", sender.sent)
	}
}
