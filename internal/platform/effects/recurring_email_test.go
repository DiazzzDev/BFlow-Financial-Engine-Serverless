package effects

import (
	"context"
	"strings"
	"testing"
)

func TestRecurringFailureTemplateRendersLocalizedStates(t *testing.T) {
	tests := []struct {
		name, language, subject, phrase string
		deactivated                     bool
	}{
		{name: "English retry", language: "en", subject: `We couldn't process "Rent"`, phrase: "automatically try again", deactivated: false},
		{name: "English paused", language: "en", subject: `Action needed: "Rent" was paused`, phrase: "now paused", deactivated: true},
		{name: "Spanish retry", language: "es", subject: `No pudimos procesar "Rent"`, phrase: "Lo intentaremos de nuevo", deactivated: false},
		{name: "Spanish paused", language: "es", subject: `Acción requerida: "Rent" fue pausada`, phrase: "pausada", deactivated: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sender := &fakeEmailSender{}
			mailer := NewTemplateMailer(sender, EmailSettings{FrontendURL: "https://app.example.test", LogoURL: "https://cdn.example.test/logo.png", SupportEmail: "help@example.test"})
			message := RecurringFailureEmail{To: "member@example.test", UserName: "Ana & Luis", TransactionTitle: "Rent", Amount: "900.00", Reason: "insufficient funds", Attempts: 2, Deactivated: test.deactivated, Language: test.language}
			if err := mailer.SendRecurringFailure(context.Background(), message); err != nil {
				t.Fatal(err)
			}
			if sender.email.To != message.To || sender.email.Subject != test.subject {
				t.Fatalf("email header = %+v", sender.email)
			}
			for _, value := range []string{"Ana &amp; Luis", "Rent", "900.00", "insufficient funds", test.phrase, "https://app.example.test/recurring", "help@example.test"} {
				if !strings.Contains(sender.email.HTML, value) {
					t.Errorf("rendered template missing %q", value)
				}
			}
			if hasThymeleafAttribute(sender.email.HTML) || strings.Contains(sender.email.HTML, "[[${") {
				t.Fatal("rendered email retained Thymeleaf placeholders")
			}
		})
	}
}
