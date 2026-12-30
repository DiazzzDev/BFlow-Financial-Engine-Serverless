package authn

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

// Claims contains the validated claims from a Cognito JWT.
type Claims map[string]any
type keySet struct {
	Keys []struct {
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		Use string `json:"use"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

// Verifier validates Cognito JWTs against the pool's signing keys and audiences.
type Verifier struct {
	issuer    string
	audiences map[string]bool
	clientIDs map[string]bool
	http      *http.Client
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	loaded    time.Time
}

// NewVerifier creates a verifier for one Cognito pool and its allowed clients.
func NewVerifier(region, poolID string, audiences []string) *Verifier {
	return NewVerifierWithIssuer("https://cognito-idp."+region+".amazonaws.com/"+poolID, audiences)
}

// NewVerifierWithIssuer builds a JWT verifier with an explicit issuer and audience allowlist.
func NewVerifierWithIssuer(issuer string, audiences []string) *Verifier {
	allowed := make(map[string]bool, len(audiences))
	for _, value := range audiences {
		if value != "" {
			allowed[value] = true
		}
	}
	return &Verifier{issuer: strings.TrimRight(issuer, "/"), audiences: allowed, clientIDs: allowed, http: &http.Client{Timeout: 5 * time.Second}, keys: map[string]*rsa.PublicKey{}}
}

// Verify validates a signed token and checks its use, audience, and expiry.
func (v *Verifier) Verify(ctx context.Context, raw, tokenUse string) (Claims, error) {
	parts, err := splitJWT(raw)
	if err != nil {
		return nil, err
	}
	header, err := decodeHeader(parts[0])
	if err != nil {
		return nil, err
	}
	key, err := v.key(ctx, header.Kid)
	if err != nil {
		return nil, err
	}
	if err := verifyJWTSignature(parts, key); err != nil {
		return nil, err
	}
	claims, err := decodeClaims(parts[1])
	if err != nil {
		return nil, err
	}
	return v.validateClaims(claims, tokenUse)
}

func splitJWT(raw string) ([]string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT")
	}
	return parts, nil
}

func decodeHeader(encoded string) (struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}, error) {
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	headerBytes, err := decodeJWTPart(encoded)
	if err != nil {
		return header, err
	}
	if json.Unmarshal(headerBytes, &header) != nil || header.Alg != "RS256" || header.Kid == "" {
		return header, errors.New("unsupported JWT header")
	}
	return header, nil
}

func verifyJWTSignature(parts []string, key *rsa.PublicKey) error {
	sig, err := decodeJWTPart(parts[2])
	if err != nil {
		return err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return errors.New("invalid JWT signature")
	}
	return nil
}

func decodeClaims(encoded string) (Claims, error) {
	payload, err := decodeJWTPart(encoded)
	if err != nil {
		return nil, err
	}
	claims := Claims{}
	if json.Unmarshal(payload, &claims) != nil {
		return nil, errors.New("invalid JWT claims")
	}
	return claims, nil
}

func (v *Verifier) validateClaims(claims Claims, tokenUse string) (Claims, error) {
	now := time.Now().Unix()
	if claims["iss"] != v.issuer || claims["token_use"] != tokenUse {
		return nil, errors.New("JWT issuer or token use is invalid")
	}
	exp, ok := number(claims["exp"])
	if !ok || exp <= now {
		return nil, errors.New("JWT is expired")
	}
	if nbf, ok := number(claims["nbf"]); ok && nbf > now+30 {
		return nil, errors.New("JWT is not active")
	}
	if tokenUse == "access" {
		id, _ := claims["client_id"].(string)
		if !v.clientIDs[id] {
			return nil, errors.New("JWT client is not allowed")
		}
	} else {
		aud, _ := claims["aud"].(string)
		if aud == "" {
			aud, _ = claims["client_id"].(string)
		}
		if !v.audiences[aud] {
			return nil, errors.New("JWT audience is not allowed")
		}
	}
	if _, ok := claims["sub"].(string); !ok {
		return nil, errors.New("JWT subject is missing")
	}
	return claims, nil
}

func decodeJWTPart(encoded string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(encoded)
}

//nolint:gocyclo // Key refresh and validation preserve the JWKS cache and signature contract.
func (v *Verifier) key(ctx context.Context, kid string) (publicKey *rsa.PublicKey, returnErr error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if key := v.keys[kid]; key != nil && time.Since(v.loaded) < time.Hour {
		return key, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, v.issuer+"/.well-known/jwks.json", nil)
	response, err := v.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("load Cognito JWKS: %w", err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			publicKey = nil
			returnErr = errors.Join(returnErr, fmt.Errorf("close Cognito JWKS response body: %w", closeErr))
		}
	}()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("load Cognito JWKS: status %d", response.StatusCode)
	}
	var set keySet
	if err := json.NewDecoder(response.Body).Decode(&set); err != nil {
		return nil, err
	}
	keys := map[string]*rsa.PublicKey{}
	for _, item := range set.Keys {
		if item.Kty != "RSA" || item.Alg != "RS256" || item.Use != "sig" {
			continue
		}
		n, e := decodeInt(item.N), decodeInt(item.E)
		if n == nil || e == nil {
			continue
		}
		keys[item.Kid] = &rsa.PublicKey{N: n, E: int(e.Int64())}
	}
	v.keys, v.loaded = keys, time.Now()
	if key := keys[kid]; key != nil {
		return key, nil
	}
	return nil, errors.New("cognito signing key not found")
}
func decodeInt(value string) *big.Int {
	b, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil
	}
	return new(big.Int).SetBytes(b)
}
func number(value any) (int64, bool) {
	switch n := value.(type) {
	case float64:
		return int64(n), true
	case json.Number:
		i, e := n.Int64()
		return i, e == nil
	}
	return 0, false
}
