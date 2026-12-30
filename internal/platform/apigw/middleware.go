package apigw

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/diazzzdev/bflow-serverless/internal/platform/claims"
)

// ErrMethodNotAllowed indicates that no route accepts the request method.
var ErrMethodNotAllowed = errors.New("HTTP method is not allowed")

// Identity contains the authenticated identity and resolved resource IDs.
type Identity struct {
	Cognito  claims.Cognito
	UserID   string
	PathID   string
	WalletID string
}

// Middleware validates or enriches an API request identity.
type Middleware func(context.Context, Request, Identity) (Identity, error)

// UserResolver maps a Cognito subject and operation to a local user ID.
type UserResolver func(context.Context, string, string) (string, error)

// WalletMembershipChecker verifies membership in a wallet.
type WalletMembershipChecker func(context.Context, string, string) error

// ValidationError carries a client-safe request validation message.
type ValidationError struct {
	Message string
}

func (err *ValidationError) Error() string {
	return err.Message
}

// Chain applies middleware in the order supplied.
func Chain(middleware ...Middleware) Middleware {
	return func(ctx context.Context, request Request, identity Identity) (Identity, error) {
		for _, apply := range middleware {
			next, err := apply(ctx, request, identity)
			if err != nil {
				return identity, err
			}
			identity = next
		}
		return identity, nil
	}
}

// RequireMethod rejects requests whose method does not match.
func RequireMethod(method string) Middleware {
	return func(_ context.Context, request Request, identity Identity) (Identity, error) {
		if request.Method != method {
			return Identity{}, ErrMethodNotAllowed
		}
		return identity, nil
	}
}

// RequireClaims loads and validates Cognito claims from the request.
func RequireClaims() Middleware {
	return func(_ context.Context, request Request, identity Identity) (Identity, error) {
		claims, err := request.CognitoClaims()
		if err != nil {
			return Identity{}, fmt.Errorf("read Cognito claims: %w", err)
		}
		identity.Cognito = claims
		return identity, nil
	}
}

// ResolveUser resolves a local user ID for the request operation.
func ResolveUser(operation string, resolve UserResolver) Middleware {
	return func(ctx context.Context, _ Request, identity Identity) (Identity, error) {
		userID, err := resolve(ctx, identity.Cognito.Subject, operation)
		if err != nil {
			return Identity{}, fmt.Errorf("resolve authorized user: %w", err)
		}
		identity.UserID = userID
		return identity, nil
	}
}

// ValidatePathUUID validates a UUID path parameter and stores it in identity.
func ValidatePathUUID(parameter, message string) Middleware {
	return func(_ context.Context, request Request, identity Identity) (Identity, error) {
		value := request.PathParameters[parameter]
		if !ValidUUID(value) {
			return Identity{}, &ValidationError{Message: message}
		}
		identity.PathID = value
		return identity, nil
	}
}

// ValidateWalletUUID validates and stores the wallet path parameter.
func ValidateWalletUUID(parameter, message string) Middleware {
	return func(_ context.Context, request Request, identity Identity) (Identity, error) {
		value := request.PathParameters[parameter]
		if !ValidUUID(value) {
			return Identity{}, &ValidationError{Message: message}
		}
		identity.WalletID = value
		return identity, nil
	}
}

// ValidateQueryUUID validates an optional UUID query parameter.
func ValidateQueryUUID(parameter, message string) Middleware {
	return func(_ context.Context, request Request, identity Identity) (Identity, error) {
		values, err := request.QueryValues()
		if err != nil {
			return Identity{}, err
		}
		value := values.Get(parameter)
		if value == "" {
			return identity, nil
		}
		if !ValidUUID(value) {
			return Identity{}, &ValidationError{Message: message}
		}
		identity.WalletID = value
		return identity, nil
	}
}

// RequireWalletMember rejects requests without wallet membership.
func RequireWalletMember(check WalletMembershipChecker) Middleware {
	return func(ctx context.Context, _ Request, identity Identity) (Identity, error) {
		if err := check(ctx, identity.UserID, identity.WalletID); err != nil {
			return Identity{}, fmt.Errorf("require wallet membership: %w", err)
		}
		return identity, nil
	}
}

// ValidUUID reports whether value uses the accepted hyphenated UUID form.
func ValidUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	parsed, err := uuid.Parse(value)
	return err == nil && parsed.String() == strings.ToLower(value)
}
