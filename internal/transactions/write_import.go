package transactions

import (
	"context"
	"fmt"
	"math/big"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

// ImportedWriteInput pairs a transaction kind with its validated write input.
type ImportedWriteInput struct {
	Kind  string
	Input WriteInput
}

func (repository *postgresWriteRepository) CreateImportedBatch(ctx context.Context, tx idempotency.Transaction, userID string, rows []ImportedWriteInput) ([]WriteResponse, error) {
	if len(rows) == 0 {
		return []WriteResponse{}, nil
	}
	walletID, err := validateImportedRows(rows)
	if err != nil {
		return nil, err
	}
	batch := importedWriteBatch{
		userID: userID, rows: rows, responses: make([]WriteResponse, len(rows)),
		effects: importedWriteEffects{expenseTotal: new(big.Rat), incomeTotal: new(big.Rat), categories: make([]string, 0), seen: make(map[string]struct{})},
	}
	for _, kind := range []string{"expense", "income"} {
		if err := repository.createImportedKind(ctx, tx, kind, &batch); err != nil {
			return nil, err
		}
	}
	if err := applyImportedWalletEffects(ctx, tx, walletID, batch.effects); err != nil {
		return nil, err
	}
	return batch.responses, nil
}

type importedWriteBatch struct {
	userID    string
	rows      []ImportedWriteInput
	responses []WriteResponse
	effects   importedWriteEffects
}

type importedWriteEffects struct {
	expenseTotal *big.Rat
	incomeTotal  *big.Rat
	categories   []string
	seen         map[string]struct{}
}

func validateImportedRows(rows []ImportedWriteInput) (string, error) {
	walletID := rows[0].Input.WalletID
	for _, row := range rows {
		if row.Kind != "expense" && row.Kind != "income" || row.Input.WalletID != walletID {
			return "", fmt.Errorf("import batch must use one wallet and income or expense rows")
		}
	}
	return walletID, nil
}

func (repository *postgresWriteRepository) createImportedKind(ctx context.Context, tx idempotency.Transaction, kind string, batch *importedWriteBatch) error {
	for index, row := range batch.rows {
		if row.Kind != kind {
			continue
		}
		item, err := repository.create(ctx, tx, transactionCreate{userID: batch.userID, input: row.Input, kind: kind})
		if err != nil {
			return err
		}
		batch.responses[index] = item
		if err := batch.effects.add(row); err != nil {
			return err
		}
	}
	return nil
}

func (effects *importedWriteEffects) add(row ImportedWriteInput) error {
	amount, ok := new(big.Rat).SetString(row.Input.Amount)
	if !ok {
		return fmt.Errorf("invalid imported amount %q", row.Input.Amount)
	}
	if row.Kind == "expense" {
		effects.expenseTotal.Add(effects.expenseTotal, amount)
		if row.Input.CategoryID != nil {
			if _, exists := effects.seen[*row.Input.CategoryID]; !exists {
				effects.seen[*row.Input.CategoryID] = struct{}{}
				effects.categories = append(effects.categories, *row.Input.CategoryID)
			}
		}
		return nil
	}
	effects.incomeTotal.Add(effects.incomeTotal, amount)
	return nil
}

func applyImportedWalletEffects(ctx context.Context, tx idempotency.Transaction, walletID string, effects importedWriteEffects) error {
	if effects.expenseTotal.Sign() > 0 {
		if err := adjustWallet(ctx, tx, walletID, "-"+effects.expenseTotal.FloatString(2)); err != nil {
			return err
		}
	}
	if effects.incomeTotal.Sign() > 0 {
		if err := adjustWallet(ctx, tx, walletID, effects.incomeTotal.FloatString(2)); err != nil {
			return err
		}
	}
	for _, categoryID := range effects.categories {
		if err := evaluateExpenseBudgets(ctx, tx, walletID, &categoryID); err != nil {
			return err
		}
	}
	return nil
}
