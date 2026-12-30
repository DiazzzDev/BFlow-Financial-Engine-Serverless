package users

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/diazzzdev/bflow-serverless/internal/authn"
)

var (
	// ErrEmailRequired identifies an error condition reported by this package.
	ErrEmailRequired = errors.New("cognito email claim is required")
	// ErrEmailInvalid indicates that the identity provider supplied an invalid email.
	ErrEmailInvalid = errors.New("cognito email claim is invalid")
	// ErrProfileNameTooLong indicates that a profile name exceeds its limit.
	ErrProfileNameTooLong = errors.New("name must be at most 120 characters")
	// ErrProfileEmailInvalid indicates that the submitted profile email is invalid.
	ErrProfileEmailInvalid = errors.New("email is invalid")
	// ErrProfileLanguageInvalid indicates that the submitted language is unsupported.
	ErrProfileLanguageInvalid = errors.New("language must be EN or ES")
	// ErrTokenSubjectMismatch indicates that the token subject does not match the user.
	ErrTokenSubjectMismatch = errors.New("cognito token subject mismatch")
	// ErrIDTokenInvalid indicates that the Cognito ID token is invalid.
	ErrIDTokenInvalid = errors.New("cognito id token is invalid")
	// ErrUserNotFound indicates that the requested user does not exist.
	ErrUserNotFound = errors.New("user not found")
	// ErrAccountNotActive indicates that the account is not active.
	ErrAccountNotActive = errors.New("user account is not active")
	// ErrEmailTaken indicates that another account already uses the email.
	ErrEmailTaken = errors.New("email already exists")
	// ErrPictureNotFound indicates that the profile picture does not exist.
	ErrPictureNotFound = errors.New("profile picture not found")
	// ErrDeletionNotPending indicates that no account deletion is pending.
	ErrDeletionNotPending = errors.New("account deletion is not pending")
	// ErrAvatarInvalid indicates that the uploaded profile picture is unsupported.
	ErrAvatarInvalid = errors.New("profile picture is invalid")
	// ErrAvatarTooLarge indicates that the uploaded profile picture exceeds its limit.
	ErrAvatarTooLarge = errors.New("profile picture exceeds the maximum size")
	// ErrAccountServicesMissing indicates that lifecycle dependencies are unavailable.
	ErrAccountServicesMissing = errors.New("account lifecycle services are not configured")
)

// Service is the public type used by this package.
type Service struct {
	repository Repository
	verifier   *authn.Verifier
	accounts   AccountRepository
	deps       Dependencies
}

// NewService wires user persistence, token verification, and optional account adapters.
func NewService(repository Repository, verifier *authn.Verifier, dependencies ...Dependencies) *Service {
	service := &Service{repository: repository, verifier: verifier}
	if accountRepository, ok := repository.(AccountRepository); ok {
		service.accounts = accountRepository
	}
	if len(dependencies) > 0 {
		service.deps = dependencies[0]
	}
	if service.deps.AvatarMaxBytes <= 0 {
		service.deps.AvatarMaxBytes = 2 * 1024 * 1024
	}
	return service
}

// Sync performs the corresponding operation for this package.
func (service *Service) Sync(ctx context.Context, identity Identity, idToken string) (any, error) {
	if idToken != "" {
		if service.verifier == nil {
			return nil, errors.New("cognito token verifier is not configured")
		}
		claims, err := service.verifier.Verify(ctx, idToken, "id")
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrIDTokenInvalid, err)
		}
		if claims["sub"] != identity.Subject {
			return nil, ErrTokenSubjectMismatch
		}
		identity.Email, _ = claims["email"].(string)
		identity.EmailVerified, _ = claims["email_verified"].(bool)
		identity.Name, _ = claims["name"].(string)
		identity.Picture, _ = claims["picture"].(string)
	}
	if strings.TrimSpace(identity.Email) == "" {
		return nil, ErrEmailRequired
	}
	if len(identity.Email) > 255 {
		return nil, ErrEmailInvalid
	}
	userID, isNew, err := service.repository.Sync(ctx, identity)
	if err != nil {
		return nil, fmt.Errorf("synchronize Cognito user: %w", err)
	}
	result, err := service.repository.SyncResponse(ctx, userID, isNew)
	if err != nil {
		return nil, fmt.Errorf("load user bootstrap response: %w", err)
	}
	return result, nil
}

// Profile performs the corresponding operation for this package.
func (service *Service) Profile(ctx context.Context, subject string) (Profile, error) {
	return service.repository.Profile(ctx, subject, true)
}

// UpdateProfile performs the corresponding operation for this package.
func (service *Service) UpdateProfile(ctx context.Context, subject string, patch ProfilePatch) (Profile, error) {
	if patch.Name != nil && utf8.RuneCountInString(*patch.Name) > 120 {
		return Profile{}, ErrProfileNameTooLong
	}
	if patch.Email != nil {
		email := strings.TrimSpace(*patch.Email)
		parsed, err := mail.ParseAddress(email)
		if len(email) > 255 || err != nil || parsed.Address != email {
			return Profile{}, ErrProfileEmailInvalid
		}
		patch.Email = &email
	}
	if patch.Language != nil {
		language := strings.ToUpper(strings.TrimSpace(*patch.Language))
		if language != "EN" && language != "ES" {
			return Profile{}, ErrProfileLanguageInvalid
		}
		patch.Language = &language
	}
	return service.repository.UpdateProfile(ctx, subject, patch)
}
