package effects

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"
)

// RenewalReminderEmail contains the content and recipient for a renewal message.
type RenewalReminderEmail struct {
	To, UserName, PlanName, Amount, RenewalDate, CheckoutURL, Language string
}

type renewalEmailData struct {
	UserName, PlanName, Amount, RenewalDate, CheckoutURL string
	LogoURL, SupportEmail                                string
	Year                                                 int
}

// SendRenewalReminder renders and sends the localized subscription reminder.
func (mailer *TemplateMailer) SendRenewalReminder(ctx context.Context, message RenewalReminderEmail) error {
	locale := "es"
	if strings.EqualFold(message.Language, "en") {
		locale = "en"
	}
	source, err := emailTemplates.ReadFile("templates/email/" + locale + "/renewal-reminder.html")
	if err != nil && locale == "es" {
		source, err = emailTemplates.ReadFile("templates/email/en/renewal-reminder.html")
	}
	if err != nil {
		return fmt.Errorf("load renewal reminder template: %w", err)
	}
	converted := strings.NewReplacer(
		`th:src="${logoUrl}"`, `src="{{.LogoURL}}"`,
		`th:href="${checkoutUrl}"`, `href="{{.CheckoutURL}}"`,
		`th:href="'mailto:' + ${supportEmail}"`, `href="mailto:{{.SupportEmail}}"`,
		"[[${userName}]]", "{{.UserName}}",
		"[[${planName}]]", "{{.PlanName}}",
		"[[${amount}]]", "{{.Amount}}",
		"[[${renewalDate}]]", "{{.RenewalDate}}",
		"[[${checkoutUrl}]]", "{{.CheckoutURL}}",
		"[[${year}]]", "{{.Year}}",
		"[[${supportEmail}]]", "{{.SupportEmail}}",
	).Replace(string(source))
	parsed, err := template.New("renewal-reminder").Parse(converted)
	if err != nil {
		return fmt.Errorf("parse renewal reminder template: %w", err)
	}
	data := renewalEmailData{UserName: message.UserName, PlanName: message.PlanName, Amount: message.Amount, RenewalDate: message.RenewalDate, CheckoutURL: message.CheckoutURL, LogoURL: mailer.settings.LogoURL, SupportEmail: mailer.settings.SupportEmail, Year: time.Now().UTC().Year()}
	var rendered strings.Builder
	if err := parsed.Execute(&rendered, data); err != nil {
		return fmt.Errorf("render renewal reminder template: %w", err)
	}
	subject := "El plan " + message.PlanName + " se renueva pronto"
	if locale == "en" {
		subject = message.PlanName + " plan is renewing soon"
	}
	if err := mailer.sender.Send(ctx, Email{To: message.To, Subject: subject, HTML: rendered.String()}); err != nil {
		return fmt.Errorf("send renewal reminder email: %w", err)
	}
	return nil
}
