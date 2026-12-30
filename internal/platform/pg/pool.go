package pg

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open creates and verifies a PostgreSQL connection pool.
func Open(ctx context.Context, connectionString string) (*pgxpool.Pool, error) {
	if connectionString == "" {
		return nil, fmt.Errorf("database connection string is required")
	}
	if err := requireTLS(connectionString); err != nil {
		return nil, err
	}

	cfg, err := pgxpool.ParseConfig(connectionString)
	if err != nil {
		return nil, fmt.Errorf("parse database connection string: %w", err)
	}
	maxConns, err := maxConnections()
	if err != nil {
		return nil, err
	}

	cfg.MaxConns = maxConns
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func requireTLS(connectionString string) error {
	parsed, err := url.Parse(connectionString)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return fmt.Errorf("database connection must be a PostgreSQL URL")
	}
	switch parsed.Query().Get("sslmode") {
	case "require", "verify-ca", "verify-full":
		return nil
	default:
		return fmt.Errorf("database URL sslmode must require TLS (require, verify-ca, or verify-full)")
	}
}

func maxConnections() (int32, error) {
	value := os.Getenv("DB_POOL_MAX_CONNS")
	if value == "" {
		return 1, nil
	}
	count, err := strconv.ParseInt(value, 10, 32)
	if err != nil || count < 1 {
		return 0, fmt.Errorf("DB_POOL_MAX_CONNS must be a positive integer")
	}
	return int32(count), nil
}
