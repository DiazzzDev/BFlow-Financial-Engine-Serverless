package effects

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

const firebaseMessagingScope = "https://www.googleapis.com/auth/firebase.messaging"

type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

type jwtClaims struct {
	Issuer   string `json:"iss"`
	Scope    string `json:"scope"`
	Audience string `json:"aud"`
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

func parseServiceAccount(raw []byte) (serviceAccount, *rsa.PrivateKey, error) {
	var account serviceAccount
	if err := json.Unmarshal(raw, &account); err != nil {
		return account, nil, fmt.Errorf("parse FCM service account: %w", err)
	}
	if account.ProjectID == "" || account.ClientEmail == "" || account.PrivateKey == "" {
		return account, nil, errors.New("FCM service account is missing required fields")
	}
	if account.TokenURI == "" {
		account.TokenURI = "https://oauth2.googleapis.com/token"
	}
	block, _ := pem.Decode([]byte(strings.ReplaceAll(account.PrivateKey, `\n`, "\n")))
	if block == nil {
		return account, nil, errors.New("FCM service account private key is not PEM")
	}
	key, err := parseRSAPrivateKey(block.Bytes)
	if err != nil {
		return account, nil, err
	}
	return account, key, nil
}

func parseRSAPrivateKey(der []byte) (*rsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
		return nil, errors.New("FCM service account key is not RSA")
	}
	key, err := x509.ParsePKCS1PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("parse FCM RSA private key: %w", err)
	}
	return key, nil
}

func signedAssertion(account serviceAccount, key *rsa.PrivateKey, now time.Time) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, err := json.Marshal(jwtClaims{Issuer: account.ClientEmail, Scope: firebaseMessagingScope,
		Audience: account.TokenURI, IssuedAt: now.Unix(), Expires: now.Add(time.Hour).Unix()})
	if err != nil {
		return "", fmt.Errorf("encode FCM token claims: %w", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(claims)
	message := header + "." + payload
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign FCM token assertion: %w", err)
	}
	return message + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
