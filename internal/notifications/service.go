package notifications

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

type Repository interface {
	ListNotifications(context.Context, string) ([]Notification, error)
	UnreadCount(context.Context, string) (int64, error)
}

type UserResolver func(context.Context, string, authz.ReadOperation) (string, error)

type Service interface {
	List(context.Context, string) ([]Notification, error)
	UnreadCount(context.Context, string) (int64, error)
}

type service struct {
	repository  Repository
	resolveUser UserResolver
}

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

func (service *service) resolve(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
	userID, err := service.resolveUser(ctx, subject, operation)
	if err != nil {
		return "", fmt.Errorf("resolve notification user: %w", err)
	}
	return userID, nil
}
