package jsonx

import (
	"bytes"
	"fmt"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
)

type wireSample struct {
	FileID   string            `json:"fileId"`
	Items    []string          `json:"items"`
	Metadata map[string]string `json:"metadata"`
	Enabled  bool              `json:"enabled,omitempty"`
}

type embeddedWireFields struct {
	ID string `json:"id"`
}

type embeddedWireSample struct {
	embeddedWireFields
	State string `json:"state"`
}

func TestMarshalPreservesNullCollectionsAndExactJSONKeys(t *testing.T) {
	encoded, err := Marshal(wireSample{FileID: "file-1"})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"fileId":"file-1","items":null,"metadata":null}`
	if got := string(encoded); got != want {
		t.Fatalf("Marshal() = %s, want %s", got, want)
	}
}

func TestStructLiteralInitializesPromotedEmbeddedField(t *testing.T) {
	value := embeddedWireSample{ID: "row-1", State: "ready"}
	encoded, err := Wire.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(encoded), `{"id":"row-1","state":"ready"}`; got != want {
		t.Fatalf("Marshal() = %s, want %s", got, want)
	}
}

func TestUnmarshalRequiresExactKeysAndRejectsDuplicateNames(t *testing.T) {
	var exact wireSample
	if err := Unmarshal([]byte(`{"fileId":"file-1"}`), &exact); err != nil {
		t.Fatal(err)
	}
	if exact.FileID != "file-1" {
		t.Fatalf("exact key decoded FileID = %q", exact.FileID)
	}

	var wrongCase wireSample
	if err := Unmarshal([]byte(`{"fileID":"wrong-case"}`), &wrongCase); err != nil {
		t.Fatal(err)
	}
	if wrongCase.FileID != "" {
		t.Fatalf("case-mismatched key populated FileID = %q", wrongCase.FileID)
	}

	if err := Unmarshal([]byte(`{"fileId":"first","fileId":"second"}`), &wireSample{}); err == nil {
		t.Fatal("Unmarshal() accepted a duplicate JSON object name")
	}
	if err := Unmarshal([]byte{'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'}, &map[string]string{}); err == nil {
		t.Fatal("Unmarshal() accepted invalid UTF-8 in a JSON string")
	}
}

func concurrentRoundTrips(worker int) error {
	for iteration := range 80 {
		want := wireSample{FileID: fmt.Sprintf("%d-%d", worker, iteration), Items: []string{"ok"}}
		encoded, err := Wire.Marshal(want)
		if err != nil {
			return err
		}
		got, err := Wire.Decode[wireSample](encoded)
		if err != nil {
			return err
		}
		if got.FileID != want.FileID || len(got.Items) != 1 || got.Items[0] != "ok" {
			return fmt.Errorf("round trip mismatch for %q", want.FileID)
		}
	}
	return nil
}

func TestConcurrentCodecUseLeavesNoGoroutineLeaks(t *testing.T) {
	profile := pprof.Lookup("goroutineleak")
	if profile == nil {
		t.Fatal("Go runtime did not expose the goroutineleak profile")
	}

	const workers = 24
	var wait sync.WaitGroup
	errors := make(chan error, workers)
	for worker := range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := concurrentRoundTrips(worker); err != nil {
				errors <- err
			}
		}()
	}
	wait.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}

	runtime.GC()
	if leaked := profile.Count(); leaked != 0 {
		var dump bytes.Buffer
		if err := profile.WriteTo(&dump, 2); err != nil {
			t.Fatalf("goroutineleak profile: %v", err)
		}
		if strings.TrimSpace(dump.String()) == "" {
			t.Fatalf("goroutineleak profile counted %d leaked goroutines", leaked)
		}
		t.Fatalf("goroutineleak profile counted %d leaked goroutines:\n%s", leaked, dump.String())
	}
}
