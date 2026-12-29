package effects

import (
	"context"
	"strings"
	"testing"
)

type renewalTestSender struct{ email Email }

func (sender *renewalTestSender) Send(_ context.Context, email Email) error {
	sender.email = email
	return nil
}

func TestRenewalReminderEmailUsesLocalizedTemplate(t *testing.T) {
	for _, test := range []struct{ language, subject, phrase string }{{"en", "Pro plan is renewing soon", "Your plan renews soon"}, {"es", "El plan Pro se renueva pronto", "Tu plan Pro se renueva pronto"}} {
		sender := &renewalTestSender{}
		mailer := NewTemplateMailer(sender, EmailSettings{LogoURL: "https://assets.test/logo.png", SupportEmail: "help@example.test"})
		err := mailer.SendRenewalReminder(context.Background(), RenewalReminderEmail{To: "user@example.test", UserName: "Pat", PlanName: "Pro", Amount: "9.99", RenewalDate: "2027-01-01T00:00:00Z", CheckoutURL: "https://polar.test/checkout", Language: test.language})
		if err != nil {
			t.Fatal(err)
		}
		if sender.email.Subject != test.subject || !strings.Contains(sender.email.HTML, test.phrase) || !strings.Contains(sender.email.HTML, "https://polar.test/checkout") || !strings.Contains(sender.email.HTML, "help@example.test") {
			t.Fatalf("email subject=%q HTML missing expected localized content", sender.email.Subject)
		}
	}
}
