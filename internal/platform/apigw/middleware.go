package apigw

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/claims"
)

var ErrMethodNotAllowed = errors.New("HTTP method is not allowed")

type Identity struct {
	Cognito  claims.Cognito
	UserID   string
	PathID   string
	WalletID string
}

type Middleware func(context.Context, Request, Identity) (Identity, error)
type UserResolver func(context.Context, string, string) (string, error)
type WalletMembershipChecker func(context.Context, string, string) error

type ValidationError struct {
	Message string
}

func (err *ValidationError) Error() string {
	return err.Message
}

func Chain(middleware ...Middleware) Middleware {
	return func(ctx context.Context, request Request, identity Identity) (Identity, error) {
		for _, apply := range middleware {
			next, err := apply(ctx, request, identity)
			if err != nil {
				return Identity{}, err
			}
			identity = next
		}
		return identity, nil
	}
}

func RequireMethod(method string) Middleware {
	return func(_ context.Context, request Request, identity Identity) (Identity, error) {
		if request.Method != method {
			return Identity{}, ErrMethodNotAllowed
		}
		return identity, nil
	}
}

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

func RequireWalletMember(check WalletMembershipChecker) Middleware {
	return func(ctx context.Context, _ Request, identity Identity) (Identity, error) {
		if err := check(ctx, identity.UserID, identity.WalletID); err != nil {
			return Identity{}, fmt.Errorf("require wallet membership: %w", err)
		}
		return identity, nil
	}
}

func ValidUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	for index, char := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			continue
		}
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}
