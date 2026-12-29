package effects

import (
	"context"
	"strconv"
	"sync"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/goroutineleak"
)

func TestBatchConcurrentAddDeduplicatesIDs(t *testing.T) {
	defer goroutineleak.Track(t)()
	ctx, batch := WithBatch(context.Background())
	const workers, notices = 16, 24
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for id := range notices {
				Add(ctx, Notification{ID: strconv.Itoa(id), Type: "BUDGET_WARNING"})
			}
		}()
	}
	group.Wait()
	if items := batch.Drain(); len(items) != notices {
		t.Fatalf("concurrent batch contains %d notifications, want %d", len(items), notices)
	}
}
