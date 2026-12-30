package transfers

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

type readService struct {
	repository ReadRepository
	resolve    UserResolver
}

// NewReadService creates the transfer history service.
func NewReadService(repository ReadRepository, resolve UserResolver) ReadService {
	return &readService{repository: repository, resolve: resolve}
}

func (service *readService) ResolveUser(ctx context.Context, subject string) (string, error) {
	userID, err := service.resolve(ctx, subject)
	if err != nil {
		return "", fmt.Errorf("resolve transfer history user: %w", err)
	}
	return userID, nil
}

func (service *readService) List(ctx context.Context, userID, walletID string, page paging.Request) (TransferPage, error) {
	result, err := service.repository.List(ctx, userID, walletID, page)
	if err != nil {
		return TransferPage{}, fmt.Errorf("list transfer history: %w", err)
	}
	return result, nil
}

func (service *readService) Get(ctx context.Context, userID, transferID string) (TransferResponse, error) {
	item, err := service.repository.Get(ctx, userID, transferID)
	if err != nil {
		return TransferResponse{}, fmt.Errorf("get transfer: %w", err)
	}
	return item, nil
}
