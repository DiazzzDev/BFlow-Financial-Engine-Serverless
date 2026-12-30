package effects

import (
	"context"
	"fmt"
	"html/template"
	"regexp"
	"strings"
	"time"
)

// RecurringFailureEmail is the public type used by this package.
type RecurringFailureEmail struct {
	To, UserName, TransactionTitle, Amount, Reason, Language string
	Attempts                                                 int
	Deactivated                                              bool
}

// RecurringFailureMailer is the public type used by this package.
type RecurringFailureMailer interface {
	SendRecurringFailure(context.Context, RecurringFailureEmail) error
}

// TemplateMailer is the public type used by this package.
type TemplateMailer struct {
	sender   EmailSender
	settings EmailSettings
}

type recurringFailureData struct {
	UserName, TransactionTitle, Amount, Reason, SupportEmail string
	LogoURL, ManageURL                                       string
	Attempts                                                 int
	Deactivated                                              bool
	Year                                                     int
}

// NewTemplateMailer constructs a new TemplateMailer.
func NewTemplateMailer(sender EmailSender, settings EmailSettings) *TemplateMailer {
	return &TemplateMailer{sender: sender, settings: settings}
}

// SendRecurringFailure performs the corresponding operation for this package.
func (mailer *TemplateMailer) SendRecurringFailure(ctx context.Context, message RecurringFailureEmail) error {
	body, err := renderRecurringFailure(message, mailer.settings)
	if err != nil {
		return err
	}
	subject := recurringFailureSubject(message)
	if err := mailer.sender.Send(ctx, Email{To: message.To, Subject: subject, HTML: body}); err != nil {
		return fmt.Errorf("send recurring failure email: %w", err)
	}
	return nil
}

func recurringFailureSubject(message RecurringFailureEmail) string {
	if strings.EqualFold(message.Language, "en") {
		if message.Deactivated {
			return "Action needed: \"" + message.TransactionTitle + "\" was paused"
		}
		return "We couldn't process \"" + message.TransactionTitle + "\""
	}
	if message.Deactivated {
		return "Acción requerida: \"" + message.TransactionTitle + "\" fue pausada"
	}
	return "No pudimos procesar \"" + message.TransactionTitle + "\""
}

func renderRecurringFailure(message RecurringFailureEmail, settings EmailSettings) (string, error) {
	locale := "es"
	if strings.EqualFold(message.Language, "en") {
		locale = "en"
	}
	source, err := emailTemplates.ReadFile("templates/email/" + locale + "/recurring-transaction-failed.html")
	if err != nil && locale == "es" {
		source, err = emailTemplates.ReadFile("templates/email/en/recurring-transaction-failed.html")
	}
	if err != nil {
		return "", fmt.Errorf("load recurring failure email template: %w", err)
	}
	converted, err := convertRecurringTemplate(string(source))
	if err != nil {
		return "", err
	}
	parsed, err := template.New("recurring-transaction-failed").Parse(converted)
	if err != nil {
		return "", fmt.Errorf("parse recurring failure email template: %w", err)
	}
	data := recurringFailureData{UserName: message.UserName, TransactionTitle: message.TransactionTitle, Amount: message.Amount,
		Reason: message.Reason, Attempts: message.Attempts, Deactivated: message.Deactivated, SupportEmail: settings.SupportEmail,
		LogoURL: settings.LogoURL, ManageURL: strings.TrimRight(settings.FrontendURL, "/") + "/recurring", Year: time.Now().UTC().Year()}
	var rendered strings.Builder
	if err := parsed.Execute(&rendered, data); err != nil {
		return "", fmt.Errorf("render recurring failure email template: %w", err)
	}
	return rendered.String(), nil
}

func convertRecurringTemplate(source string) (string, error) {
	source = strings.ReplaceAll(source, ` xmlns:th="http://www.thymeleaf.org"`, "")
	for _, tag := range []string{"span", "p", "table"} {
		source = wrapConditional(source, tag, "if", " .Deactivated")
		source = wrapConditional(source, tag, "unless", " not .Deactivated")
	}
	for _, tag := range []string{"title", "h1"} {
		source = replaceConditionalText(source, tag)
	}
	source = strings.ReplaceAll(source, `th:src="${logoUrl}"`, `src="{{.LogoURL}}"`)
	source = strings.ReplaceAll(source, `th:href="${manageUrl}"`, `href="{{.ManageURL}}"`)
	source = strings.ReplaceAll(source, `th:href="'mailto:' + ${supportEmail}"`, `href="mailto:{{.SupportEmail}}"`)
	for _, name := range []string{"userName", "transactionTitle", "amount", "attempts", "reason", "year", "supportEmail"} {
		source = strings.ReplaceAll(source, "[[${"+name+"}]]", "{{."+titleCaseField(name)+"}}")
	}
	if hasThymeleafAttribute(source) || strings.Contains(source, "[[${") {
		return "", fmt.Errorf("unsupported Thymeleaf syntax %q in recurring failure email", remainingTemplateMarker(source))
	}
	return source, nil
}

func hasThymeleafAttribute(source string) bool {
	return regexp.MustCompile(`\s+th:[a-z]+`).MatchString(source)
}

func remainingTemplateMarker(source string) string {
	if marker := regexp.MustCompile(`\s+th:[a-z]+`).FindString(source); marker != "" {
		return strings.TrimSpace(marker)
	}
	index := strings.Index(source, "[[${")
	end := min(index+40, len(source))
	return strings.TrimSpace(source[index:end])
}

func wrapConditional(source, tag, attribute, condition string) string {
	pattern := regexp.MustCompile(`(?is)<` + tag + `\b[^>]*\s+th:` + attribute + `="\$\{deactivated\}"[^>]*>`)
	opening := pattern.FindStringIndex(source)
	if opening == nil {
		return source
	}
	close := conditionalElementEnd(source, opening[1], tag)
	if close < 0 {
		return source
	}
	cleanTag := regexp.MustCompile(`\s+th:`+attribute+`="\$\{deactivated\}"`).ReplaceAllString(source[opening[0]:opening[1]], "")
	return source[:opening[0]] + "{{if" + condition + "}}" + cleanTag + source[opening[1]:close] + "{{end}}" + source[close:]
}

func conditionalElementEnd(source string, start int, tag string) int {
	tokenPattern := regexp.MustCompile(`(?is)</?` + tag + `\b[^>]*>`)
	depth := 1
	for _, position := range tokenPattern.FindAllStringIndex(source[start:], -1) {
		token := source[start+position[0] : start+position[1]]
		if strings.HasPrefix(token, "</") {
			depth--
		} else if !strings.HasSuffix(strings.TrimSpace(token), "/>") {
			depth++
		}
		if depth == 0 {
			return start + position[1]
		}
	}
	return -1
}

func replaceConditionalText(source, tag string) string {
	pattern := regexp.MustCompile(`(?s)<` + tag + `([^>]*)\s+th:text="\$\{deactivated\} \? '([^']*)' : '([^']*)'"([^>]*)>[^<]*</` + tag + `>`)
	replacement := "<" + tag + "$1$4>{{if .Deactivated}}$2{{else}}$3{{end}}</" + tag + ">"
	return pattern.ReplaceAllString(source, replacement)
}

func titleCaseField(name string) string {
	switch name {
	case "userName":
		return "UserName"
	case "transactionTitle":
		return "TransactionTitle"
	case "supportEmail":
		return "SupportEmail"
	default:
		return strings.ToUpper(name[:1]) + name[1:]
	}
}
