package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrKeyRequired = errors.New("Idempotency-Key header is required")
	ErrConflict    = errors.New("Idempotency-Key already used with a different request body")
)

type Request struct {
	Key      string
	UserID   string
	Endpoint string
	Body     []byte
}

type Result struct {
	StatusCode int
	Body       []byte
}

type Operation func(context.Context, pgx.Tx) (Result, error)

type Middleware struct {
	Pool *pgxpool.Pool
	TTL  time.Duration
}

func RequestHash(body []byte) string {
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:])
}

func (m Middleware) Execute(ctx context.Context, request Request, operation Operation) (Result, error) {
	if strings.TrimSpace(request.Key) == "" {
		return Result{}, ErrKeyRequired
	}
	if strings.TrimSpace(request.UserID) == "" || strings.TrimSpace(request.Endpoint) == "" || operation == nil {
		return Result{}, fmt.Errorf("user ID, endpoint, and operation are required")
	}
	if m.Pool == nil {
		return Result{}, fmt.Errorf("idempotency database pool is required")
	}

	hash := RequestHash(request.Body)
	tx, err := m.Pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin idempotency transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	cached, err := find(ctx, tx, request)
	if err != nil {
		return Result{}, err
	}
	if cached != nil {
		result, found, replayErr := replay(cached, hash)
		if replayErr != nil {
			return Result{}, replayErr
		}
		if found {
			if err := tx.Rollback(ctx); err != nil {
				return Result{}, fmt.Errorf("close replay transaction: %w", err)
			}
			return result, nil
		}
	}

	result, err := operation(ctx, tx)
	if err != nil {
		return Result{}, err
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		if err := tx.Rollback(ctx); err != nil {
			return Result{}, fmt.Errorf("rollback unsuccessful operation: %w", err)
		}
		return result, nil
	}

	ttl := m.TTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	var inserted string
	err = tx.QueryRow(ctx, `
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
		RETURNING id::text`,
		request.Key, request.UserID, request.Endpoint, string(result.Body), hash, result.StatusCode, ttl.Seconds()).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
			return Result{}, fmt.Errorf("rollback concurrent idempotent operation: %w", rollbackErr)
		}
		existing, findErr := find(ctx, m.Pool, request)
		if findErr != nil {
			return Result{}, findErr
		}
		if existing == nil {
			return Result{}, fmt.Errorf("idempotency record disappeared after concurrent conflict")
		}
		result, found, replayErr := replay(existing, hash)
		if replayErr != nil {
			return Result{}, replayErr
		}
		if found {
			return result, nil
		}
		return Result{}, fmt.Errorf("idempotency result was not replayable")
	}
	if err != nil {
		return Result{}, fmt.Errorf("persist idempotency response: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit idempotent operation: %w", err)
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

type record struct {
	requestHash string
	result      Result
}

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func find(ctx context.Context, query querier, request Request) (*record, error) {
	var found record
	err := query.QueryRow(ctx, `
		SELECT request_hash, status_code, response_body
		FROM idempotency_keys
		WHERE idempotency_key = $1 AND user_id = $2 AND endpoint = $3
			AND expires_at > now()`,
		request.Key, request.UserID, request.Endpoint,
	).Scan(&found.requestHash, &found.result.StatusCode, &found.result.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find idempotency record: %w", err)
	}
	return &found, nil
}
