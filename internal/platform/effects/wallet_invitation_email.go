package effects

import (
	"context"
	"fmt"
	"html/template"
	"os"
	"strings"
)

// WalletInvitationMailer is the public type used by this package.
type WalletInvitationMailer struct {
	sender   EmailSender
	logo     string
	support  string
	frontend string
}

// NewWalletInvitationMailer constructs a new WalletInvitationMailer.
func NewWalletInvitationMailer(
	sender EmailSender,
	logo, support, frontend string,
) *WalletInvitationMailer {
	return &WalletInvitationMailer{
		sender:   sender,
		logo:     logo,
		support:  support,
		frontend: frontend,
	}
}

// Send performs the corresponding operation for this package.
func (m *WalletInvitationMailer) Send(
	ctx context.Context,
	to, inviter, wallet, token, expires, language string,
) error {
	parsed, err := walletInvitationTemplate(language)
	if err != nil {
		return err
	}
	return m.sendRendered(ctx, parsed, to, inviter, wallet, token, expires)
}

func (m *WalletInvitationMailer) sendRendered(ctx context.Context, parsed *template.Template, to, inviter, wallet, token, expires string) error {
	var body strings.Builder
	if err := parsed.Execute(&body, walletInvitationData(m, inviter, wallet, token, expires)); err != nil {
		return fmt.Errorf("render wallet invitation template: %w", err)
	}
	if m.sender == nil {
		return fmt.Errorf("wallet invitation sender is not configured")
	}
	return m.sender.Send(ctx, Email{To: to, Subject: "BFlow wallet invitation", HTML: body.String()})
}

// NewAWSWalletInvitationMailer constructs a new AWSWalletInvitationMailer.
func NewAWSWalletInvitationMailer(sender EmailSender) *WalletInvitationMailer {
	return NewWalletInvitationMailer(
		sender,
		os.Getenv("APP_EMAIL_LOGO_URL"),
		os.Getenv("SUPPORT_EMAIL"),
		os.Getenv("APP_FRONTEND_URL"),
	)
}
