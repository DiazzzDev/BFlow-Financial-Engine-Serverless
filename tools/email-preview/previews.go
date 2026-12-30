package main

import (
	"context"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

type preview struct {
	name, locale string
	email        effects.Email
}

type previewStep struct {
	name   string
	locale string
	send   func() error
}

type captureSender struct{ messages []effects.Email }

func (sender *captureSender) Send(_ context.Context, email effects.Email) error {
	sender.messages = append(sender.messages, email)
	return nil
}

type previewNotificationStore struct{ locale string }

func (store previewNotificationStore) Recipient(context.Context, string) (effects.Recipient, error) {
	return effects.Recipient{Email: "member@example.test", Name: "Alex Example", Language: store.locale}, nil
}

func (previewNotificationStore) EnabledTokens(context.Context, string) ([]effects.DeviceToken, error) {
	return nil, nil
}

func (previewNotificationStore) DisableToken(context.Context, string) error { return nil }

func renderPreviews(locale string) ([]preview, error) {
	if locale != "en" && locale != "es" {
		return nil, fmt.Errorf("unsupported locale %q; use en or es", locale)
	}
	ctx, sender := context.Background(), &captureSender{}
	settings := effects.EmailSettings{FrontendURL: "https://app.example.test", LogoURL: "https://cdn.example.test/logo.png", SupportEmail: "support@example.test"}
	result := make([]preview, 0, 7)
	for _, step := range previewSteps(ctx, sender, settings, locale) {
		item, err := capturePreview(step, sender)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

func previewSteps(ctx context.Context, sender *captureSender, settings effects.EmailSettings, locale string) []previewStep {
	accountMailer := effects.NewAccountDeletionMailer(sender, settings)
	templateMailer := effects.NewTemplateMailer(sender, settings)
	walletMailer := effects.NewWalletInvitationMailer(sender, settings.LogoURL, settings.SupportEmail, settings.FrontendURL)
	budgetMailer := effects.NewNotificationDispatcher(previewNotificationStore{locale: locale}, sender, nil, settings)
	return []previewStep{
		{"account deletion requested", locale, func() error {
			return accountMailer.SendRequested(ctx, "member@example.test", "Alex Example", locale, time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC))
		}},
		{"account deletion cancelled", locale, func() error { return accountMailer.SendCancelled(ctx, "member@example.test", "Alex Example", locale) }},
		{"wallet invitation", locale, func() error {
			return walletMailer.Send(ctx, "member@example.test", "Taylor Example", "Shared Wallet", "preview-token", "January 15, 2027 at 12:00 PM UTC", locale)
		}},
		{"recurring transaction failed", locale, func() error {
			return templateMailer.SendRecurringFailure(ctx, effects.RecurringFailureEmail{To: "member@example.test", UserName: "Alex Example", TransactionTitle: "Monthly rent", Amount: "900.00", Reason: "insufficient balance", Attempts: 2, Language: locale})
		}},
		{"subscription renewal reminder", locale, func() error {
			return templateMailer.SendRenewalReminder(ctx, effects.RenewalReminderEmail{To: "member@example.test", UserName: "Alex Example", PlanName: "Plus", Amount: "9.99", RenewalDate: "January 15, 2027", CheckoutURL: "https://app.example.test/billing", Language: locale})
		}},
		{"shared budget completed", locale, func() error {
			return budgetMailer.BeforeCommit(ctx, effects.Notification{ID: "preview", UserID: "preview-user", Type: "BUDGET_GROUP_SUCCESS", WalletName: "Shared Wallet", BudgetLimit: "500.00", Spent: "430.00", Percentage: 86})
		}},
		{"contact message (English support template)", "en", func() error {
			return effects.NewContactMailer(sender, settings.SupportEmail, settings.LogoURL).SendContact(ctx, "Alex Example", "alex@example.test", "Preview subject", "Synthetic preview message")
		}},
	}
}

func capturePreview(step previewStep, sender *captureSender) (preview, error) {
	before := len(sender.messages)
	if err := step.send(); err != nil {
		return preview{}, fmt.Errorf("render %s preview: %w", step.name, err)
	}
	if len(sender.messages) != before+1 {
		return preview{}, fmt.Errorf("render %s preview: sender captured %d messages", step.name, len(sender.messages)-before)
	}
	return preview{name: step.name, locale: step.locale, email: sender.messages[before]}, nil
}
