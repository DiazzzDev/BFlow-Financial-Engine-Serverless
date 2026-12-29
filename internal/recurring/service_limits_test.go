package recurring

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
)

func TestRunDefersDueItemsPastConfiguredLimitUntilNextInvocation(t *testing.T) {
	repository := &queuedRecurringRepository{due: []string{"r1", "r2", "r3", "r4", "r5"}}
	service := NewServiceWithEffectsAndLimits(repository, successfulCreator{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil,
		ExecutionLimits{MaxPerInvocation: 2, DeadlineMargin: time.Second})
	today := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)

	if err := service.Run(context.Background(), today); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(repository.executed, ","), "r1,r2"; got != want {
		t.Fatalf("first invocation executed %q, want %q", got, want)
	}
	if got, want := strings.Join(repository.due, ","), "r3,r4,r5"; got != want {
		t.Fatalf("remaining due rows %q, want %q", got, want)
	}

	if err := service.Run(context.Background(), today); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(repository.executed, ","), "r1,r2,r3,r4"; got != want {
		t.Fatalf("second invocation executed %q, want %q", got, want)
	}
	if got, want := strings.Join(repository.due, ","), "r5"; got != want {
		t.Fatalf("remaining due rows after second invocation %q, want %q", got, want)
	}
}

func TestRunStopsAtDeadlineMarginAndLogsDeferredDueItems(t *testing.T) {
	repository := &queuedRecurringRepository{due: []string{"r1", "r2", "r3"}}
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	service := NewServiceWithEffectsAndLimits(repository, delayedCreator{delay: time.Second}, logger, nil, nil,
		ExecutionLimits{MaxPerInvocation: 10, DeadlineMargin: 1500 * time.Millisecond})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := service.Run(ctx, time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(repository.executed, ","), "r1"; got != want {
		t.Fatalf("executed %q before deadline margin, want %q", got, want)
	}
	for _, field := range []string{`"due":3`, `"processed":1`, `"failed":0`, `"deferred":2`, `"duration_ms":`, `"stop_reason":"deadline_margin"`} {
		if !strings.Contains(output.String(), field) {
			t.Errorf("structured summary missing %s: %s", field, output.String())
		}
	}
}

func TestExecutionLimitsReadConfigurableEnvironment(t *testing.T) {
	t.Setenv("RECURRING_MAX_PER_INVOCATION", "23")
	t.Setenv("RECURRING_DEADLINE_MARGIN", "4s")
	limits, err := ExecutionLimitsFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	if limits.MaxPerInvocation != 23 || limits.DeadlineMargin != 4*time.Second {
		t.Fatalf("limits=%+v, want max 23 and margin 4s", limits)
	}
}

func TestDueIDsQueryOrdersBeforeApplyingTheLimit(t *testing.T) {
	query := strings.Join(strings.Fields(dueIDsSQL), " ")
	if !strings.Contains(query, "ORDER BY next_execution_date, id LIMIT $2") {
		t.Fatalf("due query must apply the limit after a stable next_execution_date order: %s", query)
	}
}

type queuedRecurringRepository struct {
	due      []string
	executed []string
}

func (repository *queuedRecurringRepository) DueIDs(_ context.Context, _ time.Time, limit int) ([]string, int, error) {
	count := len(repository.due)
	if limit < count {
		count = limit
	}
	return append([]string(nil), repository.due[:count]...), len(repository.due), nil
}

func (repository *queuedRecurringRepository) ExecuteDue(ctx context.Context, id string, today time.Time, operation ExecuteOperation) error {
	_, err := operation(ctx, nil, Scheduled{ID: id, UserStatus: "ACTIVE", Type: "EXPENSE", NextDate: today, Frequency: "DAILY", Interval: 1})
	if err != nil {
		return err
	}
	repository.executed = append(repository.executed, id)
	for index, dueID := range repository.due {
		if dueID == id {
			repository.due = append(repository.due[:index], repository.due[index+1:]...)
			break
		}
	}
	return nil
}

func (*queuedRecurringRepository) RecordFailure(context.Context, string, string, time.Time) (*FailureNotification, error) {
	return nil, errors.New("unexpected failure recording")
}

type successfulCreator struct{}

func (successfulCreator) Create(context.Context, idempotency.Transaction, Scheduled, time.Time) error {
	return nil
}

type delayedCreator struct{ delay time.Duration }

func (creator delayedCreator) Create(ctx context.Context, _ idempotency.Transaction, _ Scheduled, _ time.Time) error {
	timer := time.NewTimer(creator.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
