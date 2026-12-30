package idempotency

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRequestHashAndMissingKey(t *testing.T) {
	body := []byte(`{"amount":25.00}`)
	if RequestHash(body) != RequestHash(bytes.Clone(body)) {
		t.Fatal("identical request bodies must have identical hashes")
	}
	if RequestHash(body) == RequestHash([]byte(`{"amount":30.00}`)) {
		t.Fatal("different request bodies must have different hashes")
	}

	_, err := (Middleware{}).Execute(context.Background(), Request{}, nil)
	if !errors.Is(err, ErrKeyRequired) {
		t.Fatalf("missing key error = %v, want %v", err, ErrKeyRequired)
	}
}

func TestExecuteScenarios(t *testing.T) {
	request := Request{Key: "key", UserID: "user", Endpoint: "create", Body: []byte("payload")}
	response := Result{StatusCode: 201, Body: []byte("created")}
	opErr := errors.New("operation failed")
	tests := []struct {
		name         string
		cached       *record
		operation    Result
		operationErr error
		want         Result
		wantErr      error
		wantCalls    int
		wantSaves    int
		wantCommit   bool
	}{
		{name: "first execution", operation: response, want: response, wantCalls: 1, wantSaves: 1, wantCommit: true},
		{name: "identical replay", cached: &record{requestHash: RequestHash(request.Body), result: response, active: true}, want: response},
		{name: "payload conflict", cached: &record{requestHash: RequestHash([]byte("other")), result: response, active: true}, wantErr: ErrConflict},
		{name: "error mid operation", operationErr: opErr, wantErr: opErr, wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{cached: tt.cached}
			calls := 0
			operation := func(context.Context, Transaction) (Result, error) {
				calls++
				return tt.operation, tt.operationErr
			}

			got, err := execute(context.Background(), store, request, operation, time.Hour)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("execute() error = %v, want %v", err, tt.wantErr)
			}
			if got.StatusCode != tt.want.StatusCode || !bytes.Equal(got.Body, tt.want.Body) {
				t.Fatalf("execute() = %+v, want %+v", got, tt.want)
			}
			if calls != tt.wantCalls || store.tx.saves != tt.wantSaves || store.tx.committed != tt.wantCommit {
				t.Fatalf("calls/saves/committed = %d/%d/%v", calls, store.tx.saves, store.tx.committed)
			}
		})
	}
}

type fakeStore struct {
	cached *record
	tx     fakeTx
}

func (s *fakeStore) Begin(context.Context) (executionTx, error) {
	s.tx.cached = s.cached
	return &s.tx, nil
}

type fakeTx struct {
	cached       *record
	saves        int
	committed    bool
	saveConflict bool
	savedReq     Request
	savedHash    string
	saved        Result
	savedTTL     time.Duration
	rollbackErr  error
}

func (tx *fakeTx) PGTx() Transaction { return tx }
func (tx *fakeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (tx *fakeTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (tx *fakeTx) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }
func (tx *fakeTx) Lock(context.Context, Request) error                     { return nil }
func (tx *fakeTx) Find(context.Context, Request) (*record, error) {
	if tx.cached != nil && !tx.cached.active {
		return nil, nil
	}
	return tx.cached, nil
}
func (tx *fakeTx) FindAny(context.Context, Request) (*record, error) {
	return tx.cached, nil
}
func (tx *fakeTx) Save(_ context.Context, request Request, hash string, result Result, ttl time.Duration) (bool, error) {
	tx.saves++
	tx.savedReq, tx.savedHash, tx.saved, tx.savedTTL = request, hash, result, ttl
	if !tx.saveConflict {
		tx.cached = &record{requestHash: hash, result: result, active: true}
	}
	return !tx.saveConflict, nil
}

func TestExecutePersistsMonolithContract(t *testing.T) {
	body := []byte(" {\"amount\":25.00} ")
	request := Request{Key: " opaque/key ", UserID: "00000000-0000-4000-8000-000000000101", Endpoint: "/api/v1/expenses", Body: body}
	want := Result{StatusCode: 201, Body: []byte(`{"success":true}`)}
	store := &fakeStore{}
	got, err := execute(context.Background(), store, request, func(context.Context, Transaction) (Result, error) {
		return want, nil
	}, 0)
	if err != nil || got.StatusCode != want.StatusCode || !bytes.Equal(got.Body, want.Body) {
		t.Fatalf("execute() = (%+v, %v), want (%+v, nil)", got, err, want)
	}
	saved := store.tx.savedReq
	if saved.Key != request.Key || saved.UserID != request.UserID || saved.Endpoint != request.Endpoint || !bytes.Equal(saved.Body, body) {
		t.Fatalf("persisted request = %+v, want exact key/scope/body %+v", saved, request)
	}
	if store.tx.savedHash != RequestHash(body) || store.tx.savedTTL != 24*time.Hour {
		t.Fatalf("persisted hash/TTL = %q/%s, want %q/24h", store.tx.savedHash, store.tx.savedTTL, RequestHash(body))
	}
	if store.tx.saved.StatusCode != want.StatusCode || !bytes.Equal(store.tx.saved.Body, want.Body) {
		t.Fatalf("persisted response = %+v, want %+v", store.tx.saved, want)
	}
}

func TestExecuteReportsDeferredRollbackFailure(t *testing.T) {
	operationErr := errors.New("operation failed")
	rollbackErr := errors.New("rollback failed")
	store := &fakeStore{}
	store.tx.rollbackErr = rollbackErr
	_, err := execute(context.Background(), store, Request{Key: "key", UserID: "user", Endpoint: "create"}, func(context.Context, Transaction) (Result, error) {
		return Result{}, operationErr
	}, time.Hour)
	if !errors.Is(err, operationErr) || !errors.Is(err, rollbackErr) {
		t.Fatalf("execute() error = %v, want operation and rollback errors", err)
	}
}

func TestExpiredRecordIsNotRefreshed(t *testing.T) {
	old := &record{requestHash: "old", result: Result{StatusCode: 201, Body: []byte("old")}}
	store := &fakeStore{cached: old}
	store.tx.saveConflict = true
	want := Result{StatusCode: 201, Body: []byte("new")}
	got, err := execute(context.Background(), store, Request{Key: "key", UserID: "user", Endpoint: "/create", Body: []byte("body")}, func(context.Context, Transaction) (Result, error) {
		return want, nil
	}, time.Hour)
	if err != nil || got.StatusCode != want.StatusCode || !bytes.Equal(got.Body, want.Body) || !store.tx.committed {
		t.Fatalf("expired key result/commit = (%+v, %v, %v), want new result and commit", got, err, store.tx.committed)
	}
	if store.tx.cached != old {
		t.Fatal("expired monolith key must not be replaced")
	}
}
func (tx *fakeTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *fakeTx) Rollback(context.Context) error { return tx.rollbackErr }

func TestReplayReturnsCachedResponseOrConflict(t *testing.T) {
	cached := &record{
		requestHash: RequestHash([]byte("same request")),
		result:      Result{StatusCode: 201, Body: []byte(`{"success":true}`)},
	}

	got, found, err := replay(cached, RequestHash([]byte("same request")))
	if err != nil || !found || got.StatusCode != 201 || string(got.Body) != `{"success":true}` {
		t.Fatalf("replay() = (%+v, %v, %v)", got, found, err)
	}
	_, found, err = replay(cached, RequestHash([]byte("different request")))
	if found || !errors.Is(err, ErrConflict) {
		t.Fatalf("different body replay = (found %v, error %v), want ErrConflict", found, err)
	}
}
