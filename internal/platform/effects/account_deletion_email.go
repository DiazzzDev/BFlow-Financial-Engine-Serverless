package effects

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
)

// AccountDeletionMailer renders and sends account lifecycle messages.
type AccountDeletionMailer struct {
	sender   EmailSender
	settings EmailSettings
}

type accountDeletionEmailData struct {
	UserName, DeletionDate, AccountURL, SupportEmail, LogoURL string
	Year                                                      int
}

// NewAccountDeletionMailer builds a mailer with the supplied sender and links.
func NewAccountDeletionMailer(sender EmailSender, settings EmailSettings) *AccountDeletionMailer {
	return &AccountDeletionMailer{sender: sender, settings: settings}
}

// NewAWSAccountDeletionMailer resolves the SES sender address and configures SES.
func NewAWSAccountDeletionMailer(ctx context.Context, config aws.Config, settings EmailSettings) (*AccountDeletionMailer, error) {
	value, err := secrets.Value(ctx, "AWS_SES_FROM_EMAIL", "AWS_SES_FROM_EMAIL_PARAMETER_NAME")
	if err != nil {
		return nil, err
	}
	from, err := secrets.Resolve(ctx, ssm.NewFromConfig(config), value)
	if err != nil {
		return nil, fmt.Errorf("resolve account email sender: %w", err)
	}
	return NewAccountDeletionMailer(NewSESAdapter(sesv2.NewFromConfig(config), from), settings), nil
}

// SendRequested sends the localized account-deletion request message.
func (mailer *AccountDeletionMailer) SendRequested(ctx context.Context, to, name, language string, deadline time.Time) error {
	locale := accountEmailLocale(language)
	subject, title, intro, cancelText, button := requestedCopy(locale)
	return mailer.send(ctx, to, subject, "account-deletion-requested.html", locale,
		accountDeletionEmailData{UserName: name, DeletionDate: localizedDeletionDate(deadline, locale),
			AccountURL: mailer.settings.FrontendURL, SupportEmail: mailer.settings.SupportEmail,
			LogoURL: mailer.settings.LogoURL, Year: time.Now().UTC().Year()},
		template.FuncMap{"title": func() string { return title }, "intro": func() string { return intro },
			"cancelText": func() string { return cancelText }, "button": func() string { return button }})
}

// SendCancelled sends the localized account-deletion cancellation message.
func (mailer *AccountDeletionMailer) SendCancelled(ctx context.Context, to, name, language string) error {
	locale := accountEmailLocale(language)
	subject, title, intro, button := cancelledCopy(locale)
	return mailer.send(ctx, to, subject, "account-deletion-cancelled.html", locale,
		accountDeletionEmailData{UserName: name, AccountURL: mailer.settings.FrontendURL,
			SupportEmail: mailer.settings.SupportEmail, LogoURL: mailer.settings.LogoURL, Year: time.Now().UTC().Year()},
		template.FuncMap{"title": func() string { return title }, "intro": func() string { return intro }, "button": func() string { return button }})
}

func (mailer *AccountDeletionMailer) send(ctx context.Context, to, subject, file, locale string, data accountDeletionEmailData, functions template.FuncMap) error {
	if mailer.sender == nil {
		return fmt.Errorf("account deletion email sender is not configured")
	}
	source, err := emailTemplates.ReadFile("templates/email/" + locale + "/" + file)
	if err != nil {
		return fmt.Errorf("read account deletion email template: %w", err)
	}
	parsed, err := template.New(file).Funcs(functions).Parse(string(source))
	if err != nil {
		return fmt.Errorf("parse account deletion email template: %w", err)
	}
	var body strings.Builder
	if err := parsed.Execute(&body, data); err != nil {
		return fmt.Errorf("render account deletion email template: %w", err)
	}
	return mailer.sender.Send(ctx, Email{To: to, Subject: subject, HTML: body.String()})
}

func accountEmailLocale(language string) string {
	if strings.EqualFold(language, "EN") {
		return "en"
	}
	return "es"
}

func localizedDeletionDate(value time.Time, language string) string {
	value = value.UTC()
	if language == "en" {
		return value.Format("January 2, 2006")
	}
	months := []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	return fmt.Sprintf("%d de %s de %d", value.Day(), months[int(value.Month())-1], value.Year())
}

func requestedCopy(locale string) (string, string, string, string, string) {
	if locale == "en" {
		return "Your BFlow account deletion is scheduled", "Account deletion scheduled", "We received your request to delete your BFlow account. Your account and data will be permanently deleted on:", "Changed your mind? Sign in before that date and select Cancel account deletion on the deletion screen. Your account will immediately return to active.", "Go to BFlow"
	}
	return "La eliminación de tu cuenta BFlow está programada", "Eliminación de cuenta programada", "Recibimos tu solicitud para eliminar tu cuenta BFlow. Tu cuenta y tus datos se eliminarán permanentemente el:", "¿Cambiaste de opinión? Inicia sesión antes de esa fecha y selecciona Cancelar eliminación de cuenta en la pantalla de eliminación. Tu cuenta volverá a estar activa de inmediato.", "Ir a BFlow"
}

func cancelledCopy(locale string) (string, string, string, string) {
	if locale == "en" {
		return "Your BFlow account deletion was cancelled", "Your account is active again", "Your account-deletion request has been cancelled. Your BFlow account is active again, and no data will be deleted.", "Go to BFlow"
	}
	return "La eliminación de tu cuenta BFlow fue cancelada", "Tu cuenta está activa nuevamente", "Tu solicitud de eliminación de cuenta fue cancelada. Tu cuenta BFlow está activa nuevamente y no se eliminará ningún dato.", "Ir a BFlow"
}
