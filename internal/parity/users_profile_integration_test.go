//go:build integration

package parity

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/users"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUserProfileGetAndPatchMatchMonolith(t *testing.T) {
	ctx := context.Background()
	monolithURL := strings.TrimRight(os.Getenv("MONOLITH_BASE_URL"), "/")
	monolithDSN := os.Getenv("PARITY_DATABASE_URL")
	goDSN := os.Getenv("PARITY_WRITE_DATABASE_URL")
	goAdminDSN := os.Getenv("PARITY_WRITE_ADMIN_DATABASE_URL")
	if monolithURL == "" || monolithDSN == "" || goDSN == "" || goAdminDSN == "" {
		t.Fatal("isolated monolith and profile parity database URLs are required")
	}
	monolithDB := qDOpenPool(t, ctx, monolithDSN)
	goDB := qDOpenPool(t, ctx, goDSN)
	goAdmin := qDOpenPool(t, ctx, goAdminDSN)
	beforeMonolith := readQDEndpointProfile(t, ctx, monolithDB)
	beforeGo := readQDEndpointProfile(t, ctx, goAdmin)
	if beforeMonolith != beforeGo {
		t.Fatalf("profile fixtures differ before Q-D: monolith=%+v Go=%+v", beforeMonolith, beforeGo)
	}
	t.Cleanup(func() {
		restoreQDEndpointProfile(t, ctx, monolithDB, beforeMonolith)
		restoreQDEndpointProfile(t, ctx, goAdmin, beforeGo)
	})
	handler := users.NewHandler(users.NewService(users.NewPostgresRepository(goDB), nil), nil)
	body := `{"name":"Q-D profile parity"}`
	assertQDEndpointParity(t, handler, "PATCH", "/api/v1/users/me", "PATCH /api/v1/users/me", "", body, "parity-owner", nil, nil)
	assertQDEndpointParity(t, handler, "GET", "/api/v1/users/me", "GET /api/v1/users/me", "", "", "parity-owner", nil, nil)
	afterMonolith := readQDEndpointProfile(t, ctx, monolithDB)
	afterGo := readQDEndpointProfile(t, ctx, goAdmin)
	if afterMonolith != afterGo || afterGo.name != "Q-D profile parity" || afterGo.nameSource != "USER" {
		t.Fatalf("profile rows differ after PATCH: monolith=%+v Go=%+v", afterMonolith, afterGo)
	}
}

type qDProfileState struct{ email, name, nameSource, language string }

func readQDEndpointProfile(t *testing.T, ctx context.Context, pool *pgxpool.Pool) qDProfileState {
	t.Helper()
	var profile qDProfileState
	err := pool.QueryRow(ctx, `SELECT email,COALESCE(name,''),name_source::text,language FROM users WHERE cognito_sub='parity-owner'`).
		Scan(&profile.email, &profile.name, &profile.nameSource, &profile.language)
	if err != nil {
		t.Fatalf("read parity-owner profile: %v", err)
	}
	return profile
}

func restoreQDEndpointProfile(t *testing.T, ctx context.Context, pool *pgxpool.Pool, profile qDProfileState) {
	t.Helper()
	if _, err := pool.Exec(ctx, `UPDATE users SET email=$2,name=$3,name_source=$4,language=$5 WHERE cognito_sub=$1`,
		"parity-owner", profile.email, profile.name, profile.nameSource, profile.language); err != nil {
		t.Errorf("restore isolated profile fixture: %v", err)
	}
}

func qDOpenPool(t *testing.T, ctx context.Context, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(fmt.Errorf("open isolated parity pool: %w", err))
	}
	t.Cleanup(pool.Close)
	return pool
}
