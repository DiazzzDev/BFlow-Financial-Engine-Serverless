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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrKeyRequired indicates that a write request omitted its idempotency key.
	ErrKeyRequired = errors.New("Idempotency-Key header is required")
	// ErrConflict indicates that a key was reused with a different request body.
	ErrConflict = errors.New("Idempotency-Key already used with a different request body")
)

// Request is the canonical input used to scope and persist an idempotent write.
type Request struct {
	Key      string
	UserID   string
	Endpoint string
	Body     []byte
}

// Result is the original HTTP result saved for replay.
type Result struct {
	StatusCode int
	Body       []byte
	Replayed   bool
}

// Transaction exposes the database operations needed by a business write.
type Transaction interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Operation performs one business write inside the idempotency transaction.
type Operation func(context.Context, Transaction) (Result, error)

// Middleware persists request keys and responses around business writes.
type Middleware struct {
	Pool *pgxpool.Pool
	TTL  time.Duration
}

// RequestHash returns the SHA-256 digest of the raw request body.
func RequestHash(body []byte) string {
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:])
}

// Execute replays a matching request or commits the operation and its response atomically.
func (m Middleware) Execute(ctx context.Context, request Request, operation Operation) (Result, error) {
	if err := validate(request, operation); err != nil {
		return Result{}, err
	}
	if m.Pool == nil {
		return Result{}, fmt.Errorf("idempotency database pool is required")
	}
	return execute(ctx, pgStore{pool: m.Pool}, request, operation, m.TTL)
}

func validate(request Request, operation Operation) error {
	if strings.TrimSpace(request.Key) == "" {
		return ErrKeyRequired
	}
	if strings.TrimSpace(request.UserID) == "" || strings.TrimSpace(request.Endpoint) == "" || operation == nil {
		return fmt.Errorf("user ID, endpoint, and operation are required")
	}
	return nil
}
