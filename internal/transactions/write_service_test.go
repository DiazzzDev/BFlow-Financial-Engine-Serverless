package transactions

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

func TestWriteServiceValidatesAndMapsRepositoryErrors(t *testing.T) {
	t.Run("invalid amount stops before repository", func(t *testing.T) {
		repository := &fakeWriteRepository{}
		service := NewWriteService(repository)
		_, err := service.Create(context.Background(), nil, "user", WriteInput{Title: "Salary", Amount: "0", WalletID: "wallet"}, "income")
		var apiError *httpx.APIError
		if !errors.As(err, &apiError) || apiError.StatusCode() != http.StatusBadRequest || repository.creates != 0 {
			t.Fatalf("Create() error/calls = %v/%d, want validation error and no repository call", err, repository.creates)
		}
	})
	t.Run("missing transaction maps to 404", func(t *testing.T) {
		repository := &fakeWriteRepository{updateErr: ErrWriteNotFound}
		service := NewWriteService(repository)
		_, err := service.Update(context.Background(), "user", "id", validWriteInput(), "expense")
		var apiError *httpx.APIError
		if !errors.As(err, &apiError) || apiError.StatusCode() != http.StatusNotFound {
			t.Fatalf("Update() error = %v, want 404 APIError", err)
		}
	})
}

type fakeWriteRepository struct {
	creates   int
	createErr error
	updateErr error
	deleteErr error
}

func (repository *fakeWriteRepository) ResolveActiveUser(context.Context, string) (string, error) {
	return "user-id", nil
}
func (repository *fakeWriteRepository) Create(context.Context, idempotency.Transaction, string, WriteInput, string) (WriteResponse, error) {
	repository.creates++
	return WriteResponse{}, repository.createErr
}
func (repository *fakeWriteRepository) CreateImportedBatch(context.Context, idempotency.Transaction, string, []ImportedWriteInput) ([]WriteResponse, error) {
	repository.creates++
	return nil, repository.createErr
}
func (repository *fakeWriteRepository) CreateQuick(context.Context, idempotency.Transaction, string, QuickWriteInput, string) (WriteResponse, error) {
	repository.creates++
	return WriteResponse{}, repository.createErr
}
func (repository *fakeWriteRepository) Update(context.Context, string, string, WriteInput, string) (WriteResponse, error) {
	return WriteResponse{}, repository.updateErr
}
func (repository *fakeWriteRepository) Delete(context.Context, string, string, string) error {
	return repository.deleteErr
}
func (repository *fakeWriteRepository) RecordAudit(context.Context, string, string, string, string, int) error {
	return nil
}

func validWriteInput() WriteInput {
	return WriteInput{Title: "Salary", Amount: "10.00", Date: "2026-01-01", WalletID: "00000000-0000-4000-8000-000000000201"}
}
