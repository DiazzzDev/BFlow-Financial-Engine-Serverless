package recurring

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/effects"
)

func TestRunSendsFailureEmailAfterFailureIsRecorded(t *testing.T) {
	repository := &failureTestRepository{notification: &FailureNotification{To: "owner@example.test", UserName: "Owner",
		Title: "Rent", Amount: "900.00", Reason: "insufficient funds", Language: "en", Attempts: 3, Deactivated: true}}
	mailer := &fakeRecurringFailureMailer{afterRecord: func() bool { return repository.recorded }}
	service := NewServiceWithEffects(repository, failingCreator{}, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, mailer)
	if err := service.Run(context.Background(), time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if !repository.recorded || !mailer.afterRecord() || len(mailer.messages) != 1 {
		t.Fatalf("failure recorded=%v mail=%+v", repository.recorded, mailer.messages)
	}
	want := effects.RecurringFailureEmail{To: "owner@example.test", UserName: "Owner", TransactionTitle: "Rent",
		Amount: "900.00", Reason: "insufficient funds", Attempts: 3, Deactivated: true, Language: "en"}
	if mailer.messages[0] != want {
		t.Fatalf("failure email=%+v, want %+v", mailer.messages[0], want)
	}
}

type failingCreator struct{}

func (failingCreator) Create(context.Context, idempotency.Transaction, Scheduled, time.Time) error {
	return errors.New("insufficient funds")
}

type failureTestRepository struct {
	notification *FailureNotification
	recorded     bool
}

func (*failureTestRepository) DueIDs(context.Context, time.Time, int) ([]string, int, error) {
	return []string{"recurring-1"}, 1, nil
}

func (repository *failureTestRepository) ExecuteDue(ctx context.Context, _ string, today time.Time, operation ExecuteOperation) error {
	_, err := operation(ctx, nil, Scheduled{ID: "recurring-1", UserStatus: "ACTIVE", Type: "EXPENSE", NextDate: today, Frequency: "MONTHLY", Interval: 1})
	return err
}

func (repository *failureTestRepository) RecordFailure(context.Context, string, string, time.Time) (*FailureNotification, error) {
	repository.recorded = true
	return repository.notification, nil
}

type fakeRecurringFailureMailer struct {
	messages    []effects.RecurringFailureEmail
	afterRecord func() bool
}

func (mailer *fakeRecurringFailureMailer) SendRecurringFailure(_ context.Context, message effects.RecurringFailureEmail) error {
	mailer.messages = append(mailer.messages, message)
	if !mailer.afterRecord() {
		return errors.New("mail sent before failure transaction committed")
	}
	return nil
}
