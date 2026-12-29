package effects

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

type walletInviteTemplateData struct {
	LogoURL, InviterName, WalletName, ExpiresAt string
	InvitationURL, SupportEmail                 string
	Year                                        int
}

func walletInvitationData(m *WalletInvitationMailer, inviter, wallet, token, expires string) walletInviteTemplateData {
	return walletInviteTemplateData{
		LogoURL:       m.logo,
		InviterName:   inviter,
		WalletName:    wallet,
		ExpiresAt:     expires,
		InvitationURL: strings.TrimRight(m.frontend, "/") + "/wallets/invitations/" + token,
		SupportEmail:  m.support,
		Year:          time.Now().UTC().Year(),
	}
}

func walletInvitationTemplate(language string) (*template.Template, error) {
	locale := "en"
	if strings.EqualFold(language, "es") {
		locale = "es"
	}
	raw, err := emailTemplates.ReadFile("templates/email/" + locale + "/wallet-invitation.html")
	if err != nil {
		return nil, fmt.Errorf("load wallet invitation template: %w", err)
	}
	source := strings.ReplaceAll(string(raw), `th:src="${logoUrl}"`, `src="{{.LogoURL}}"`)
	source = strings.ReplaceAll(source, `th:href="${invitationUrl}"`, `href="{{.InvitationURL}}"`)
	source = strings.ReplaceAll(source, `th:href="'mailto:' + ${supportEmail}"`, `href="mailto:{{.SupportEmail}}"`)
	source = replaceWalletInvitationFields(source)
	parsed, err := template.New("wallet-invitation").Parse(source)
	if err != nil {
		return nil, fmt.Errorf("parse wallet invitation template: %w", err)
	}
	return parsed, nil
}

func replaceWalletInvitationFields(source string) string {
	placeholders := map[string]string{
		"inviterName": "InviterName", "walletName": "WalletName", "expiresAt": "ExpiresAt",
		"invitationUrl": "InvitationURL", "supportEmail": "SupportEmail",
	}
	for key, field := range placeholders {
		source = strings.ReplaceAll(source, "[[${"+key+"}]]", "{{."+field+"}}")
	}
	return strings.ReplaceAll(source, "[[${year}]]", "{{.Year}}")
}
