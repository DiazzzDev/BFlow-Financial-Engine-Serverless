// Package goroutineleak contains test helpers for Go 1.27's leak profile.
package goroutineleak

import (
	"bytes"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"
)

const settleInterval = 50 * time.Millisecond

// Track returns a cleanup that fails when a test adds permanently blocked goroutines.
func Track(t testing.TB) func() {
	t.Helper()
	profile := pprof.Lookup("goroutineleak")
	if profile == nil {
		t.Fatal("Go runtime does not expose the goroutineleak profile")
	}
	settle(profile)
	baseline := profile.Count()
	return func() {
		t.Helper()
		settle(profile)
		if count := profile.Count(); count > baseline {
			var dump bytes.Buffer
			if err := profile.WriteTo(&dump, 2); err != nil {
				t.Errorf("write goroutineleak profile: %v", err)
			}
			t.Errorf("goroutineleak profile increased from %d to %d:\n%s", baseline, count, dump.String())
		}
	}
}

func settle(profile *pprof.Profile) {
	runtime.GC()
	time.Sleep(settleInterval)
	runtime.GC()
	_ = profile.Count()
}
