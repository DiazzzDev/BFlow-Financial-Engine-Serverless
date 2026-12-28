package effects

import (
	"context"
	"fmt"
	"html/template"
	"os"
	"strings"
	"time"
)

type WalletInvitationMailer struct {
	sender   EmailSender
	logo     string
	support  string
	frontend string
}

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

func (m *WalletInvitationMailer) Send(
	ctx context.Context,
	to, inviter, wallet, token, expires, language string,
) error {
	locale := "en"
	if strings.EqualFold(language, "es") {
		locale = "es"
	}
	templatePath := "templates/email/" + locale + "/wallet-invitation.html"
	raw, err := emailTemplates.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("load wallet invitation template: %w", err)
	}

	source := string(raw)
	source = strings.ReplaceAll(source, `th:src="${logoUrl}"`, `src="{{.LogoURL}}"`)
	source = strings.ReplaceAll(
		source,
		`th:href="${invitationUrl}"`,
		`href="{{.InvitationURL}}"`,
	)
	source = strings.ReplaceAll(
		source,
		`th:href="'mailto:' + ${supportEmail}"`,
		`href="mailto:{{.SupportEmail}}"`,
	)

	placeholders := map[string]string{
		"inviterName":   "InviterName",
		"walletName":    "WalletName",
		"expiresAt":     "ExpiresAt",
		"invitationUrl": "InvitationURL",
		"supportEmail":  "SupportEmail",
	}
	for key, field := range placeholders {
		placeholder := "[[${" + key + "}]]"
		replacement := "{{." + field + "}}"
		source = strings.ReplaceAll(source, placeholder, replacement)
	}
	source = strings.ReplaceAll(source, "[[${year}]]", "{{.Year}}")

	parsed, parseErr := template.New("wallet-invitation").Parse(source)
	if parseErr != nil {
		return fmt.Errorf("parse wallet invitation template: %w", parseErr)
	}

	invitationURL := strings.TrimRight(m.frontend, "/") + "/wallets/invitations/" + token
	data := struct {
		LogoURL, InviterName, WalletName, ExpiresAt string
		InvitationURL, SupportEmail                 string
		Year                                        int
	}{
		LogoURL:       m.logo,
		InviterName:   inviter,
		WalletName:    wallet,
		ExpiresAt:     expires,
		InvitationURL: invitationURL,
		SupportEmail:  m.support,
		Year:          time.Now().UTC().Year(),
	}

	var body strings.Builder
	renderErr := parsed.Execute(&body, data)
	if renderErr != nil {
		return fmt.Errorf("render wallet invitation template: %w", renderErr)
	}
	if m.sender == nil {
		return fmt.Errorf("wallet invitation sender is not configured")
	}
	return m.sender.Send(ctx, Email{
		To:      to,
		Subject: "BFlow wallet invitation",
		HTML:    body.String(),
	})
}

func NewAWSWalletInvitationMailer(sender EmailSender) *WalletInvitationMailer {
	return NewWalletInvitationMailer(
		sender,
		os.Getenv("APP_EMAIL_LOGO_URL"),
		os.Getenv("SUPPORT_EMAIL"),
		os.Getenv("APP_FRONTEND_URL"),
	)
}
