package effects

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

type accountDeletionEmailSenderFake struct{ messages []Email }

func (sender *accountDeletionEmailSenderFake) Send(_ context.Context, message Email) error {
	sender.messages = append(sender.messages, message)
	return nil
}

func TestAccountDeletionMailerUsesCorrectRecipientAndLocalizedTemplate(t *testing.T) {
	recipient := fmt.Sprintf("fixture-account-%d@example.test", time.Now().UnixNano())
	deadline := time.Date(2027, time.January, 3, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name, language, subject, title, body string
		requested                            bool
	}{
		{name: "requested-en", language: "EN", subject: "Your BFlow account deletion is scheduled", title: "Account deletion scheduled", body: "We received your request to delete your BFlow account. Your account and data will be permanently deleted on:", requested: true},
		{name: "requested-es", language: "ES", subject: "La eliminación de tu cuenta BFlow está programada", title: "Eliminación de cuenta programada", body: "Recibimos tu solicitud para eliminar tu cuenta BFlow. Tu cuenta y tus datos se eliminarán permanentemente el:", requested: true},
		{name: "cancelled-en", language: "EN", subject: "Your BFlow account deletion was cancelled", title: "Your account is active again", body: "Your account-deletion request has been cancelled. Your BFlow account is active again, and no data will be deleted."},
		{name: "cancelled-es", language: "ES", subject: "La eliminación de tu cuenta BFlow fue cancelada", title: "Tu cuenta está activa nuevamente", body: "Tu solicitud de eliminación de cuenta fue cancelada. Tu cuenta BFlow está activa nuevamente y no se eliminará ningún dato."},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			message := renderAccountDeletionTestEmail(t, testCase{test: test, recipient: recipient, deadline: deadline})
			assertAccountDeletionTestEmail(t, testCase{test: test, recipient: recipient, message: message})
		})
	}
}

type testCase struct {
	test struct {
		name, language, subject, title, body string
		requested                            bool
	}
	recipient string
	deadline  time.Time
	message   Email
}

func renderAccountDeletionTestEmail(t *testing.T, input testCase) Email {
	t.Helper()
	sender := &accountDeletionEmailSenderFake{}
	mailer := NewAccountDeletionMailer(sender, EmailSettings{FrontendURL: "https://app.example.test", LogoURL: "https://cdn.example.test/logo.png", SupportEmail: "help@example.test"})
	var err error
	if input.test.requested {
		err = mailer.SendRequested(context.Background(), input.recipient, "Pat", input.test.language, input.deadline)
	} else {
		err = mailer.SendCancelled(context.Background(), input.recipient, "Pat", input.test.language)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sender.messages))
	}
	return sender.messages[0]
}

func assertAccountDeletionTestEmail(t *testing.T, input testCase) {
	t.Helper()
	message := input.message
	if message.To != input.recipient || message.Subject != input.test.subject || !strings.Contains(message.HTML, "<html lang=\""+strings.ToLower(input.test.language)+"\">") ||
		!strings.Contains(message.HTML, "<title>"+input.test.title+"</title>") || !strings.Contains(message.HTML, input.test.body) {
		t.Fatalf("message does not match recipient/template: %+v", message)
	}
	if input.test.requested && !strings.Contains(message.HTML, "January 3, 2027") && input.test.language == "EN" {
		t.Fatalf("requested email is missing deletion date: %+v", message)
	}
}
