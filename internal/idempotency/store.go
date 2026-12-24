package idempotency

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type executionStore interface {
	Begin(context.Context) (executionTx, error)
	Find(context.Context, Request) (*record, error)
}

type executionTx interface {
	PGTx() pgx.Tx
	Find(context.Context, Request) (*record, error)
	Save(context.Context, Request, string, Result, time.Duration) (bool, error)
	Commit(context.Context) error
	Rollback(context.Context) error
}

type pgStore struct{ pool *pgxpool.Pool }

func (s pgStore) Begin(ctx context.Context) (executionTx, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return pgTransaction{tx: tx}, nil
}

func (s pgStore) Find(ctx context.Context, request Request) (*record, error) {
	return find(ctx, s.pool, request)
}

type pgTransaction struct{ tx pgx.Tx }

func (tx pgTransaction) PGTx() pgx.Tx { return tx.tx }

func (tx pgTransaction) Find(ctx context.Context, request Request) (*record, error) {
	return find(ctx, tx.tx, request)
}

func (tx pgTransaction) Save(ctx context.Context, request Request, hash string, result Result, ttl time.Duration) (bool, error) {
	var inserted string
	err := tx.tx.QueryRow(ctx, saveSQL, request.Key, request.UserID, request.Endpoint, string(result.Body), hash, result.StatusCode, ttl.Seconds()).Scan(&inserted)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return false, err
}

func (tx pgTransaction) Commit(ctx context.Context) error   { return tx.tx.Commit(ctx) }
func (tx pgTransaction) Rollback(ctx context.Context) error { return tx.tx.Rollback(ctx) }

const saveSQL = `
		INSERT INTO idempotency_keys
			(id, idempotency_key, user_id, endpoint, response_body, request_hash, status_code, created_at, expires_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, now(), now() + ($7 * interval '1 second'))
		ON CONFLICT (idempotency_key, user_id, endpoint) DO UPDATE
		SET response_body = EXCLUDED.response_body,
			request_hash = EXCLUDED.request_hash,
			status_code = EXCLUDED.status_code,
			created_at = now(),
			expires_at = EXCLUDED.expires_at
		WHERE idempotency_keys.expires_at <= now()
		RETURNING id::text`

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type record struct {
	requestHash string
	result      Result
}

const findSQL = `
		SELECT request_hash, status_code, response_body
		FROM idempotency_keys
		WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3
			AND expires_at > now()`

func find(ctx context.Context, query querier, request Request) (*record, error) {
	var found record
	err := query.QueryRow(ctx, findSQL, request.Key, request.UserID, request.Endpoint).
		Scan(&found.requestHash, &found.result.StatusCode, &found.result.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find idempotency record: %w", err)
	}
	return &found, nil
}
