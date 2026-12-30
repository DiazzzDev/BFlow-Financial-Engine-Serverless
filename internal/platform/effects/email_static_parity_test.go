package effects

import (
	"strings"
	"testing"
)

func TestEmailTemplatesRetainMonolithStaticCopy(t *testing.T) {
	// Anchors were checked against the matching Thymeleaf templates named by
	// EmailTemplateService.java. Dynamic values are covered by mailer tests.
	cases := []struct {
		file    string
		phrases []string
	}{
		{"templates/email/en/wallet-invitation.html", []string{"You've been invited to collaborate on a shared wallet in BFlow.", "Invitation details", "Accept invitation"}},
		{"templates/email/es/wallet-invitation.html", []string{"te ha invitado a colaborar en una billetera compartida en BFlow.", "Detalles de la invitación", "Aceptar invitación"}},
		{"templates/email/en/renewal-reminder.html", []string{"Your plan renews soon", "Plan summary", "Renew now"}},
		{"templates/email/es/renewal-reminder.html", []string{"Tu plan se renueva pronto", "Resumen del plan", "Renovar ahora"}},
		{"templates/email/en/recurring-transaction-failed.html", []string{"We'll automatically try again on the next scheduled date.", "This recurring transaction is now paused"}},
		{"templates/email/es/recurring-transaction-failed.html", []string{"Lo intentaremos de nuevo automáticamente en la próxima fecha programada.", "Esta transacción recurrente ahora está pausada"}},
		{"templates/email/en/budget-group-success.html", []string{"Your team stayed within budget", "Budget goal, completed", "View wallet budgets"}},
		{"templates/email/es/budget-group-success.html", []string{"Tu equipo se mantuvo dentro del presupuesto", "Meta de presupuesto cumplida", "Ver presupuestos de la billetera"}},
		{"templates/email/en/contact-message.html", []string{"New contact message", "A new message was submitted through the BFlow contact form.", "Message"}},
	}
	for _, test := range cases {
		t.Run(test.file, func(t *testing.T) {
			source, err := emailTemplates.ReadFile(test.file)
			if err != nil {
				t.Fatal(err)
			}
			for _, phrase := range test.phrases {
				if !strings.Contains(string(source), phrase) {
					t.Errorf("template lost monolith static copy %q", phrase)
				}
			}
		})
	}
}
