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
type Verifier struct {
	issuer    string
	audiences map[string]bool
	clientIDs map[string]bool
	http      *http.Client
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	loaded    time.Time
}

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

func (v *Verifier) Verify(ctx context.Context, raw, tokenUse string) (Claims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed JWT")
	}
	decode := func(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
	headerBytes, err := decode(parts[0])
	if err != nil {
		return nil, err
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if json.Unmarshal(headerBytes, &header) != nil || header.Alg != "RS256" || header.Kid == "" {
		return nil, errors.New("unsupported JWT header")
	}
	key, err := v.key(ctx, header.Kid)
	if err != nil {
		return nil, err
	}
	sig, err := decode(parts[2])
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return nil, errors.New("invalid JWT signature")
	}
	payload, err := decode(parts[1])
	if err != nil {
		return nil, err
	}
	claims := Claims{}
	if json.Unmarshal(payload, &claims) != nil {
		return nil, errors.New("invalid JWT claims")
	}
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

func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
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
	defer response.Body.Close()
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
	return nil, errors.New("Cognito signing key not found")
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
