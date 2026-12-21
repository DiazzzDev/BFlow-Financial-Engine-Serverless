package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"

	"crypto/x509"
)

const (
	privatePath = "tools/monolith-isolated/keys/private.pem"
	jwksPath    = "tools/monolith-isolated/jwks/jwks.json"
	keyID       = "bflow-parity-test"
)

type jwks struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	KeyType  string `json:"kty"`
	Use      string `json:"use"`
	KeyID    string `json:"kid"`
	Alg      string `json:"alg"`
	Modulus  string `json:"n"`
	Exponent string `json:"e"`
}

func main() {
	for _, path := range []string{privatePath, jwksPath} {
		if _, err := os.Stat(path); err == nil {
			fmt.Fprintln(os.Stderr, "test key output already exists; refusing to overwrite")
			os.Exit(1)
		} else if !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "check test key output:", err)
			os.Exit(1)
		}
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		fmt.Fprintln(os.Stderr, "generate test RSA key:", err)
		os.Exit(1)
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	publicJWK := jwks{Keys: []jwk{{
		KeyType:  "RSA",
		Use:      "sig",
		KeyID:    keyID,
		Alg:      "RS256",
		Modulus:  base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		Exponent: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}}}
	publicJSON, err := json.MarshalIndent(publicJWK, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode public JWKS:", err)
		os.Exit(1)
	}
	publicJSON = append(publicJSON, '\n')

	if err := os.MkdirAll(filepath.Dir(privatePath), 0700); err != nil {
		fmt.Fprintln(os.Stderr, "create private key directory:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(jwksPath), 0755); err != nil {
		fmt.Fprintln(os.Stderr, "create JWKS directory:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(privatePath, privatePEM, 0600); err != nil {
		fmt.Fprintln(os.Stderr, "write private test key:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(jwksPath, publicJSON, 0644); err != nil {
		_ = os.Remove(privatePath)
		fmt.Fprintln(os.Stderr, "write public JWKS:", err)
		os.Exit(1)
	}
	fmt.Println("Generated test-only RSA key and public JWKS; private material was not printed.")
}
