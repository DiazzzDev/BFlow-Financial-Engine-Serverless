package budgets

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// UserResolver is the public type used by this package.
type UserResolver func(context.Context, string, authz.ReadOperation) (string, error)

// WalletMembershipChecker is the public type used by this package.
type WalletMembershipChecker func(context.Context, string, string) error

// Service is the public type used by this package.
type Service interface {
	ResolveUser(context.Context, string, authz.ReadOperation) (string, error)
	RequireWalletMember(context.Context, string, string) error
	RequireBudgetOwner(context.Context, string, string) error
	List(context.Context, string, Filter, paging.Request) (Page, error)
	WalletBudgets(context.Context, string, string) ([]Budget, error)
	BudgetStatus(context.Context, string, string) (Budget, error)
	BudgetDetail(context.Context, string, string) (Detail, error)
	BudgetSummary(context.Context, string, string) (Summary, error)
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

func (service *service) RequireBudgetOwner(ctx context.Context, userID, budgetID string) error {
	if err := service.repository.RequireBudgetOwner(ctx, budgetID, userID); err != nil {
		return fmt.Errorf("check budget ownership: %w", err)
	}
	return nil
}

func (service *service) List(ctx context.Context, userID string, filter Filter, page paging.Request) (Page, error) {
	rows, total, err := service.repository.List(ctx, userID, filter, page)
	if err != nil {
		return Page{}, err
	}
	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, budgetMetadata(row))
	}
	return Page{Items: items, Total: total}, nil
}

func (service *service) WalletBudgets(ctx context.Context, userID, walletID string) ([]Budget, error) {
	rows, err := service.repository.WalletBudgets(ctx, userID, walletID)
	if err != nil {
		return nil, err
	}
	items := make([]Budget, 0, len(rows))
	for _, row := range rows {
		item, err := calculateBudget(row)
		if err != nil {
			return nil, &calculationError{operation: "calculate wallet budget", cause: err}
		}
		items = append(items, item)
	}
	return items, nil
}

func (service *service) BudgetStatus(ctx context.Context, userID, budgetID string) (Budget, error) {
	row, err := service.repository.Budget(ctx, budgetID, userID)
	if err != nil {
		return Budget{}, err
	}
	item, err := calculateBudget(row)
	if err != nil {
		return Budget{}, &calculationError{operation: "calculate owned budget", cause: err}
	}
	return item, nil
}

func (service *service) BudgetDetail(ctx context.Context, userID, budgetID string) (Detail, error) {
	row, err := service.repository.Budget(ctx, budgetID, userID)
	if err != nil {
		return Detail{}, err
	}
	base, err := calculateBudget(row)
	if err != nil {
		return Detail{}, &calculationError{operation: "calculate owned budget", cause: err}
	}
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return Detail{}, &calculationError{operation: "load business timezone", cause: err}
	}
	current := service.now().In(location)
	today := time.Date(current.Year(), current.Month(), current.Day(), 0, 0, 0, 0, location)
	start, err := time.ParseInLocation("2006-01-02", row.StartDate, location)
	if err != nil {
		return Detail{}, &calculationError{operation: "parse budget start date", cause: err}
	}
	window, err := periodWindow(today, start, row.Period)
	if err != nil {
		return Detail{}, &calculationError{operation: "calculate budget period", cause: err}
	}
	activity, err := service.repository.Activity(ctx, userID, row, start, window.RangeEnd)
	if err != nil {
		return Detail{}, err
	}
	detail, err := buildDetail(DetailRequest{Row: row, Base: base, Activity: activity, Today: today})
	if err != nil {
		return Detail{}, &calculationError{operation: "calculate budget detail", cause: err}
	}
	return detail, nil
}

func (service *service) BudgetSummary(ctx context.Context, userID, walletID string) (Summary, error) {
	rows, err := service.repository.WalletBudgets(ctx, userID, walletID)
	if err != nil {
		return Summary{}, err
	}
	summary := Summary{TotalBudget: "0", TotalSpent: "0", TotalRemaining: "0"}
	totalBudget := new(big.Rat)
	totalSpent := new(big.Rat)
	var highest *Budget
	for _, row := range rows {
		item, err := calculateBudget(row)
		if err != nil {
			return Summary{}, &calculationError{operation: "calculate budget summary row", cause: err}
		}
		summary.Total++
		switch item.Status {
		case "OK":
			summary.OK++
		case "WARNING":
			summary.Warning++
		case "CRITICAL":
			summary.Critical++
		case "EXCEEDED":
			summary.Exceeded++
		}
		if err := addDecimal(totalBudget, item.BudgetLimit); err != nil {
			return Summary{}, &calculationError{operation: "sum wallet budget limits", cause: err}
		}
		if err := addDecimal(totalSpent, item.Spent); err != nil {
			return Summary{}, &calculationError{operation: "sum wallet budget spend", cause: err}
		}
		if highest == nil || item.Percentage > highest.Percentage {
			copy := item
			highest = &copy
		}
	}
	summary.TotalBudget = moneyDecimal(totalBudget.FloatString(2))
	summary.TotalSpent = moneyDecimal(totalSpent.FloatString(2))
	summary.TotalRemaining = moneyDecimal(new(big.Rat).Sub(totalBudget, totalSpent).FloatString(2))
	summary.HighestUsage = highest
	return summary, nil
}

func addDecimal(total *big.Rat, value money.Decimal) error {
	amount, ok := new(big.Rat).SetString(string(value))
	if !ok {
		return fmt.Errorf("invalid decimal amount %q", value)
	}
	total.Add(total, amount)
	return nil
}

func moneyDecimal(value string) money.Decimal { return money.Decimal(value) }
