package transactions

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

// WriteRepository is the public type used by this package.
type WriteRepository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	Create(context.Context, idempotency.Transaction, string, WriteInput, string) (WriteResponse, error)
	CreateImportedBatch(context.Context, idempotency.Transaction, string, []ImportedWriteInput) ([]WriteResponse, error)
	CreateQuick(context.Context, idempotency.Transaction, string, QuickWriteInput, string) (WriteResponse, error)
	Update(context.Context, string, string, WriteInput, string) (WriteResponse, error)
	Delete(context.Context, string, string, string) error
	RecordAudit(context.Context, string, string, string, string, int) error
}

// WriteService is the public type used by this package.
type WriteService interface {
	ResolveUser(context.Context, string) (string, error)
	Create(context.Context, idempotency.Transaction, string, WriteInput, string) (WriteResponse, error)
	CreateImportedBatch(context.Context, idempotency.Transaction, string, []ImportedWriteInput) ([]WriteResponse, error)
	CreateQuick(context.Context, idempotency.Transaction, string, QuickWriteInput, string) (WriteResponse, error)
	Update(context.Context, string, string, WriteInput, string) (WriteResponse, error)
	Delete(context.Context, string, string, string) error
	RecordAudit(context.Context, string, string, string, string, int) error
}

type writeService struct{ repository WriteRepository }

// NewWriteService constructs a new WriteService.
func NewWriteService(repository WriteRepository) WriteService {
	return &writeService{repository: repository}
}

func (service *writeService) ResolveUser(ctx context.Context, subject string) (string, error) {
	return service.repository.ResolveActiveUser(ctx, subject)
}

func (service *writeService) Create(ctx context.Context, tx idempotency.Transaction, userID string, input WriteInput, kind string) (WriteResponse, error) {
	if err := validateWriteInput(input); err != nil {
		return WriteResponse{}, err
	}
	item, err := service.repository.Create(ctx, tx, userID, input, kind)
	if err != nil {
		return WriteResponse{}, mapWriteDomainError(err, kind)
	}
	return item, nil
}

func (service *writeService) CreateImportedBatch(ctx context.Context, tx idempotency.Transaction, userID string, rows []ImportedWriteInput) ([]WriteResponse, error) {
	items, err := service.repository.CreateImportedBatch(ctx, tx, userID, rows)
	if err != nil {
		return nil, mapWriteDomainError(err, "")
	}
	return items, nil
}

func (service *writeService) CreateQuick(ctx context.Context, tx idempotency.Transaction, userID string, input QuickWriteInput, kind string) (WriteResponse, error) {
	if err := validateQuickAmount(input); err != nil {
		return WriteResponse{}, err
	}
	item, err := service.repository.CreateQuick(ctx, tx, userID, input, kind)
	if err != nil {
		return WriteResponse{}, mapQuickWriteError(err, input.Language)
	}
	return item, nil
}

func (service *writeService) Update(ctx context.Context, userID, id string, input WriteInput, kind string) (WriteResponse, error) {
	if err := validateWriteInput(input); err != nil {
		return WriteResponse{}, err
	}
	item, err := service.repository.Update(ctx, userID, id, input, kind)
	if err != nil {
		return WriteResponse{}, mapWriteDomainError(err, kind)
	}
	return item, nil
}

func (service *writeService) Delete(ctx context.Context, userID, id, kind string) error {
	if err := service.repository.Delete(ctx, userID, id, kind); err != nil {
		return mapWriteDomainError(err, kind)
	}
	return nil
}

func (service *writeService) RecordAudit(ctx context.Context, userID, method, path, kind string, status int) error {
	if err := service.repository.RecordAudit(ctx, userID, method, path, kind, status); err != nil {
		return fmt.Errorf("record %s audit: %w", kind, err)
	}
	return nil
}
