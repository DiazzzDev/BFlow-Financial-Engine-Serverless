package recurring

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (handler *Handler) Handle(ctx context.Context, _ events.CloudWatchEvent) error {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return fmt.Errorf("load recurring business timezone: %w", err)
	}
	return handler.service.Run(ctx, time.Now().In(location))
}
