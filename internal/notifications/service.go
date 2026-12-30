package notifications

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

// Repository persists notification records and device registrations.
type Repository interface {
	ListNotifications(context.Context, string) ([]Notification, error)
	UnreadCount(context.Context, string) (int64, error)
	MarkRead(context.Context, string, string) error
	RegisterDevice(context.Context, string, string, string) error
	UnregisterDevice(context.Context, string, string) error
}

// UserResolver is the public type used by this package.
type UserResolver func(context.Context, string, authz.ReadOperation) (string, error)

// Service is the public type used by this package.
type Service interface {
	List(context.Context, string) ([]Notification, error)
	UnreadCount(context.Context, string) (int64, error)
	MarkRead(context.Context, string, string) error
	RegisterDevice(context.Context, string, string, string) error
	UnregisterDevice(context.Context, string, string) error
}

type service struct {
	repository  Repository
	resolveUser UserResolver
}

// NewService constructs a new Service.
func NewService(repository Repository, resolveUser UserResolver) Service {
	return &service{repository: repository, resolveUser: resolveUser}
}

func (service *service) List(ctx context.Context, subject string) ([]Notification, error) {
	userID, err := service.resolve(ctx, subject, authz.NotificationsList)
	if err != nil {
		return nil, err
	}
	return service.repository.ListNotifications(ctx, userID)
}

func (service *service) UnreadCount(ctx context.Context, subject string) (int64, error) {
	userID, err := service.resolve(ctx, subject, authz.NotificationsUnread)
	if err != nil {
		return 0, err
	}
	return service.repository.UnreadCount(ctx, userID)
}

func (service *service) MarkRead(ctx context.Context, subject, notificationID string) error {
	userID, err := service.resolve(ctx, subject, authz.NotificationsList)
	if err != nil {
		return err
	}
	return service.repository.MarkRead(ctx, userID, notificationID)
}

func (service *service) RegisterDevice(ctx context.Context, subject, token, platform string) error {
	userID, err := service.resolve(ctx, subject, authz.NotificationsList)
	if err != nil {
		return err
	}
	return service.repository.RegisterDevice(ctx, userID, token, platform)
}

func (service *service) UnregisterDevice(ctx context.Context, subject, token string) error {
	userID, err := service.resolve(ctx, subject, authz.NotificationsList)
	if err != nil {
		return err
	}
	return service.repository.UnregisterDevice(ctx, userID, token)
}

func (service *service) resolve(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
	userID, err := service.resolveUser(ctx, subject, operation)
	if err != nil {
		return "", fmt.Errorf("resolve notification user: %w", err)
	}
	return userID, nil
}
