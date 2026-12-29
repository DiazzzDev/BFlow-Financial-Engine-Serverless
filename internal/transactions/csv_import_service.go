package transactions

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/apigw"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
)

const (
	csvMaxFileBytes = 2 << 20
	csvBatchSize    = 100
)

// CSVImportService parses CSV rows and applies valid rows in atomic batches.
type CSVImportService struct {
	repository CSVImportRepository
	executor   CSVImportBatchExecutor
}

// CSVImportRepository resolves the importing user, wallet access, and categories.
type CSVImportRepository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	WalletAccessible(context.Context, string, string) (bool, error)
	ResolveCategory(context.Context, string) (resolvedCSVCategory, bool, error)
}

// NewCSVImportService creates the CSV import application service.
func NewCSVImportService(repository CSVImportRepository, executor CSVImportBatchExecutor) *CSVImportService {
	return &CSVImportService{repository: repository, executor: executor}
}

// ResolveUser resolves an active database user from the authenticated subject.
func (service *CSVImportService) ResolveUser(ctx context.Context, subject string) (string, error) {
	return service.repository.ResolveActiveUser(ctx, subject)
}

// Import parses and applies CSV transactions for a wallet the user can access.
func (service *CSVImportService) Import(ctx context.Context, userID, walletID, language string, content []byte) (CSVImportSummary, error) {
	if walletID == "" {
		return CSVImportSummary{}, httpx.NewAPIError(400, "BAD_REQUEST", "walletId is required", nil)
	}
	if !apigw.ValidUUID(walletID) {
		return CSVImportSummary{}, httpx.NewAPIError(400, "BAD_REQUEST", "walletId must be a UUID", nil)
	}
	if len(content) == 0 {
		return CSVImportSummary{}, httpx.NewAPIError(400, "BAD_REQUEST", "CSV file is required", nil)
	}
	if len(content) > csvMaxFileBytes {
		return CSVImportSummary{}, httpx.NewAPIError(400, "BAD_REQUEST", "CSV file exceeds the maximum allowed size of 2MB", nil)
	}
	allowed, err := service.repository.WalletAccessible(ctx, walletID, userID)
	if err != nil {
		return CSVImportSummary{}, fmt.Errorf("check CSV import wallet membership: %w", err)
	}
	if !allowed {
		return CSVImportSummary{}, httpx.ErrWalletAccessDenied
	}
	results, pending, err := parseCSV(ctx, content, language, service.repository.ResolveCategory)
	if err != nil {
		return CSVImportSummary{}, err
	}
	for start := 0; start < len(pending); start += csvBatchSize {
		end := min(start+csvBatchSize, len(pending))
		batch := pending[start:end]
		outcomes, batchErr := service.executor.Execute(ctx, userID, walletID, language, batch)
		if batchErr != nil {
			for _, row := range batch {
				kind, message := row.kind, "Batch failed: "+batchErr.Error()
				results[row.rowNumber-1] = &CSVImportResult{Row: row.rowNumber, Type: &kind, Message: &message}
			}
			continue
		}
		for index, row := range batch {
			kind, id := row.kind, outcomes[index].ID
			results[row.rowNumber-1] = &CSVImportResult{Row: row.rowNumber, Success: true, Type: &kind, TransactionID: &id}
		}
	}
	return summarizeCSV(results), nil
}

func summarizeCSV(rows []*CSVImportResult) CSVImportSummary {
	results := make([]CSVImportResult, 0, len(rows))
	successes := 0
	for _, row := range rows {
		if row == nil {
			continue
		}
		if row.Success {
			successes++
		}
		results = append(results, *row)
	}
	return CSVImportSummary{TotalRows: len(results), SuccessCount: successes, FailureCount: len(results) - successes, Results: results}
}

func badCSV(message string) error {
	return httpx.NewAPIError(400, "BAD_REQUEST", message, nil)
}
