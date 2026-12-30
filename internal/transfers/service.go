package transfers

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

// Repository is the public type used by this package.
type Repository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	Create(context.Context, string, TransferInput) (TransferResponse, error)
	CreateInTransaction(context.Context, idempotency.Transaction, string, TransferInput) (TransferResponse, error)
}

// Service is the public type used by this package.
type Service interface {
	ResolveUser(context.Context, string) (string, error)
	Create(context.Context, string, TransferInput) (TransferResponse, error)
	CreateInTransaction(context.Context, idempotency.Transaction, string, TransferInput) (TransferResponse, error)
}

type service struct{ repository Repository }

// NewService constructs a new Service.
func NewService(repository Repository) Service { return &service{repository: repository} }

func (service *service) ResolveUser(ctx context.Context, subject string) (string, error) {
	userID, err := service.repository.ResolveActiveUser(ctx, subject)
	if errors.Is(err, authz.ErrUserNotFound) || errors.Is(err, authz.ErrAccountNotActive) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("resolve transfer user: %w", err)
	}
	return userID, nil
}

func (service *service) Create(ctx context.Context, userID string, input TransferInput) (TransferResponse, error) {
	if err := validate(input); err != nil {
		return TransferResponse{}, err
	}
	response, err := service.repository.Create(ctx, userID, input)
	if err != nil {
		return TransferResponse{}, mapError(err, input.Language)
	}
	return response, nil
}

func (service *service) CreateInTransaction(ctx context.Context, tx idempotency.Transaction, userID string, input TransferInput) (TransferResponse, error) {
	if err := validate(input); err != nil {
		return TransferResponse{}, err
	}
	response, err := service.repository.CreateInTransaction(ctx, tx, userID, input)
	if err != nil {
		return TransferResponse{}, mapError(err, input.Language)
	}
	return response, nil
}
