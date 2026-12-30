package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
	"github.com/diazzzdev/bflow-serverless/internal/transfers"
	"github.com/jackc/pgx/v5/pgxpool"
)

const writeParitySecondWallet = "00000000-0000-4000-8000-000000000202"

//nolint:funlen,gocyclo // Setup, concurrent transfer execution, and balance invariants form one test.
func TestConcurrentCrossTransfersDoNotDeadlockOrLoseBalance(t *testing.T) {
	defer goroutineleak.Track(t)()
	config, ready := writeParityConfigFromEnv(t)
	if !ready {
		t.Skip("set isolated Go write parity environment")
	}
	ctx := context.Background()
	db := openWriteParityPool(t, ctx, config.goDB)
	admin := openWriteParityAdminPool(t, ctx, config)
	fromBalance, fromVersion := walletStateByID(t, ctx, db, writeParityWallet)
	toBalance, toVersion := walletStateByID(t, ctx, db, writeParitySecondWallet)
	ensureTransferMembership(t, ctx, db)
	resetTransferWallet(t, ctx, db, writeParityWallet, "1425.00")
	resetTransferWallet(t, ctx, db, writeParitySecondWallet, "200.00")
	if _, err := admin.Exec(ctx, "DELETE FROM transfer WHERE description LIKE 'Q13 cross transfer %' AND user_id=$1::uuid", writeParityUser); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, 2)
	t.Cleanup(func() {
		for _, id := range ids {
			if _, err := admin.Exec(ctx, "DELETE FROM transfer WHERE id=$1::uuid", id); err != nil {
				t.Errorf("cleanup transfer row: %v", err)
			}
		}
		restoreTransferWallet(t, ctx, db, writeParityWallet, fromBalance, fromVersion)
		restoreTransferWallet(t, ctx, db, writeParitySecondWallet, toBalance, toVersion)
		if _, err := db.Exec(ctx, "DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid", writeParitySecondWallet, writeParityUser); err != nil {
			t.Errorf("cleanup temporary transfer membership: %v", err)
		}
	})
	repository := transfers.NewRepository(db, db)
	outbound, inbound := "Q13 cross transfer outbound", "Q13 cross transfer inbound"
	inputs := []transfers.TransferInput{
		{FromWalletID: writeParityWallet, ToWalletID: writeParitySecondWallet, Amount: "10.00", Description: &outbound},
		{FromWalletID: writeParitySecondWallet, ToWalletID: writeParityWallet, Amount: "10.00", Description: &inbound},
	}
	var group sync.WaitGroup
	results := make(chan transferResult, len(inputs))
	deadline, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	for _, input := range inputs {
		group.Add(1)
		go func(input transfers.TransferInput) {
			defer group.Done()
			response, err := repository.Create(deadline, writeParityUser, input)
			results <- transferResult{id: response.ID, err: err}
		}(input)
	}
	group.Wait()
	close(results)
	var operationErr error
	for result := range results {
		if result.id != "" {
			ids = append(ids, result.id)
		}
		if operationErr == nil && result.err != nil {
			operationErr = result.err
		}
	}
	if operationErr != nil {
		t.Fatal(operationErr)
	}
	if len(ids) != 2 {
		t.Fatalf("cross transfers created %d rows, want 2", len(ids))
	}
	if got := balanceForWallet(t, ctx, db, writeParityWallet); got != "1425.00" {
		t.Fatalf("origin wallet balance=%s, want 1425.00", got)
	}
	if got := balanceForWallet(t, ctx, db, writeParitySecondWallet); got != "200.00" {
		t.Fatalf("destination wallet balance=%s, want 200.00", got)
	}
	t.Log("concurrency: two simultaneous cross-wallet transfers completed under a 4s deadline; balances preserved")
}

type transferResult struct {
	id  string
	err error
}

func ensureTransferMembership(t *testing.T, ctx context.Context, db *pgxpool.Pool) {
	t.Helper()
	_, err := db.Exec(ctx, `INSERT INTO wallet_users(id,wallet_id,user_id,role,created_at,is_default)
		VALUES(gen_random_uuid(),$1::uuid,$2::uuid,'MEMBER',now(),false)
		ON CONFLICT(wallet_id,user_id) DO NOTHING`, writeParitySecondWallet, writeParityUser)
	if err != nil {
		t.Fatal(err)
	}
}

func resetTransferWallet(t *testing.T, ctx context.Context, db *pgxpool.Pool, id, balance string) {
	t.Helper()
	if _, err := db.Exec(ctx, "UPDATE wallets SET balance=$1::numeric,version=0 WHERE id=$2::uuid", balance, id); err != nil {
		t.Fatal(err)
	}
}

func restoreTransferWallet(t *testing.T, ctx context.Context, db *pgxpool.Pool, id, balance string, version int) {
	t.Helper()
	if _, err := db.Exec(ctx, "UPDATE wallets SET balance=$1::numeric,version=$2 WHERE id=$3::uuid", balance, version, id); err != nil {
		t.Errorf("restore wallet %s: %v", id, err)
	}
}

func walletStateByID(t *testing.T, ctx context.Context, db *pgxpool.Pool, id string) (string, int) {
	t.Helper()
	var balance string
	var version int
	if err := db.QueryRow(ctx, "SELECT balance::text,version FROM wallets WHERE id=$1::uuid", id).Scan(&balance, &version); err != nil {
		t.Fatal(err)
	}
	return balance, version
}

func balanceForWallet(t *testing.T, ctx context.Context, db *pgxpool.Pool, id string) string {
	t.Helper()
	var balance string
	if err := db.QueryRow(ctx, "SELECT balance::text FROM wallets WHERE id=$1::uuid", id).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	return balance
}
