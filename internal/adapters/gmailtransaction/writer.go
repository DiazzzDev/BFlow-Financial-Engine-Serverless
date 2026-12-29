package gmailtransaction

import (
	"context"

	"github.com/diazzzdev/bflow-serverless/internal/gmail"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5/pgconn"
)

type writer struct{ service transactions.WriteService }

// NewWriter adapts Gmail import registration to the existing financial write service.
func NewWriter(database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, beginner pg.Beginner) gmail.TransactionWriter {
	return &writer{service: transactions.NewWriteService(transactions.NewWriteRepository(database, beginner))}
}

// NewNotificationStore adapts the shared transaction notification store for Gmail.
func NewNotificationStore(database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}) effects.NotificationStore {
	return transactions.NewWriteNotificationStore(database)
}

func (adapter *writer) Create(ctx context.Context, tx idempotency.Transaction, userID string,
	input gmail.FinancialTransactionInput, kind string) (gmail.FinancialTransaction, error) {
	created, err := adapter.service.Create(ctx, tx, userID, transactions.WriteInput{
		Title: input.Title, Description: input.Description, Amount: input.Amount, Date: input.Date,
		WalletID: input.WalletID, CategoryID: input.CategoryID, Source: input.Source, Language: input.Language,
	}, kind)
	if err != nil {
		return gmail.FinancialTransaction{}, err
	}
	return gmail.FinancialTransaction{ID: created.ID}, nil
}
