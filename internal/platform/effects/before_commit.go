package effects

import "context"

type beforeCommitKey struct{}

// WithBeforeCommitNotifier attaches the email effects handler to a request context.
func WithBeforeCommitNotifier(ctx context.Context, notifier Notifier) context.Context {
	if notifier == nil {
		return ctx
	}
	return context.WithValue(ctx, beforeCommitKey{}, notifier)
}

// BeforeCommit invokes the email effect associated with a notification.
func BeforeCommit(ctx context.Context, notification Notification) error {
	notifier, ok := ctx.Value(beforeCommitKey{}).(Notifier)
	if !ok {
		return nil
	}
	return notifier.BeforeCommit(ctx, notification)
}
