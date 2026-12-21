package pg

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

type fakeBeginner struct {
	tx  pgx.Tx
	err error
}

func (beginner fakeBeginner) Begin(context.Context) (pgx.Tx, error) {
	return beginner.tx, beginner.err
}

type fakeTx struct {
	pgx.Tx
	commitErr   error
	rollbackErr error
	committed   bool
	rolledBack  bool
}

func (tx *fakeTx) Commit(context.Context) error {
	tx.committed = true
	return tx.commitErr
}

func (tx *fakeTx) Rollback(context.Context) error {
	tx.rolledBack = true
	return tx.rollbackErr
}

func TestWithTxCommitsSuccessfulOperation(t *testing.T) {
	tx := &fakeTx{}
	called := false
	err := WithTx(context.Background(), fakeBeginner{tx: tx}, func(got pgx.Tx) error {
		called = got == tx
		return nil
	})
	if err != nil {
		t.Fatalf("WithTx() error = %v", err)
	}
	if !called || !tx.committed || tx.rolledBack {
		t.Fatalf("operation/commit/rollback = %v/%v/%v", called, tx.committed, tx.rolledBack)
	}
}

func TestWithTxRollsBackOperationFailure(t *testing.T) {
	tx := &fakeTx{}
	cause := errors.New("write failed")
	err := WithTx(context.Background(), fakeBeginner{tx: tx}, func(pgx.Tx) error {
		return cause
	})
	if !errors.Is(err, cause) || !tx.rolledBack || tx.committed {
		t.Fatalf("WithTx() error=%v committed=%v rolledBack=%v", err, tx.committed, tx.rolledBack)
	}
}

func TestWithTxReportsBeginAndRollbackFailures(t *testing.T) {
	beginErr := errors.New("begin failed")
	if err := WithTx(context.Background(), fakeBeginner{err: beginErr}, func(pgx.Tx) error {
		return nil
	}); !errors.Is(err, beginErr) {
		t.Fatalf("WithTx() begin error = %v", err)
	}

	tx := &fakeTx{rollbackErr: errors.New("rollback failed")}
	cause := errors.New("operation failed")
	err := WithTx(context.Background(), fakeBeginner{tx: tx}, func(pgx.Tx) error {
		return cause
	})
	if !errors.Is(err, cause) || !errors.Is(err, tx.rollbackErr) {
		t.Fatalf("WithTx() should retain operation and rollback failures: %v", err)
	}
}

func TestWithTxRollsBackAfterCommitFailure(t *testing.T) {
	tx := &fakeTx{commitErr: errors.New("commit failed")}
	err := WithTx(context.Background(), fakeBeginner{tx: tx}, func(pgx.Tx) error {
		return nil
	})
	if !errors.Is(err, tx.commitErr) || !tx.rolledBack {
		t.Fatalf("WithTx() error=%v rolledBack=%v", err, tx.rolledBack)
	}
}
