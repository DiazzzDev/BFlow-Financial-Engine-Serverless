package budgets

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// WriteRepository is the public type used by this package.
type WriteRepository interface {
	ResolveActiveUser(context.Context, string) (string, error)
	CreateBudget(context.Context, string, BudgetWriteInput) (Row, error)
	UpdateBudget(context.Context, string, string, BudgetWriteInput) (Row, error)
	DeleteBudget(context.Context, string, string) error
	RecordAudit(context.Context, string, string, string, int) error
}

// WriteService is the public type used by this package.
type WriteService interface {
	ResolveUser(context.Context, string) (string, error)
	Create(context.Context, string, BudgetWriteInput) (Budget, error)
	Update(context.Context, string, string, BudgetWriteInput) (Budget, error)
	Delete(context.Context, string, string) error
	RecordAudit(context.Context, string, string, string, int) error
}

type writeService struct{ repository WriteRepository }

// NewWriteService constructs a new WriteService.
func NewWriteService(repository WriteRepository) WriteService {
	return &writeService{repository: repository}
}

func (service *writeService) ResolveUser(ctx context.Context, subject string) (string, error) {
	return service.repository.ResolveActiveUser(ctx, subject)
}

func (service *writeService) Create(ctx context.Context, userID string, input BudgetWriteInput) (Budget, error) {
	if err := validateBudgetWrite(input, true); err != nil {
		return Budget{}, err
	}
	row, err := service.repository.CreateBudget(ctx, userID, input)
	if err != nil {
		return Budget{}, err
	}
	item, err := calculateBudget(row)
	item.CategoryName = nil
	return item, err
}

func (service *writeService) Update(ctx context.Context, userID, budgetID string, input BudgetWriteInput) (Budget, error) {
	row, err := service.repository.UpdateBudget(ctx, userID, budgetID, input)
	if err != nil {
		return Budget{}, err
	}
	item, err := calculateBudget(row)
	item.CategoryName = nil
	return item, err
}

func (service *writeService) Delete(ctx context.Context, userID, budgetID string) error {
	return service.repository.DeleteBudget(ctx, userID, budgetID)
}

func (service *writeService) RecordAudit(ctx context.Context, userID, method, path string, status int) error {
	return service.repository.RecordAudit(ctx, userID, method, path, status)
}

//nolint:gocognit,gocyclo // Validation order and create/update differences are part of the API contract.
func validateBudgetWrite(input BudgetWriteInput, create bool) error {
	amount, ok := new(big.Rat).SetString(string(input.Amount))
	if !ok || amount.Cmp(big.NewRat(1, 1)) < 0 {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget amount must be at least 1.", nil)
	}
	start, err := time.Parse("2006-01-02", input.StartDate)
	if err != nil {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget start date is invalid.", err)
	}
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return fmt.Errorf("load budget business timezone: %w", err)
	}
	if start.After(time.Now().In(location)) {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget start date cannot be in the future.", nil)
	}
	if input.Scope != "WALLET" && input.Scope != "WALLET_CATEGORY" && input.Scope != "CATEGORY_GLOBAL" {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget scope is not supported.", nil)
	}
	if input.Period != "DAILY" && input.Period != "WEEKLY" && input.Period != "MONTHLY" && input.Period != "YEARLY" {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget period is not supported.", nil)
	}
	if input.ThresholdWarning < 1 || input.ThresholdWarning > 99 || input.ThresholdCritical < 1 || input.ThresholdCritical > 99 || input.ThresholdWarning >= input.ThresholdCritical {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Warning threshold must be lower than critical threshold.", nil)
	}
	if input.Currency == "" {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget currency is required.", nil)
	}
	if input.Currency != "USD" && input.Currency != "EUR" && input.Currency != "MXN" {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget currency is invalid.", nil)
	}
	if create && ((input.Scope == "WALLET" && (input.WalletID == nil || input.CategoryID != nil)) ||
		(input.Scope == "WALLET_CATEGORY" && (input.WalletID == nil || input.CategoryID == nil)) ||
		(input.Scope == "CATEGORY_GLOBAL" && (input.WalletID != nil || input.CategoryID == nil))) {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Budget scope does not match wallet and category fields.", nil)
	}
	if input.Scope != "CATEGORY_GLOBAL" && input.WalletID == nil {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Wallet is required for this budget scope.", nil)
	}
	if input.Scope == "CATEGORY_GLOBAL" && input.CategoryID == nil {
		return httpx.NewAPIError(400, "BAD_REQUEST", "Category is required for this budget scope.", nil)
	}
	if !create && input.Scope == "WALLET" && input.CategoryID != nil {
		return fmt.Errorf("wallet budget cannot have a category")
	}
	return nil
}
