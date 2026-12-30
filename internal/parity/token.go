package parity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

const parityKeyID = "bflow-parity-test"

// SignAccessToken creates a Cognito-shaped access token for isolated parity tests.
func SignAccessToken(privatePEM []byte, issuer, subject, clientID string, now time.Time) (string, error) {
	if issuer == "" || subject == "" || clientID == "" {
		return "", fmt.Errorf("issuer, subject, and client id are required")
	}
	return signToken(privatePEM, map[string]any{
		"iss": issuer, "sub": subject, "token_use": "access", "client_id": clientID,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	})
}

// IDTokenAttributes contains the identity claims used by the isolated Cognito test issuer.
type IDTokenAttributes struct {
	Issuer        string
	Subject       string
	ClientID      string
	Email         string
	Name          string
	EmailVerified bool
}

// SignIDToken creates an in-memory Cognito-shaped ID token for isolated parity tests.
func SignIDToken(privatePEM []byte, attributes IDTokenAttributes, now time.Time) (string, error) {
	if attributes.Issuer == "" || attributes.Subject == "" || attributes.ClientID == "" || attributes.Email == "" {
		return "", fmt.Errorf("issuer, subject, client id, and email are required")
	}
	return signToken(privatePEM, map[string]any{
		"iss": attributes.Issuer, "sub": attributes.Subject, "token_use": "id", "aud": attributes.ClientID,
		"email": attributes.Email, "email_verified": attributes.EmailVerified, "name": attributes.Name,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	})
}

func signToken(privatePEM []byte, claims map[string]any) (string, error) {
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
	claimBytes, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal parity JWT claims: %w", err)
	}

	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(claimBytes)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign parity JWT: %w", err)
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
