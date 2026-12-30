package effects

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBatchDeduplicatesPersistedNotifications(t *testing.T) {
	ctx, batch := WithBatch(context.Background())
	notification := Notification{ID: "notice-1", UserID: "user-1", Type: "BUDGET_WARNING"}
	Add(ctx, notification)
	Add(ctx, notification)
	if got := batch.Drain(); len(got) != 1 || got[0].ID != notification.ID {
		t.Fatalf("drained notifications=%+v", got)
	}
	if got := batch.Drain(); len(got) != 0 {
		t.Fatalf("second drain=%+v", got)
	}
}

//nolint:gocyclo // The integration-style test checks dispatch, template, retry, and FCM outcomes together.
func TestNotificationDispatcherUsesMonolithBudgetTemplateAndFCMContract(t *testing.T) {
	store := &fakeNotificationStore{recipient: Recipient{Email: "member@example.test", Name: "Member & One", Language: "EN"}, tokens: []DeviceToken{{ID: "device-1", Token: "dead"}, {ID: "device-2", Token: "live"}}}
	email, push := &fakeEmailSender{}, &fakePushSender{unregistered: "dead"}
	dispatcher := NewNotificationDispatcher(store, email, push, EmailSettings{
		FrontendURL: "https://app.example.test/", LogoURL: "https://cdn.example.test/logo.png", SupportEmail: "support@example.test",
	})
	notification := Notification{ID: "notice-7", UserID: "user-2", Type: "BUDGET_GROUP_SUCCESS", Title: "Team budget completed!",
		Message: "Shared wallet stayed within budget this period", WalletName: "Home & Family", BudgetLimit: "500.00", Spent: "430.00", Percentage: 86}
	if err := dispatcher.BeforeCommit(context.Background(), notification); err != nil {
		t.Fatal(err)
	}
	if len(push.messages) != 0 {
		t.Fatalf("FCM ran before notification commit: %+v", push.messages)
	}
	if err := dispatcher.Dispatch(context.Background(), notification); err != nil {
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
	if len(push.messages) != 2 || push.messages[1].NotificationID != notification.ID || push.messages[1].Type != notification.Type {
		t.Fatalf("FCM messages=%+v", push.messages)
	}
	if len(store.disabled) != 1 || store.disabled[0] != "device-1" {
		t.Fatalf("disabled stale tokens=%v", store.disabled)
	}
}

func TestNotificationDispatcherPreservesSimpleBudgetEmailSubjectAndBody(t *testing.T) {
	store := &fakeNotificationStore{recipient: Recipient{Email: "owner@example.test", Language: "ES"}}
	email := &fakeEmailSender{}
	dispatcher := NewNotificationDispatcher(store, email, nil, EmailSettings{})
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
	dispatcher := NewNotificationDispatcher(store, email, nil, EmailSettings{})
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
	tokens    []DeviceToken
	disabled  []string
}

func (store *fakeNotificationStore) Recipient(context.Context, string) (Recipient, error) {
	return store.recipient, nil
}

func (store *fakeNotificationStore) EnabledTokens(context.Context, string) ([]DeviceToken, error) {
	return store.tokens, nil
}

func (store *fakeNotificationStore) DisableToken(_ context.Context, id string) error {
	store.disabled = append(store.disabled, id)
	return nil
}

type fakeEmailSender struct {
	email Email
	err   error
}

func (sender *fakeEmailSender) Send(_ context.Context, email Email) error {
	sender.email = email
	return sender.err
}

type fakePushSender struct {
	unregistered string
	messages     []PushMessage
}

func (sender *fakePushSender) Send(_ context.Context, token string, message PushMessage) error {
	sender.messages = append(sender.messages, message)
	if token == sender.unregistered {
		return ErrDeviceUnregistered
	}
	return nil
}
