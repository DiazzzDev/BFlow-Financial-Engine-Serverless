package receiptapp

import (
	"context"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/receipts"
	"github.com/diazzzdev/bflow-serverless/internal/transactions"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeTransaction struct {
	query string
	args  []any
}

func (tx *fakeTransaction) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	tx.query, tx.args = query, args
	return pgconn.NewCommandTag("UPDATE 1"), nil
}
func (*fakeTransaction) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (*fakeTransaction) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }

type fakeWriter struct {
	input transactions.WriteInput
	kind  string
}

func (*fakeWriter) ResolveUser(context.Context, string) (string, error) { return "", nil }
func (writer *fakeWriter) Create(_ context.Context, _ idempotency.Transaction, _ string, input transactions.WriteInput, kind string) (transactions.WriteResponse, error) {
	writer.input, writer.kind = input, kind
	return transactions.WriteResponse{ID: "transaction-id"}, nil
}
func (*fakeWriter) CreateImportedBatch(context.Context, idempotency.Transaction, string, []transactions.ImportedWriteInput) ([]transactions.WriteResponse, error) {
	return nil, nil
}
func (*fakeWriter) CreateQuick(context.Context, idempotency.Transaction, string, transactions.QuickWriteInput, string) (transactions.WriteResponse, error) {
	return transactions.WriteResponse{}, nil
}
func (*fakeWriter) Update(context.Context, string, string, transactions.WriteInput, string) (transactions.WriteResponse, error) {
	return transactions.WriteResponse{}, nil
}
func (*fakeWriter) Delete(context.Context, string, string, string) error { return nil }
func (*fakeWriter) RecordAudit(context.Context, string, string, string, string, int) error {
	return nil
}

func TestTransactionCreatorLinksReceiptToExpense(t *testing.T) {
	writer := &fakeWriter{}
	creator := NewTransactionCreator(writer)
	tx := &fakeTransaction{}
	date := "2026-01-02"
	confirmation, err := creator.Create(context.Background(), tx, "user-id", receipts.Receipt{FileID: "file-id", WalletID: "wallet-id"}, receipts.ConfirmInput{
		Type: "EXPENSE", Title: "Groceries", Amount: "15.25", Date: &date,
	})
	if err != nil {
		t.Fatal(err)
	}
	if confirmation.ID != "transaction-id" || writer.kind != "expense" || writer.input.Source != "receipt" {
		t.Fatalf("unexpected transaction mapping: %#v %#v", confirmation, writer)
	}
	if tx.query != "UPDATE expenses SET receipt_file_id=$1::uuid WHERE id=$2::uuid AND user_id=$3::uuid" {
		t.Fatalf("receipt link query = %q", tx.query)
	}
}
