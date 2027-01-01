package effects

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// EmailSettings is the public type used by this package.
type EmailSettings struct{ FrontendURL, LogoURL, SupportEmail string }

// NotificationDispatcher is the public type used by this package.
type NotificationDispatcher struct {
	store    NotificationStore
	email    EmailSender
	settings EmailSettings
}

// NewNotificationDispatcher constructs a new NotificationDispatcher.
func NewNotificationDispatcher(store NotificationStore, email EmailSender, settings EmailSettings) *NotificationDispatcher {
	return &NotificationDispatcher{store: store, email: email, settings: settings}
}

// BeforeCommit performs the corresponding operation for this package.
func (dispatcher *NotificationDispatcher) BeforeCommit(ctx context.Context, notification Notification) error {
	if dispatcher.store == nil || dispatcher.email == nil || !strings.HasPrefix(notification.Type, "BUDGET_") {
		return nil
	}
	recipient, err := dispatcher.store.Recipient(ctx, notification.UserID)
	if err != nil {
		return fmt.Errorf("load notification recipient: %w", err)
	}
	if err := dispatcher.sendBudgetEmail(ctx, notification, recipient); err != nil {
		// The monolith keeps the in-app notification and financial write when
		// SES rejects the email. A provider outage must not roll back the write.
		slog.Warn("budget notification email delivery failed",
			"notification_id", notification.ID,
			"user_id", notification.UserID,
			"error", err)
	}
	return nil
}

func (dispatcher *NotificationDispatcher) sendBudgetEmail(ctx context.Context, notification Notification, recipient Recipient) error {
	if dispatcher.email == nil || !strings.HasPrefix(notification.Type, "BUDGET_") || recipient.Email == "" {
		return nil
	}
	subject, body, err := budgetEmailContent(notification, recipient, dispatcher.settings)
	if err != nil {
		return err
	}
	if err := dispatcher.email.Send(ctx, Email{To: recipient.Email, Subject: subject, HTML: body}); err != nil {
		return fmt.Errorf("send budget email: %w", err)
	}
	return nil
}

func budgetEmailContent(notification Notification, recipient Recipient, settings EmailSettings) (string, string, error) {
	if notification.Type == "BUDGET_GROUP_SUCCESS" {
		body, err := renderBudgetGroupSuccess(recipient.Language, notification, recipient, settings)
		if err != nil {
			return "", "", err
		}
		subject := notification.WalletName + " se mantuvo dentro del presupuesto"
		if strings.EqualFold(recipient.Language, "en") {
			subject = notification.WalletName + " stayed within budget"
		}
		return subject, body, nil
	}
	subject := map[string]string{"BUDGET_WARNING": "Budget Warning", "BUDGET_CRITICAL": "Budget Critical",
		"BUDGET_EXCEEDED": "Budget Exceeded", "BUDGET_SUCCESS": "Budget Completed"}[notification.Type]
	return subject, notification.Message, nil
}
