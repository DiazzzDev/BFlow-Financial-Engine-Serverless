package receiptapp

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
)

type transactionCreator struct{ writer transactions.WriteService }

func NewTransactionCreator(writer transactions.WriteService) receipts.TransactionCreator {
	return transactionCreator{writer: writer}
}

func (creator transactionCreator) Create(ctx context.Context, tx idempotency.Transaction, userID string, receipt receipts.Receipt, input receipts.ConfirmInput) (receipts.Confirmation, error) {
	walletID := receipt.WalletID
	writeInput := transactions.WriteInput{
		Title: input.Title, Description: input.Description, Amount: input.Amount.String(),
		Date: *input.Date, WalletID: walletID, CategoryID: input.CategoryID,
		Source: "receipt", Language: "es",
	}
	kind := "expense"
	if input.Type == "INCOME" {
		kind = "income"
	}
	created, err := creator.writer.Create(ctx, tx, userID, writeInput, kind)
	if err != nil {
		return receipts.Confirmation{}, err
	}
	query := "UPDATE " + kind + "s SET receipt_file_id=$1::uuid WHERE id=$2::uuid AND user_id=$3::uuid"
	if kind == "income" {
		query = "UPDATE incomes SET receipt_file_id=$1::uuid WHERE id=$2::uuid AND user_id=$3::uuid"
	} else {
		query = "UPDATE expenses SET receipt_file_id=$1::uuid WHERE id=$2::uuid AND user_id=$3::uuid"
	}
	if _, err := tx.Exec(ctx, query, receipt.FileID, created.ID, userID); err != nil {
		return receipts.Confirmation{}, fmt.Errorf("link receipt file to transaction: %w", err)
	}
	return receipts.Confirmation{Type: input.Type, ID: created.ID}, nil
}
