package polar

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

const signatureMaxAge = 5 * time.Minute

var ErrInvalidSignature = errors.New("Invalid Polar webhook signature")

func VerifySignature(secret, body, eventID, timestamp, signature string, now time.Time) error {
	if secret == "" || eventID == "" || timestamp == "" || signature == "" {
		return ErrInvalidSignature
	}
	sentAt, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("Invalid Polar webhook timestamp")
	}
	nowSeconds := now.Unix()
	if sentAt < nowSeconds-int64(signatureMaxAge.Seconds()) ||
		sentAt > nowSeconds+int64(signatureMaxAge.Seconds()) {
		return errors.New("Expired Polar webhook signature")
	}

	message := []byte(eventID + "." + timestamp + "." + body)
	for _, key := range secretKeys(secret) {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write(message)
		expected := mac.Sum(nil)
		for _, candidate := range strings.Split(signature, " ") {
			if !strings.HasPrefix(candidate, "v1,") {
				continue
			}
			decoded, decodeErr := base64.StdEncoding.DecodeString(strings.TrimPrefix(candidate, "v1,"))
			if decodeErr == nil && hmac.Equal(expected, decoded) {
				return nil
			}
		}
	}
	return ErrInvalidSignature
}

func secretKeys(secret string) [][]byte {
	keys := [][]byte{[]byte(secret)}
	value := strings.TrimPrefix(strings.TrimPrefix(secret, "whsec_"), "polar_whs_")
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err == nil && !hmac.Equal(decoded, keys[0]) {
		keys = append(keys, decoded)
	}
	return keys
}
