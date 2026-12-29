package session

import (
	"context"
	"errors"
	"time"

	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"

	"github.com/diazzzdev/bflow-serverless/internal/authn"
)

var errInvalidTokenPair = errors.New("cognito returned invalid or mismatched session tokens")

type verifiedPair struct {
	accessSubject string
	accessExpiry  time.Time
}

func (handler *Handler) verifyPair(ctx context.Context, accessToken, idToken, expectedSubject string) (verifiedPair, error) {
	if handler.verifier == nil {
		return verifiedPair{}, errInvalidTokenPair
	}
	access, err := handler.verifier.Verify(ctx, accessToken, "access")
	if err != nil {
		return verifiedPair{}, errInvalidTokenPair
	}
	id, err := handler.verifier.Verify(ctx, idToken, "id")
	if err != nil {
		return verifiedPair{}, errInvalidTokenPair
	}
	accessSubject, accessOK := access["sub"].(string)
	idSubject, idOK := id["sub"].(string)
	expiry, expiryOK := tokenExpiry(access)
	if !accessOK || !idOK || accessSubject == "" || accessSubject != idSubject || !expiryOK {
		return verifiedPair{}, errInvalidTokenPair
	}
	if expectedSubject != "" && accessSubject != expectedSubject {
		return verifiedPair{}, errInvalidTokenPair
	}
	return verifiedPair{accessSubject: accessSubject, accessExpiry: expiry}, nil
}

func tokenExpiry(claims authn.Claims) (time.Time, bool) {
	switch value := claims["exp"].(type) {
	case float64:
		return time.Unix(int64(value), 0), value > 0
	case int64:
		return time.Unix(value, 0), value > 0
	case json.Number:
		seconds, err := value.Int64()
		return time.Unix(seconds, 0), err == nil && seconds > 0
	default:
		return time.Time{}, false
	}
}

func accessCookieAge(expiry, now time.Time) time.Duration {
	maxAge := expiry.Sub(now) - 5*time.Second
	if maxAge < time.Second {
		return time.Second
	}
	return maxAge
}
