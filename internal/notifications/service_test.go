package notifications

import (
	"context"
	"errors"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

type fakeRepository struct {
	userID     string
	listCalls  int
	countCalls int
}

func (repository *fakeRepository) ListNotifications(_ context.Context, userID string) ([]Notification, error) {
	repository.listCalls++
	repository.userID = userID
	return []Notification{}, nil
}

func (repository *fakeRepository) UnreadCount(_ context.Context, userID string) (int64, error) {
	repository.countCalls++
	repository.userID = userID
	return 3, nil
}

func (*fakeRepository) MarkRead(context.Context, string, string) error               { return nil }
func (*fakeRepository) RegisterDevice(context.Context, string, string, string) error { return nil }
func (*fakeRepository) UnregisterDevice(context.Context, string, string) error       { return nil }

func TestServiceResolvesUserForEachReadOperation(t *testing.T) {
	repository := &fakeRepository{}
	var operations []authz.ReadOperation
	service := NewService(repository, func(_ context.Context, subject string, operation authz.ReadOperation) (string, error) {
		if subject != "cognito-subject" {
			t.Fatalf("resolved subject = %q", subject)
		}
		operations = append(operations, operation)
		return "user-id", nil
	})

	if _, err := service.List(context.Background(), "cognito-subject"); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	count, err := service.UnreadCount(context.Background(), "cognito-subject")
	if err != nil {
		t.Fatalf("UnreadCount() error = %v", err)
	}
	if count != 3 || repository.userID != "user-id" || repository.listCalls != 1 || repository.countCalls != 1 {
		t.Fatalf("repository state = %#v, count = %d", repository, count)
	}
	if len(operations) != 2 || operations[0] != authz.NotificationsList || operations[1] != authz.NotificationsUnread {
		t.Fatalf("authorization operations = %#v", operations)
	}
}

func TestServicePreservesAuthorizationErrors(t *testing.T) {
	authorizationError := errors.New("authorization failed")
	service := NewService(&fakeRepository{}, func(context.Context, string, authz.ReadOperation) (string, error) {
		return "", authorizationError
	})

	_, err := service.List(context.Background(), "subject")
	if !errors.Is(err, authorizationError) {
		t.Fatalf("List() error = %v, want wrapped authorization error", err)
	}
}
