package joblock

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//nolint:gocognit,gocyclo // The test asserts both runtimes against one real ShedLock row and cleanup path.
func TestShedLockInteroperability(t *testing.T) {
	databaseURL := os.Getenv("JOBLOCK_TEST_DATABASE_URL")
	probeURL := strings.TrimRight(os.Getenv("SHEDLOCK_PROBE_URL"), "/")
	if databaseURL == "" || probeURL == "" {
		t.Skip("isolated monolith database URL and ShedLock probe URL are required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := New(pool)
	client := &http.Client{Timeout: 3 * time.Second}
	waitForProbe(t, ctx, client, probeURL)

	for _, name := range []string{
		"recurringTransactions", "idempotencyCleanup",
		"walletInvitationCleanup", "storedFileCleanup",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := pool.Exec(ctx, "UPDATE shedlock SET lock_until=timezone('utc', CURRENT_TIMESTAMP) WHERE name=$1", name); err != nil {
				t.Fatalf("expire previous isolated lock row: %v", err)
			}
			defer func() {
				if _, err := pool.Exec(context.Background(), "UPDATE shedlock SET lock_until=timezone('utc', CURRENT_TIMESTAMP) WHERE name=$1", name); err != nil {
					t.Errorf("expire isolated lock after interoperability case: %v", err)
				}
			}()

			t.Run("Go owner blocks ShedLock provider", func(t *testing.T) {
				owner := "go-test:" + name + ":" + fmt.Sprint(time.Now().UnixNano())
				acquired, err := store.TryAcquire(ctx, name, owner, DefaultLockAtMostFor)
				if err != nil || !acquired {
					t.Fatalf("Go TryAcquire() = %v, %v; want true, nil", acquired, err)
				}
				defer func() {
					if err := store.Release(context.Background(), name, owner); err != nil {
						t.Errorf("release Go-owned test lock: %v", err)
					}
				}()
				if status := requestJob(t, client, probeURL, name); status != http.StatusNoContent {
					t.Fatalf("ShedLock task executor status = %d, want %d (task skipped)", status, http.StatusNoContent)
				}
			})

			t.Run("ShedLock provider blocks Go owner", func(t *testing.T) {
				if status := requestLock(t, client, probeURL, http.MethodPost, name); status != http.StatusCreated {
					t.Fatalf("ShedLock provider status = %d, want %d", status, http.StatusCreated)
				}
				defer requestLock(t, client, probeURL, http.MethodDelete, name)
				acquired, err := store.TryAcquire(ctx, name, "go-test-contender:"+name, DefaultLockAtMostFor)
				if err != nil || acquired {
					t.Fatalf("Go TryAcquire() = %v, %v; want false, nil", acquired, err)
				}
			})
		})
	}
}

func waitForProbe(t *testing.T, ctx context.Context, client *http.Client, probeURL string) {
	t.Helper()
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, probeURL+"/health", nil)
		if err == nil {
			response, requestErr := client.Do(request)
			if requestErr == nil {
				if err := response.Body.Close(); err != nil {
					t.Errorf("close ShedLock health response: %v", err)
				}
				if response.StatusCode == http.StatusOK {
					return
				}
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("ShedLock probe did not become ready: %v", ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func requestLock(t *testing.T, client *http.Client, probeURL, method, name string) int {
	t.Helper()
	return requestURL(t, client, method, probeURL+"/locks/"+name)
}

func requestJob(t *testing.T, client *http.Client, probeURL, name string) int {
	t.Helper()
	return requestURL(t, client, http.MethodPost, probeURL+"/jobs/"+name)
}

func requestURL(t *testing.T, client *http.Client, method, url string) int {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("ShedLock probe %s %s: %v", method, url, err)
	}
	if err := response.Body.Close(); err != nil {
		t.Errorf("close ShedLock response: %v", err)
	}
	return response.StatusCode
}
