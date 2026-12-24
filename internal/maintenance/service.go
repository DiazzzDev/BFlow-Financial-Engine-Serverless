package maintenance

import (
	"context"
	"fmt"
	"time"
)

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (service *Service) PurgeExpiredKeys(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := service.repository.PurgeExpiredKeys(ctx, cutoff)
	if err != nil {
		return 0, fmt.Errorf("purge idempotency keys: %w", err)
	}
	return deleted, nil
}
