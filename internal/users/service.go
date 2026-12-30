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
	ErrEmailRequired          = errors.New("Cognito email claim is required")
	ErrEmailInvalid           = errors.New("Cognito email claim is invalid")
	ErrProfileNameTooLong     = errors.New("name must be at most 120 characters")
	ErrProfileEmailInvalid    = errors.New("email is invalid")
	ErrProfileLanguageInvalid = errors.New("language must be EN or ES")
	ErrTokenSubjectMismatch   = errors.New("Cognito token subject mismatch")
	ErrIDTokenInvalid         = errors.New("Cognito ID token is invalid")
	ErrUserNotFound           = errors.New("user not found")
	ErrAccountNotActive       = errors.New("user account is not active")
	ErrEmailTaken             = errors.New("email already exists")
	ErrPictureNotFound        = errors.New("profile picture not found")
	ErrDeletionNotPending     = errors.New("account deletion is not pending")
	ErrAvatarInvalid          = errors.New("profile picture is invalid")
	ErrAvatarTooLarge         = errors.New("profile picture exceeds the maximum size")
	ErrAccountServicesMissing = errors.New("account lifecycle services are not configured")
)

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

func (service *Service) Sync(ctx context.Context, identity Identity, idToken string) (any, error) {
	if idToken != "" {
		if service.verifier == nil {
			return nil, errors.New("Cognito token verifier is not configured")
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

func (service *Service) Profile(ctx context.Context, subject string) (Profile, error) {
	return service.repository.Profile(ctx, subject, true)
}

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
