package parity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"time"
)

const parityKeyID = "bflow-parity-test"

func SignAccessToken(privatePEM []byte, issuer, subject, clientID string, now time.Time) (string, error) {
	if issuer == "" || subject == "" || clientID == "" {
		return "", fmt.Errorf("issuer, subject, and client id are required")
	}
	block, _ := pem.Decode(privatePEM)
	if block == nil {
		return "", fmt.Errorf("decode parity private key PEM")
	}
	privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("parse parity private key: %w", err)
	}

	header, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"kid": parityKeyID,
		"typ": "JWT",
	})
	if err != nil {
		return "", fmt.Errorf("marshal parity JWT header: %w", err)
	}
	claims, err := json.Marshal(map[string]any{
		"iss":       issuer,
		"sub":       subject,
		"token_use": "access",
		"client_id": clientID,
		"iat":       now.Unix(),
		"exp":       now.Add(5 * time.Minute).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("marshal parity JWT claims: %w", err)
	}

	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign parity JWT: %w", err)
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
