package effects

import (
	"context"
	"fmt"
	"html/template"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/diazzzdev/bflow-serverless/internal/platform/secrets"
)

// ContactMailer is the public type used by this package.
type ContactMailer struct {
	sender       EmailSender
	supportEmail string
	logoURL      string
}

type contactEmailData struct {
	Name, Email, Subject, Message, LogoURL string
	Year                                   int
}

// NewContactMailer constructs a new ContactMailer.
func NewContactMailer(sender EmailSender, supportEmail, logoURL string) *ContactMailer {
	return &ContactMailer{sender: sender, supportEmail: supportEmail, logoURL: logoURL}
}

// NewAWSContactMailer constructs a new AWSContactMailer.
func NewAWSContactMailer(ctx context.Context, config aws.Config) (*ContactMailer, error) {
	fromValue, err := secrets.Value(ctx, "AWS_SES_FROM_EMAIL", "AWS_SES_FROM_EMAIL_PARAMETER_NAME")
	if err != nil {
		return nil, err
	}
	from, err := secrets.Resolve(ctx, ssm.NewFromConfig(config), fromValue)
	if err != nil {
		return nil, fmt.Errorf("resolve contact SES sender: %w", err)
	}
	return NewContactMailer(NewSESAdapter(sesv2.NewFromConfig(config), from), os.Getenv("SUPPORT_EMAIL"), os.Getenv("APP_EMAIL_LOGO_URL")), nil
}

// SendContact performs the corresponding operation for this package.
func (mailer *ContactMailer) SendContact(ctx context.Context, name, email, subject, message string) error {
	source, err := emailTemplates.ReadFile("templates/email/en/contact-message.html")
	if err != nil {
		return fmt.Errorf("load contact email template: %w", err)
	}
	parsed, err := template.New("contact-message").Parse(string(source))
	if err != nil {
		return fmt.Errorf("parse contact email template: %w", err)
	}
	data := contactEmailData{Name: name, Email: email, Subject: subject,
		Message: message, LogoURL: mailer.logoURL, Year: time.Now().UTC().Year()}
	var body strings.Builder
	if err := parsed.Execute(&body, data); err != nil {
		return fmt.Errorf("render contact email template: %w", err)
	}
	if mailer.sender == nil || strings.TrimSpace(mailer.supportEmail) == "" {
		return fmt.Errorf("contact email sender or support address is not configured")
	}
	if err := mailer.sender.Send(ctx, Email{To: mailer.supportEmail, Subject: "[BFlow Contact] " + subject, HTML: body.String()}); err != nil {
		return fmt.Errorf("send contact message email: %w", err)
	}
	return nil
}
