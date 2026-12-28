package effects

import (
	"context"
	"strings"
	"testing"
)

type invitationEmailCapture struct {
	email Email
}

func (capture *invitationEmailCapture) Send(_ context.Context, email Email) error {
	capture.email = email
	return nil
}

func TestWalletInvitationMailerEscapesNames(t *testing.T) {
	capture := &invitationEmailCapture{}
	mailer := NewWalletInvitationMailer(capture, "https://example.test/logo.png", "support@example.test", "https://example.test")
	walletName := `<script>alert(1)</script> <a href="javascript:alert(1)">wallet</a>`
	inviterName := `<script>alert(2)</script> <a href="javascript:alert(2)">inviter</a>`

	if err := mailer.Send(context.Background(), "guest@example.test", inviterName, walletName, "token", "tomorrow", "en"); err != nil {
		t.Fatal(err)
	}

	for _, input := range []string{walletName, inviterName} {
		if strings.Contains(capture.email.HTML, input) {
			t.Fatalf("unescaped name found in HTML: %q", input)
		}
	}
	for _, escaped := range []string{
		`&lt;script&gt;alert(1)&lt;/script&gt;`,
		`&lt;a href=&#34;javascript:alert(1)&#34;&gt;wallet&lt;/a&gt;`,
		`&lt;script&gt;alert(2)&lt;/script&gt;`,
		`&lt;a href=&#34;javascript:alert(2)&#34;&gt;inviter&lt;/a&gt;`,
	} {
		if !strings.Contains(capture.email.HTML, escaped) {
			t.Errorf("escaped value %q missing from email HTML", escaped)
		}
	}
}
