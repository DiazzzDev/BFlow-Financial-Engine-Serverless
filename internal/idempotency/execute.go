package idempotency

import (
	"context"
	"fmt"
	"time"
)

func execute(ctx context.Context, store executionStore, request Request, operation Operation, ttl time.Duration) (Result, error) {
	hash := RequestHash(request.Body)
	tx, err := store.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin idempotency transaction: %w", err)
	}
	defer tx.Rollback(ctx)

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

	result, err := operation(ctx, tx.PGTx())
	if err != nil {
		return Result{}, err
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		return rollbackResult(ctx, tx, result)
	}
	return persist(ctx, store, tx, request, hash, result, ttl)
}

func rollbackResult(ctx context.Context, tx executionTx, result Result) (Result, error) {
	if err := tx.Rollback(ctx); err != nil {
		return Result{}, fmt.Errorf("rollback unsuccessful operation: %w", err)
	}
	return result, nil
}

func persist(ctx context.Context, store executionStore, tx executionTx, request Request, hash string, result Result, ttl time.Duration) (Result, error) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	inserted, err := tx.Save(ctx, request, hash, result, ttl)
	if err != nil {
		return Result{}, fmt.Errorf("persist idempotency response: %w", err)
	}
	if !inserted {
		return replayConcurrent(ctx, store, tx, request, hash)
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit idempotent operation: %w", err)
	}
	return result, nil
}

func replayConcurrent(ctx context.Context, store executionStore, tx executionTx, request Request, hash string) (Result, error) {
	if err := tx.Rollback(ctx); err != nil {
		return Result{}, fmt.Errorf("rollback concurrent idempotent operation: %w", err)
	}
	existing, err := store.Find(ctx, request)
	if err != nil {
		return Result{}, err
	}
	if existing == nil {
		return Result{}, fmt.Errorf("idempotency record disappeared after concurrent conflict")
	}
	result, found, err := replay(existing, hash)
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
	return cached.result, true, nil
}
