package polar

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"
	"time"
)

func TestVerifySignatureAcceptsRawAndEncodedWebhookSecrets(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	rawSecret := "polar-webhook-secret"
	eventID := "evt_123"
	timestamp := fmt.Sprint(now.Unix())
	body := `{"type":"subscription.active"}`

	for _, secret := range []string{
		rawSecret,
		"whsec_" + base64.StdEncoding.EncodeToString([]byte(rawSecret)),
	} {
		t.Run(secret[:5], func(t *testing.T) {
			signature := sign(body, eventID, timestamp, rawSecret)
			if err := VerifySignature(secret, body, eventID, timestamp, signature, now); err != nil {
				t.Fatalf("VerifySignature() error = %v", err)
			}
		})
	}
}

func TestVerifySignatureRejectsExpiredAndModifiedRequests(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	timestamp := fmt.Sprint(now.Unix())
	body := `{"type":"subscription.active"}`
	signature := sign(body, "evt_123", timestamp, "secret")

	if err := VerifySignature("secret", body, "evt_123", timestamp, signature, now.Add(6*time.Minute)); err == nil {
		t.Fatal("expected expired timestamp to be rejected")
	}
	if err := VerifySignature("secret", body+" ", "evt_123", timestamp, signature, now); err == nil {
		t.Fatal("expected modified body to be rejected")
	}
}

func sign(body, eventID, timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(eventID + "." + timestamp + "." + body))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
