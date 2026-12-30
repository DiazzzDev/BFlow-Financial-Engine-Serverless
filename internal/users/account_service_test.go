package users

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type accountRepositoryFake struct {
	fakeRepository
	pictureMetadata PictureMetadata
	deletionUser    DeletionUser
	export          UserDataExport
	pictureURL      string
	requestAt       time.Time
	requestErr      error
	cancelErr       error
}

func (*accountRepositoryFake) Profile(context.Context, string, bool) (Profile, error) {
	return Profile{ID: "00000000-0000-4000-8000-000000000101"}, nil
}

func (repository *accountRepositoryFake) PictureMetadata(context.Context, string) (PictureMetadata, error) {
	return repository.pictureMetadata, nil
}

func (repository *accountRepositoryFake) UpdatePicture(_ context.Context, _, url string) error {
	repository.pictureURL = url
	return nil
}

func (repository *accountRepositoryFake) RequestDeletion(_ context.Context, _ string, requestedAt time.Time) (DeletionUser, error) {
	repository.requestAt = requestedAt
	return repository.deletionUser, repository.requestErr
}

func (repository *accountRepositoryFake) CancelDeletion(context.Context, string) (DeletionUser, error) {
	return repository.deletionUser, repository.cancelErr
}

func (repository *accountRepositoryFake) ExportUserData(context.Context, string) (UserDataExport, error) {
	return repository.export, nil
}

type pictureStorageFake struct {
	key, contentType string
	content          []byte
	exists           bool
}

func (storage *pictureStorageFake) Put(_ context.Context, key string, content []byte, contentType string) error {
	storage.key, storage.content, storage.contentType = key, content, contentType
	return nil
}

func (storage *pictureStorageFake) Download(context.Context, string) ([]byte, string, int64, bool, error) {
	return storage.content, storage.contentType, int64(len(storage.content)), storage.exists, nil
}

type pictureModeratorFake struct{ filename, contentType string }

func (moderator *pictureModeratorFake) ValidateFilename(filename, contentType string) error {
	moderator.filename, moderator.contentType = filename, contentType
	return nil
}

func (*pictureModeratorFake) ModerateBytes(context.Context, []byte, string) error { return nil }

type deletionMailerFake struct {
	deadline            time.Time
	requestedTo         string
	cancelledTo         string
	requested, canceled int
	err                 error
}

func (mailer *deletionMailerFake) SendRequested(_ context.Context, to, _, _ string, deadline time.Time) error {
	mailer.requested++
	mailer.deadline = deadline
	mailer.requestedTo = to
	return mailer.err
}

func (mailer *deletionMailerFake) SendCancelled(_ context.Context, to, _, _ string) error {
	mailer.canceled++
	mailer.cancelledTo = to
	return mailer.err
}

func TestUpdatePictureStoresModeratedBytesAtFixedKey(t *testing.T) {
	repository := &accountRepositoryFake{}
	storage := &pictureStorageFake{}
	moderator := &pictureModeratorFake{}
	service := NewService(repository, nil, Dependencies{Pictures: storage, Moderator: moderator, BaseURL: "https://api.example.test/"})
	content := []byte("\x89PNG\r\n\x1a\n")
	url, err := service.UpdatePicture(context.Background(), "subject", "avatar.png", "image/png", content)
	if err != nil {
		t.Fatal(err)
	}
	if storage.key != "users/00000000-0000-4000-8000-000000000101/avatar" || storage.contentType != "image/png" || !reflect.DeepEqual(storage.content, content) {
		t.Fatalf("stored picture = %q %q %x", storage.key, storage.contentType, storage.content)
	}
	if repository.pictureURL != url || !contains(url, "/api/v1/users/00000000-0000-4000-8000-000000000101/picture?v=") {
		t.Fatalf("picture URL was not saved: %q", repository.pictureURL)
	}
	if moderator.filename != "avatar.png" || moderator.contentType != "image/png" {
		t.Fatalf("moderator received filename=%q type=%q", moderator.filename, moderator.contentType)
	}
}

func TestUpdatePictureRejectsSignatureAndOversizeBeforeStorage(t *testing.T) {
	storage := &pictureStorageFake{}
	service := NewService(&accountRepositoryFake{}, nil, Dependencies{Pictures: storage, Moderator: &pictureModeratorFake{}, BaseURL: "https://api.example.test", AvatarMaxBytes: 4})
	if _, err := service.UpdatePicture(context.Background(), "subject", "avatar.png", "image/png", []byte("not png")); !errors.Is(err, ErrAvatarTooLarge) {
		t.Fatalf("oversized picture error = %v", err)
	}
	if storage.key != "" {
		t.Fatalf("storage called for rejected file: %q", storage.key)
	}
}

func TestDeletionRequestsUseThirtyDaysAndEmailFailureIsBestEffort(t *testing.T) {
	requestedAt := time.Date(2026, 12, 29, 10, 0, 0, 0, time.FixedZone("local", -6*60*60))
	user := DeletionUser{ID: "user-1", Email: "person@example.test", Name: "Pat", Language: "EN"}
	repository := &accountRepositoryFake{deletionUser: user}
	mailer := &deletionMailerFake{err: errors.New("SES unavailable")}
	service := NewService(repository, nil, Dependencies{DeletionMailer: mailer})
	if err := service.RequestDeletion(context.Background(), "subject", requestedAt); err != nil {
		t.Fatalf("RequestDeletion() = %v", err)
	}
	wantDeadline := requestedAt.UTC().Add(30 * 24 * time.Hour)
	if !repository.requestAt.Equal(requestedAt.UTC()) || !mailer.deadline.Equal(wantDeadline) || mailer.requested != 1 || mailer.requestedTo != user.Email {
		t.Fatalf("requestAt=%s deadline=%s sends=%d recipient=%q want=%q", repository.requestAt, mailer.deadline, mailer.requested, mailer.requestedTo, user.Email)
	}
}

func TestCancelDeletionAndExport(t *testing.T) {
	user := DeletionUser{ID: "user-1", Email: "unique-account@example.test", Name: "Pat", Language: "ES"}
	repository := &accountRepositoryFake{deletionUser: user, export: UserDataExport{Format: "bflow-user-data-export-v1"}}
	mailer := &deletionMailerFake{}
	service := NewService(repository, nil, Dependencies{DeletionMailer: mailer})
	if err := service.CancelDeletion(context.Background(), "subject"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.FixedZone("local", -6*60*60))
	data, err := service.Export(context.Background(), "subject", now)
	if err != nil || mailer.canceled != 1 || mailer.cancelledTo != user.Email || !data.ExportedAt.Equal(now.UTC()) || data.Format != "bflow-user-data-export-v1" {
		t.Fatalf("export=%+v canceled=%d recipient=%q want=%q err=%v", data, mailer.canceled, mailer.cancelledTo, user.Email, err)
	}
}

func contains(value, fragment string) bool {
	return strings.Contains(value, fragment)
}
