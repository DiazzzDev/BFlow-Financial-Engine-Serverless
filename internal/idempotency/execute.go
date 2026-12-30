package idempotency

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func execute(ctx context.Context, store executionStore, request Request, operation Operation, ttl time.Duration) (result Result, returnErr error) {
	hash := RequestHash(request.Body)
	tx, err := store.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin idempotency transaction: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			returnErr = errors.Join(returnErr, fmt.Errorf("rollback idempotency transaction: %w", rollbackErr))
		}
	}()
	if err := tx.Lock(ctx, request); err != nil {
		return Result{}, err
	}

	cached, err := tx.Find(ctx, request)
	if err != nil {
		return Result{}, err
	}
	if result, found, err := replay(cached, hash); err != nil {
		return Result{}, err
	} else if found {
		if err := tx.Rollback(ctx); err != nil {
			return Result{}, fmt.Errorf("close replay transaction: %w", err)
		}
		return result, nil
	}

	result, err = operation(ctx, tx.PGTx())
	if err != nil {
		return Result{}, err
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		return rollbackResult(ctx, tx, result)
	}
	return persist(ctx, tx, pendingExecution{request: request, hash: hash, result: result, ttl: ttl})
}

func rollbackResult(ctx context.Context, tx executionTx, result Result) (Result, error) {
	if err := tx.Rollback(ctx); err != nil {
		return Result{}, fmt.Errorf("rollback unsuccessful operation: %w", err)
	}
	return result, nil
}

type pendingExecution struct {
	request Request
	hash    string
	result  Result
	ttl     time.Duration
}

func persist(ctx context.Context, tx executionTx, pending pendingExecution) (Result, error) {
	if pending.ttl <= 0 {
		pending.ttl = 24 * time.Hour
	}
	inserted, err := tx.Save(ctx, pending.request, pending.hash, pending.result, pending.ttl)
	if err != nil {
		return Result{}, fmt.Errorf("persist idempotency response: %w", err)
	}
	if !inserted {
		return resolveConflict(ctx, tx, pending)
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit idempotent operation: %w", err)
	}
	return pending.result, nil
}

func resolveConflict(ctx context.Context, tx executionTx, pending pendingExecution) (Result, error) {
	existing, err := tx.FindAny(ctx, pending.request)
	if err != nil {
		return Result{}, err
	}
	if existing == nil {
		return Result{}, fmt.Errorf("idempotency record disappeared after unique conflict")
	}
	if !existing.active {
		if err := tx.Commit(ctx); err != nil {
			return Result{}, fmt.Errorf("commit expired idempotency operation: %w", err)
		}
		return pending.result, nil
	}
	if err := tx.Rollback(ctx); err != nil {
		return Result{}, fmt.Errorf("rollback concurrent idempotent operation: %w", err)
	}
	result, found, err := replay(existing, pending.hash)
	if err != nil {
		return Result{}, err
	}
	if !found {
		return Result{}, fmt.Errorf("idempotency result was not replayable")
	}
	return result, nil
}

func replay(cached *record, hash string) (Result, bool, error) {
	if cached == nil {
		return Result{}, false, nil
	}
	if cached.requestHash != hash {
		return Result{}, false, ErrConflict
	}
	result := cached.result
	result.Replayed = true
	return result, true, nil
}
