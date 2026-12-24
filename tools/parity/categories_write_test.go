package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/diazzzdev/bflow-serverless/internal/categories"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWriteParityCategoriesCreate(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	monoPool := openWriteParityPool(t, ctx, config.monolithDB)
	goPool := openWriteParityPool(t, ctx, config.goDB)
	goAdmin := openWriteParityAdminPool(t, ctx, config)
	name := fmt.Sprintf("parity-write-category-%d", time.Now().UnixNano())
	resetCategory(t, ctx, monoPool, name)
	resetCategory(t, ctx, goAdmin, name)
	t.Cleanup(func() {
		resetCategory(t, ctx, monoPool, name)
		resetCategory(t, ctx, goAdmin, name)
	})
	token := accessToken(t, config, time.Now())
	body := []byte(fmt.Sprintf(`{"name":%q,"type":"EXPENSE","icon":"fork","color":"#123456"}`, name))
	monoResponse, err := postMonolith(config.monolithURL, token, "/api/v1/categories", body)
	if err != nil {
		t.Fatal(err)
	}
	handler := categories.NewWriteHandler(categories.NewService(categories.NewRepository(goPool)), nil)
	goResponse, err := handler.Handle(ctx, categoryEvent(token, body))
	if err != nil {
		t.Fatal(err)
	}
	assertSameWriteResponse(t, monoResponse.status, monoResponse.body, goResponse.StatusCode, []byte(goResponse.Body))
	monoRow := readCreatedCategory(t, ctx, monoPool, name)
	goRow := readCreatedCategory(t, ctx, goPool, name)
	if monoRow != goRow {
		t.Fatalf("created category rows differ: monolith=%+v Go=%+v", monoRow, goRow)
	}
	t.Log("write parity cases: declared=1 executed=1 passed=1")
}

func TestWriteParityCategoriesValidation(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated monolith and Go write parity environment")
	}
	ctx := context.Background()
	goPool := openWriteParityPool(t, ctx, config.goDB)
	token := accessToken(t, config, time.Now())
	tests := []struct {
		name string
		body []byte
	}{
		{name: "blank name", body: []byte(`{"name":"  "}`)},
		{name: "unknown type", body: []byte(`{"name":"parity-write-invalid-type","type":"OTHER"}`)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			monoResponse, err := postMonolith(config.monolithURL, token, "/api/v1/categories", test.body)
			if err != nil {
				t.Fatal(err)
			}
			handler := categories.NewWriteHandler(categories.NewService(categories.NewRepository(goPool)), nil)
			goResponse, err := handler.Handle(ctx, categoryEvent(token, test.body))
			if err != nil {
				t.Fatal(err)
			}
			assertSameWriteResponse(t, monoResponse.status, monoResponse.body, goResponse.StatusCode, []byte(goResponse.Body))
			var count int
			if err := goPool.QueryRow(ctx, "SELECT count(*) FROM categories WHERE name = 'parity-write-invalid-type'").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("invalid category rows = %d, want 0", count)
			}
		})
	}
	t.Log("write parity cases: declared=2 executed=2 passed=2")
}

func categoryEvent(token string, body []byte) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath: "/api/v1/categories",
		Body:    string(body),
		Headers: map[string]string{"authorization": "Bearer " + token, "content-type": "application/json", "accept-language": "es"},
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			RouteKey: "POST /api/v1/categories",
			HTTP:     events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: http.MethodPost},
			Authorizer: &events.APIGatewayV2HTTPRequestContextAuthorizerDescription{JWT: &events.APIGatewayV2HTTPRequestContextAuthorizerJWTDescription{
				Claims: map[string]string{"sub": "parity-owner", "token_use": "access"},
			}},
		},
	}
}

type categoryWriteRow struct {
	name          string
	typeName      string
	icon          string
	color         string
	systemDefined bool
}

func readCreatedCategory(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) categoryWriteRow {
	t.Helper()
	var row categoryWriteRow
	var categoryType, icon, color pgtype.Text
	if err := pool.QueryRow(ctx, `SELECT name, type, icon, color, system_defined FROM categories WHERE name = $1`, name).
		Scan(&row.name, &categoryType, &icon, &color, &row.systemDefined); err != nil {
		t.Fatal(err)
	}
	row.typeName, row.icon, row.color = categoryType.String, icon.String, color.String
	return row
}

func resetCategory(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) {
	t.Helper()
	if _, err := pool.Exec(ctx, "DELETE FROM categories WHERE name = $1 AND system_defined = false", name); err != nil {
		t.Fatal(err)
	}
}
