package idempotency

import (
	"bytes"
	"context"
	"errors"
	"testing"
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
