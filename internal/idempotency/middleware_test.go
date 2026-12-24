package idempotency

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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
		{name: "identical replay", cached: &record{requestHash: RequestHash(request.Body), result: response}, want: response},
		{name: "payload conflict", cached: &record{requestHash: RequestHash([]byte("other")), result: response}, wantErr: ErrConflict},
		{name: "error mid operation", operationErr: opErr, wantErr: opErr, wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{cached: tt.cached}
			calls := 0
			operation := func(context.Context, pgx.Tx) (Result, error) {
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

func (s *fakeStore) Find(context.Context, Request) (*record, error) { return s.cached, nil }

type fakeTx struct {
	cached    *record
	saves     int
	committed bool
}

func (tx *fakeTx) PGTx() pgx.Tx                                   { return nil }
func (tx *fakeTx) Find(context.Context, Request) (*record, error) { return tx.cached, nil }
func (tx *fakeTx) Save(_ context.Context, request Request, hash string, result Result, _ time.Duration) (bool, error) {
	tx.saves++
	tx.cached = &record{requestHash: hash, result: result}
	return true, nil
}
func (tx *fakeTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *fakeTx) Rollback(context.Context) error { return nil }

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
