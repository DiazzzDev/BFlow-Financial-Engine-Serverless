package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type executionStore interface {
	Begin(context.Context) (executionTx, error)
}

type executionTx interface {
	PGTx() Transaction
	Lock(context.Context, Request) error
	Find(context.Context, Request) (*record, error)
	FindAny(context.Context, Request) (*record, error)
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

type pgTransaction struct{ tx pgx.Tx }

func (tx pgTransaction) PGTx() Transaction { return tx.tx }

func (tx pgTransaction) Lock(ctx context.Context, request Request) error {
	_, err := tx.tx.Exec(ctx, advisoryLockSQL, advisoryLockID(request))
	if err != nil {
		return fmt.Errorf("lock idempotency scope: %w", err)
	}
	return nil
}

func (tx pgTransaction) Find(ctx context.Context, request Request) (*record, error) {
	return find(ctx, tx.tx, request)
}

func (tx pgTransaction) FindAny(ctx context.Context, request Request) (*record, error) {
	return findAny(ctx, tx.tx, request)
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
		ON CONFLICT (idempotency_key, user_id, endpoint) DO NOTHING
		RETURNING id::text`

const advisoryLockSQL = `SELECT pg_advisory_xact_lock($1)`

func advisoryLockID(request Request) int64 {
	hash := sha256.New()
	for _, value := range []string{request.UserID, request.Endpoint, request.Key} {
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(value)))
		_, _ = hash.Write(size[:])
		_, _ = hash.Write([]byte(value))
	}
	return int64(binary.BigEndian.Uint64(hash.Sum(nil)[:8]))
}

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type record struct {
	requestHash string
	result      Result
	active      bool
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

const findAnySQL = `
		SELECT request_hash, status_code, response_body, expires_at > now()
		FROM idempotency_keys
		WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3`

func findAny(ctx context.Context, query querier, request Request) (*record, error) {
	var found record
	err := query.QueryRow(ctx, findAnySQL, request.Key, request.UserID, request.Endpoint).
		Scan(&found.requestHash, &found.result.StatusCode, &found.result.Body, &found.active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find idempotency record: %w", err)
	}
	return &found, nil
}
