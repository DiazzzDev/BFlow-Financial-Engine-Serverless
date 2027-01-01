package effects

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestNotificationDispatcherUsesMonolithBudgetTemplate(t *testing.T) {
	store := &fakeNotificationStore{recipient: Recipient{Email: "member@example.test", Name: "Member & One", Language: "EN"}}
	email := &fakeEmailSender{}
	dispatcher := NewNotificationDispatcher(store, email, EmailSettings{
		FrontendURL: "https://app.example.test/", LogoURL: "https://cdn.example.test/logo.png", SupportEmail: "support@example.test",
	})
	notification := Notification{ID: "notice-7", UserID: "user-2", Type: "BUDGET_GROUP_SUCCESS",
		Message: "Shared wallet stayed within budget this period", WalletName: "Home & Family", BudgetLimit: "500.00", Spent: "430.00", Percentage: 86}
	if err := dispatcher.BeforeCommit(context.Background(), notification); err != nil {
		t.Fatal(err)
	}
	if email.email.To != "member@example.test" || email.email.Subject != "Home & Family stayed within budget" {
		t.Fatalf("email metadata=%+v", email.email)
	}
	for _, value := range []string{"Member &amp; One", "Home &amp; Family", "500.00", "430.00", "86%", "https://app.example.test/budgets"} {
		if !strings.Contains(email.email.HTML, value) {
			t.Errorf("rendered monolith email template lacks %q", value)
		}
	}
	if strings.Contains(email.email.HTML, "[[${") || !strings.Contains(email.email.HTML, "BFlow Studio") {
		t.Fatalf("template was not fully rendered or source footer missing")
	}
}

func TestNotificationDispatcherPreservesSimpleBudgetEmailSubjectAndBody(t *testing.T) {
	store := &fakeNotificationStore{recipient: Recipient{Email: "owner@example.test", Language: "ES"}}
	email := &fakeEmailSender{}
	dispatcher := NewNotificationDispatcher(store, email, EmailSettings{})
	notice := Notification{ID: "n", UserID: "u", Type: "BUDGET_WARNING", Message: "You have used 82% of your budget"}
	if err := dispatcher.BeforeCommit(context.Background(), notice); err != nil {
		t.Fatal(err)
	}
	if email.email.Subject != "Budget Warning" || email.email.HTML != notice.Message {
		t.Fatalf("budget email differs from monolith: %+v", email.email)
	}
}

func TestNotificationDispatcherDoesNotFailTransactionWhenSESRejectsEmail(t *testing.T) {
	store := &fakeNotificationStore{recipient: Recipient{Email: "owner@example.test", Language: "EN"}}
	email := &fakeEmailSender{err: errors.New("simulated SES rejection")}
	dispatcher := NewNotificationDispatcher(store, email, EmailSettings{})
	notice := Notification{ID: "n", UserID: "u", Type: "BUDGET_EXCEEDED", Message: "You exceeded your budget"}
	if err := dispatcher.BeforeCommit(context.Background(), notice); err != nil {
		t.Fatalf("SES rejection must not abort the financial transaction: %v", err)
	}
	if email.email.To != "owner@example.test" || email.email.Subject != "Budget Exceeded" {
		t.Fatalf("attempted email=%+v", email.email)
	}
}

type fakeNotificationStore struct {
	recipient Recipient
}

func (store *fakeNotificationStore) Recipient(context.Context, string) (Recipient, error) {
	return store.recipient, nil
}

type fakeEmailSender struct {
	email Email
	err   error
}

func (sender *fakeEmailSender) Send(_ context.Context, email Email) error {
	sender.email = email
	return sender.err
}
