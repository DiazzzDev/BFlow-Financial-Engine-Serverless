package maintenance

import (
	"context"
	"log/slog"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (handler *Handler) Handle(ctx context.Context, _ events.CloudWatchEvent) error {
	deleted, err := handler.service.PurgeExpiredKeys(ctx, time.Now().UTC())
	if err != nil {
		handler.logger.ErrorContext(ctx, "idempotency cleanup failed", "error", err)
		return err
	}
	handler.logger.InfoContext(ctx, "expired idempotency keys removed", "deleted", deleted)
	return nil
}
