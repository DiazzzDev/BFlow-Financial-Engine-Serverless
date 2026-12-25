package effects

import (
	"embed"
	"fmt"
	"html/template"
	"strings"
	"time"
)

//go:embed templates/email/*/*.html
var emailTemplates embed.FS

type budgetEmailData struct {
	WalletName, UserName, Spent, BudgetLimit, SupportEmail string
	LogoURL, ManageURL                                     string
	Percentage, Year                                       int
}

func renderBudgetGroupSuccess(language string, notification Notification, recipient Recipient, settings EmailSettings) (string, error) {
	locale := "en"
	if strings.EqualFold(language, "es") || strings.EqualFold(language, "ES") {
		locale = "es"
	}
	source, err := emailTemplates.ReadFile("templates/email/" + locale + "/budget-group-success.html")
	if err != nil && locale == "es" {
		source, err = emailTemplates.ReadFile("templates/email/en/budget-group-success.html")
	}
	if err != nil {
		return "", fmt.Errorf("load budget success email template: %w", err)
	}
	parsed, err := template.New("budget-group-success").Parse(string(source))
	if err != nil {
		return "", fmt.Errorf("parse budget success email template: %w", err)
	}
	data := budgetEmailData{WalletName: notification.WalletName, UserName: recipient.Name,
		Spent: notification.Spent, BudgetLimit: notification.BudgetLimit, Percentage: notification.Percentage,
		SupportEmail: settings.SupportEmail, LogoURL: settings.LogoURL,
		ManageURL: strings.TrimRight(settings.FrontendURL, "/") + "/budgets", Year: time.Now().UTC().Year()}
	var rendered strings.Builder
	if err := parsed.Execute(&rendered, data); err != nil {
		return "", fmt.Errorf("render budget success email template: %w", err)
	}
	return rendered.String(), nil
}
