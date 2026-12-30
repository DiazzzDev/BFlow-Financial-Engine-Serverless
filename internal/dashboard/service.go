package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

// UserResolver is the public type used by this package.
type UserResolver func(context.Context, string, authz.ReadOperation) (string, error)

// WalletMembershipChecker is the public type used by this package.
type WalletMembershipChecker func(context.Context, string, string) error

// Service is the public type used by this package.
type Service interface {
	ResolveUser(context.Context, string, authz.ReadOperation) (string, error)
	RequireWalletMember(context.Context, string, string) error
	Balance(context.Context, string, *string) (Balance, error)
	Averages(context.Context, string) (Averages, error)
	RecentActivity(context.Context, string, RecentFilter) ([]RecentActivity, error)
	BudgetsHealth(context.Context, string) ([]BudgetHealth, error)
}

type service struct {
	repository Repository
	resolve    UserResolver
	member     WalletMembershipChecker
	now        func() time.Time
}

// NewService constructs a new Service.
func NewService(repository Repository, resolve UserResolver, member WalletMembershipChecker) Service {
	return &service{repository: repository, resolve: resolve, member: member, now: time.Now}
}

func newService(repository Repository, resolve UserResolver, member WalletMembershipChecker, now func() time.Time) *service {
	return &service{repository: repository, resolve: resolve, member: member, now: now}
}

func (service *service) ResolveUser(ctx context.Context, subject string, operation authz.ReadOperation) (string, error) {
	userID, err := service.resolve(ctx, subject, operation)
	if err != nil {
		return "", fmt.Errorf("resolve read authorization: %w", err)
	}
	return userID, nil
}

func (service *service) RequireWalletMember(ctx context.Context, userID, walletID string) error {
	if err := service.member(ctx, userID, walletID); err != nil {
		return fmt.Errorf("check wallet membership: %w", err)
	}
	return nil
}

func (service *service) Balance(ctx context.Context, userID string, walletID *string) (Balance, error) {
	period, err := currentMonthRange(service.now())
	if err != nil {
		return Balance{}, &calculationError{operation: "resolve dashboard business date", cause: err}
	}
	totals, err := service.repository.BalanceTotals(ctx, userID, walletID, period)
	if err != nil {
		return Balance{}, err
	}
	result, err := buildBalance(totals, walletID)
	if err != nil {
		return Balance{}, &calculationError{operation: "calculate dashboard balance", cause: err}
	}
	return result, nil
}

func (service *service) Averages(ctx context.Context, userID string) (Averages, error) {
	ranges, monthsElapsed, err := averageRanges(service.now())
	if err != nil {
		return Averages{}, &calculationError{operation: "resolve dashboard business date", cause: err}
	}
	totals, err := service.repository.AverageTotals(ctx, userID, ranges)
	if err != nil {
		return Averages{}, err
	}
	result, err := buildAverages(totals, monthsElapsed)
	if err != nil {
		return Averages{}, &calculationError{operation: "calculate dashboard averages", cause: err}
	}
	return result, nil
}

func (service *service) RecentActivity(ctx context.Context, userID string, filter RecentFilter) ([]RecentActivity, error) {
	return service.repository.RecentActivity(ctx, userID, filter)
}

func (service *service) BudgetsHealth(ctx context.Context, userID string) ([]BudgetHealth, error) {
	rows, err := service.repository.BudgetHealthRows(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]BudgetHealth, 0, len(rows))
	for _, row := range rows {
		item, err := calculateBudget(row)
		if err != nil {
			return nil, &calculationError{operation: "calculate dashboard budget health", cause: err}
		}
		item.DisplayName = displayBudgetName(row)
		items = append(items, item)
	}
	sortBudgetHealth(items)
	if len(items) > 3 {
		items = items[:3]
	}
	return items, nil
}
