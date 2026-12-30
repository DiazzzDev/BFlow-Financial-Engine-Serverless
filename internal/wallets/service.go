package wallets

import (
	"context"
	"fmt"
	"time"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
	"github.com/diazzzdev/bflow-serverless/internal/platform/timex"
)

// Repository is the public type used by this package.
type Repository interface {
	ListWallets(context.Context, string, Filter, paging.Request) (Page[Wallet], error)
	WalletDetail(context.Context, string, string) (Wallet, error)
	WalletMembers(context.Context, string, string) ([]Member, error)
	WalletInfo(context.Context, WalletInfoQuery) (WalletInfo, error)
}

// ActivityRepository is the public type used by this package.
type ActivityRepository interface {
	WalletExpenses(context.Context, string, string, paging.Request) (Page[Expense], error)
	WalletIncomes(context.Context, string, string, paging.Request) (Page[Income], error)
}

// UserResolver is the public type used by this package.
type UserResolver func(context.Context, string, authz.ReadOperation) (string, error)

// WalletMembershipChecker is the public type used by this package.
type WalletMembershipChecker func(context.Context, string, string) error

// Service is the public type used by this package.
type Service interface {
	ResolveUser(context.Context, string, authz.ReadOperation) (string, error)
	RequireWalletMember(context.Context, string, string) error
	ListWallets(context.Context, string, Filter, paging.Request) (Page[Wallet], error)
	WalletDetail(context.Context, string, string) (Wallet, error)
	WalletMembers(context.Context, string, string) ([]Member, error)
	WalletExpenses(context.Context, string, string, paging.Request) (Page[Expense], error)
	WalletIncomes(context.Context, string, string, paging.Request) (Page[Income], error)
	WalletInfo(context.Context, string, string) (WalletInfo, error)
}

type service struct {
	repository Repository
	activity   ActivityRepository
	resolve    UserResolver
	member     WalletMembershipChecker
}

// NewService constructs a new Service.
func NewService(repository Repository, activity ActivityRepository, resolve UserResolver, member WalletMembershipChecker) Service {
	return &service{repository: repository, activity: activity, resolve: resolve, member: member}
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

func (service *service) ListWallets(ctx context.Context, userID string, filter Filter, page paging.Request) (Page[Wallet], error) {
	return service.repository.ListWallets(ctx, userID, filter, page)
}

func (service *service) WalletDetail(ctx context.Context, userID, walletID string) (Wallet, error) {
	return service.repository.WalletDetail(ctx, userID, walletID)
}

func (service *service) WalletMembers(ctx context.Context, userID, walletID string) ([]Member, error) {
	return service.repository.WalletMembers(ctx, userID, walletID)
}

func (service *service) WalletExpenses(ctx context.Context, userID, walletID string, page paging.Request) (Page[Expense], error) {
	return service.activity.WalletExpenses(ctx, userID, walletID, page)
}

func (service *service) WalletIncomes(ctx context.Context, userID, walletID string, page paging.Request) (Page[Income], error) {
	return service.activity.WalletIncomes(ctx, userID, walletID, page)
}

func (service *service) WalletInfo(ctx context.Context, userID, walletID string) (WalletInfo, error) {
	location, err := timex.LoadBusinessLocation()
	if err != nil {
		return WalletInfo{}, &operationError{operation: "load business timezone", cause: err}
	}
	now := time.Now()
	today := now.In(location)
	firstDay, lastDay := timex.CalendarMonthRange(now, location)
	return service.repository.WalletInfo(ctx, WalletInfoQuery{
		UserID: userID, WalletID: walletID, FirstDay: firstDay, LastDay: lastDay, Today: today,
	})
}
