package transactions

import (
	"context"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

// CSVImportBatchExecutor applies one atomic batch of parsed CSV transactions.
type CSVImportBatchExecutor interface {
	Execute(context.Context, string, string, string, []parsedCSVRow) ([]WriteResponse, error)
}

type postgresCSVImportBatchExecutor struct {
	beginner pg.Beginner
	writes   WriteService
}

// NewCSVImportBatchExecutor creates the PostgreSQL transaction batch executor.
func NewCSVImportBatchExecutor(beginner pg.Beginner, writes WriteService) CSVImportBatchExecutor {
	return postgresCSVImportBatchExecutor{beginner: beginner, writes: writes}
}

func (executor postgresCSVImportBatchExecutor) Execute(ctx context.Context, userID, walletID, language string, rows []parsedCSVRow) ([]WriteResponse, error) {
	inputs := make([]ImportedWriteInput, len(rows))
	for index, row := range rows {
		categoryID := row.categoryID
		inputs[index] = ImportedWriteInput{Kind: strings.ToLower(row.kind), Input: WriteInput{
			Title: row.title, Description: row.description, Amount: row.amount, Date: row.date,
			WalletID: walletID, CategoryID: &categoryID, Source: "import", Language: language,
		}}
	}
	var outcomes []WriteResponse
	err := pg.WithTx(ctx, executor.beginner, func(tx pgx.Tx) error {
		var createErr error
		outcomes, createErr = executor.writes.CreateImportedBatch(ctx, tx, userID, inputs)
		return createErr
	})
	if err != nil {
		return nil, err
	}
	return outcomes, nil
}
