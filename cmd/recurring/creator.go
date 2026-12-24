package main

import (
	"context"
	"strings"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/recurring"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
)

type transactionCreator struct {
	service transactions.WriteService
}

func (creator transactionCreator) Create(ctx context.Context, tx idempotency.Transaction, item recurring.Scheduled, today time.Time) error {
	input := transactions.WriteInput{
		Title: item.Title, Description: item.Description, Amount: item.Amount,
		Date: today.Format("2006-01-02"), WalletID: item.WalletID,
		CategoryID: item.CategoryID, Source: "recurring",
		Language: item.Language, Recurring: true,
	}
	_, err := creator.service.Create(ctx, tx, item.UserID, input, strings.ToLower(item.Type))
	return err
}
