package effects

import (
	"context"
	"sync"
)

type batchKey struct{}
type beforeCommitKey struct{}

// Batch is the public type used by this package.
type Batch struct {
	mu      sync.Mutex
	items   []Notification
	seenIDs map[string]struct{}
}

// WithBatch performs the corresponding operation for this package.
func WithBatch(ctx context.Context) (context.Context, *Batch) {
	batch := &Batch{seenIDs: make(map[string]struct{})}
	return context.WithValue(ctx, batchKey{}, batch), batch
}

// WithBeforeCommitNotifier performs the corresponding operation for this package.
func WithBeforeCommitNotifier(ctx context.Context, notifier Notifier) context.Context {
	if beforeCommit, ok := notifier.(BeforeCommitNotifier); ok {
		return context.WithValue(ctx, beforeCommitKey{}, beforeCommit)
	}
	return ctx
}

// BeforeCommit performs the corresponding operation for this package.
func BeforeCommit(ctx context.Context, notification Notification) error {
	notifier, ok := ctx.Value(beforeCommitKey{}).(BeforeCommitNotifier)
	if !ok {
		return nil
	}
	return notifier.BeforeCommit(ctx, notification)
}

// Add performs the corresponding operation for this package.
func Add(ctx context.Context, notification Notification) {
	batch, ok := ctx.Value(batchKey{}).(*Batch)
	if !ok {
		return
	}
	batch.mu.Lock()
	defer batch.mu.Unlock()
	if notification.ID != "" {
		if _, exists := batch.seenIDs[notification.ID]; exists {
			return
		}
		batch.seenIDs[notification.ID] = struct{}{}
	}
	batch.items = append(batch.items, notification)
}

// FromContext performs the corresponding operation for this package.
func FromContext(ctx context.Context) *Batch {
	batch, _ := ctx.Value(batchKey{}).(*Batch)
	return batch
}

// Drain performs the corresponding operation for this package.
func (batch *Batch) Drain() []Notification {
	batch.mu.Lock()
	defer batch.mu.Unlock()
	items := append([]Notification(nil), batch.items...)
	batch.items = nil
	return items
}
