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
	Replayed   bool
}

type Transaction interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Operation func(context.Context, Transaction) (Result, error)

type Middleware struct {
	Pool *pgxpool.Pool
	TTL  time.Duration
}

func RequestHash(body []byte) string {
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:])
}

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
