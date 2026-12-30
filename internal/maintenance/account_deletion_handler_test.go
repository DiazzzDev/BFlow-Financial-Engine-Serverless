package maintenance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	json "github.com/diazzzdev/bflow-serverless/internal/platform/jsonx"
)

type accountDeletionRepositoryFake struct {
	fakeRepository
	candidates  []AccountDeletionCandidate
	plan        AccountDeletionPlan
	planCalls   int
	deleteCalls int
	deleteErr   error
}

func (repository *accountDeletionRepositoryFake) DueAccountDeletions(context.Context, time.Time) ([]AccountDeletionCandidate, error) {
	return repository.candidates, nil
}

func (repository *accountDeletionRepositoryFake) PlanAccountDeletion(_ context.Context, userID string) (AccountDeletionPlan, error) {
	repository.planCalls++
	plan := repository.plan
	plan.UserID = userID
	return plan, nil
}

func (repository *accountDeletionRepositoryFake) HardDeleteAccount(context.Context, string, time.Time,
	func(context.Context, string) error, func(context.Context, string) error) (bool, error) {
	repository.deleteCalls++
	return repository.deleteErr == nil, repository.deleteErr
}

type cognitoDeletionFake struct{ calls int }

func (deleter *cognitoDeletionFake) DeleteUser(context.Context, string) error {
	deleter.calls++
	return nil
}

func TestAccountDeletionDryRunOnlyLogsPlan(t *testing.T) {
	repository := &accountDeletionRepositoryFake{candidates: []AccountDeletionCandidate{{UserID: "user-1"}}, plan: AccountDeletionPlan{PersonalWalletIDs: []string{"wallet-1"}}}
	objects, cognito := &fakeObjectDeleter{}, &cognitoDeletionFake{}
	handler := NewHandler(NewServiceWithAccountDeletion(repository, objects, cognito), nil)
	if err := invokeAccountDeletionDefault(handler); err != nil {
		t.Fatal(err)
	}
	if repository.planCalls != 1 || repository.deleteCalls != 0 || len(objects.keys) != 0 || cognito.calls != 0 {
		t.Fatalf("dry-run calls: plans=%d deletes=%d S3=%v Cognito=%d", repository.planCalls, repository.deleteCalls, objects.keys, cognito.calls)
	}
}

func TestAccountDeletionEmergencySwitchKeepsExplicitExecutionDry(t *testing.T) {
	repository := &accountDeletionRepositoryFake{candidates: []AccountDeletionCandidate{{UserID: "user-1"}}}
	handler := NewHandler(NewServiceWithAccountDeletion(repository, &fakeObjectDeleter{}, &cognitoDeletionFake{}), nil)
	if err := invokeAccountDeletion(handler, false); err != nil {
		t.Fatal(err)
	}
	if repository.planCalls != 1 || repository.deleteCalls != 0 {
		t.Fatalf("disabled switch made destructive calls: plans=%d deletes=%d", repository.planCalls, repository.deleteCalls)
	}
}

func TestAccountDeletionContinuesAfterPerUserFailure(t *testing.T) {
	repository := &accountDeletionRepositoryFake{candidates: []AccountDeletionCandidate{{UserID: "user-1"}, {UserID: "user-2"}}, deleteErr: errors.New("external failure")}
	handler := NewHandlerWithConfig(NewServiceWithAccountDeletion(repository, &fakeObjectDeleter{}, &cognitoDeletionFake{}), nil, nil, true)
	if err := invokeAccountDeletion(handler, false); err != nil {
		t.Fatalf("handler should retry failed accounts on next run and continue: %v", err)
	}
	if repository.deleteCalls != 2 {
		t.Fatalf("hard-delete attempts=%d, want 2", repository.deleteCalls)
	}
}

func invokeAccountDeletion(handler *Handler, dryRun bool) error {
	detail, err := json.Marshal(map[string]any{"job": "account-hard-deletion", "dryRun": dryRun})
	if err != nil {
		return err
	}
	return handler.Handle(context.Background(), events.CloudWatchEvent{Detail: detail})
}

func invokeAccountDeletionDefault(handler *Handler) error {
	detail, err := json.Marshal(map[string]any{"job": "account-hard-deletion"})
	if err != nil {
		return err
	}
	return handler.Handle(context.Background(), events.CloudWatchEvent{Detail: detail})
}
