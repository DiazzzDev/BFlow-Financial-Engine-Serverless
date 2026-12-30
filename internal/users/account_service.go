package users

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const accountDeletionGracePeriod = 30 * 24 * time.Hour

// GetPicture downloads the stored profile picture for the requested account.
func (service *Service) GetPicture(ctx context.Context, userID string) (PictureContent, error) {
	if err := service.requireAccountServices(); err != nil {
		return PictureContent{}, err
	}
	if _, err := service.accounts.PictureMetadata(ctx, userID); err != nil {
		return PictureContent{}, err
	}
	content, contentType, _, exists, err := service.deps.Pictures.Download(ctx, "users/"+userID+"/avatar")
	if err != nil {
		return PictureContent{}, fmt.Errorf("download profile picture: %w", err)
	}
	if !exists {
		return PictureContent{}, ErrPictureNotFound
	}
	return PictureContent{Bytes: content, ContentType: contentType}, nil
}

// UpdatePicture validates, moderates, and stores a profile picture.
func (service *Service) UpdatePicture(ctx context.Context, subject, filename, contentType string, content []byte) (string, error) {
	if err := service.requireAccountServices(); err != nil {
		return "", err
	}
	profile, err := service.repository.Profile(ctx, subject, true)
	if err != nil {
		return "", err
	}
	if len(content) == 0 || int64(len(content)) > service.deps.AvatarMaxBytes {
		return "", ErrAvatarTooLarge
	}
	if !allowedPictureType(contentType) {
		return "", ErrAvatarInvalid
	}
	if err := service.deps.Moderator.ValidateFilename(filename, contentType); err != nil {
		return "", fmt.Errorf("validate profile picture filename: %w", ErrAvatarInvalid)
	}
	if !validPictureSignature(content, contentType) {
		return "", ErrAvatarInvalid
	}
	if err := service.deps.Moderator.ModerateBytes(ctx, content, contentType); err != nil {
		return "", fmt.Errorf("moderate profile picture: %w", ErrAvatarInvalid)
	}
	return service.storePicture(ctx, subject, profile.ID, contentType, content)
}

func (service *Service) storePicture(ctx context.Context, subject, userID, contentType string, content []byte) (string, error) {
	key := "users/" + userID + "/avatar"
	if err := service.deps.Pictures.Put(ctx, key, content, contentType); err != nil {
		return "", fmt.Errorf("store profile picture: %w", err)
	}
	baseURL := strings.TrimRight(service.deps.BaseURL, "/")
	if baseURL == "" {
		return "", ErrAccountServicesMissing
	}
	pictureURL := fmt.Sprintf("%s/api/v1/users/%s/picture?v=%d", baseURL, userID, time.Now().UTC().UnixMilli())
	if err := service.accounts.UpdatePicture(ctx, subject, pictureURL); err != nil {
		return "", fmt.Errorf("update profile picture reference: %w", err)
	}
	return pictureURL, nil
}

// RequestDeletion starts the 30-day account deletion period and sends its notice.
func (service *Service) RequestDeletion(ctx context.Context, subject string, now time.Time) error {
	if service.accounts == nil {
		return ErrAccountServicesMissing
	}
	user, err := service.accounts.RequestDeletion(ctx, subject, now.UTC())
	if err != nil {
		return err
	}
	if mailer := service.deps.DeletionMailer; mailer != nil {
		if mailErr := mailer.SendRequested(ctx, user.Email, user.Name, user.Language, now.UTC().Add(accountDeletionGracePeriod)); mailErr != nil {
			slog.ErrorContext(ctx, "account deletion email delivery failed", "user_id", user.ID, "error", mailErr)
		}
	}
	return nil
}

// CancelDeletion restores a pending account and sends its cancellation notice.
func (service *Service) CancelDeletion(ctx context.Context, subject string) error {
	if service.accounts == nil {
		return ErrAccountServicesMissing
	}
	user, err := service.accounts.CancelDeletion(ctx, subject)
	if err != nil {
		return err
	}
	if mailer := service.deps.DeletionMailer; mailer != nil {
		if mailErr := mailer.SendCancelled(ctx, user.Email, user.Name, user.Language); mailErr != nil {
			slog.ErrorContext(ctx, "account deletion cancellation email delivery failed", "user_id", user.ID, "error", mailErr)
		}
	}
	return nil
}

// Export returns the account's versioned personal-data export.
func (service *Service) Export(ctx context.Context, subject string, now time.Time) (UserDataExport, error) {
	if service.accounts == nil {
		return UserDataExport{}, ErrAccountServicesMissing
	}
	result, err := service.accounts.ExportUserData(ctx, subject)
	if err != nil {
		return UserDataExport{}, err
	}
	result.ExportedAt = now.UTC()
	return result, nil
}

func (service *Service) requireAccountServices() error {
	if service.accounts == nil || service.deps.Pictures == nil || service.deps.Moderator == nil {
		return ErrAccountServicesMissing
	}
	return nil
}

func allowedPictureType(contentType string) bool {
	return contentType == "image/jpeg" || contentType == "image/png"
}

func validPictureSignature(content []byte, contentType string) bool {
	if contentType == "image/png" {
		return len(content) >= 8 && string(content[:8]) == "\x89PNG\r\n\x1a\n"
	}
	return contentType == "image/jpeg" && len(content) >= 3 && content[0] == 0xff && content[1] == 0xd8 && content[2] == 0xff
}
