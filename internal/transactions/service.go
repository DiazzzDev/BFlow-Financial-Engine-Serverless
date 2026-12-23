package transactions

import (
	"context"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
)

type UserResolver func(context.Context, string, authz.ReadOperation) (string, error)
type WalletMembershipChecker func(context.Context, string, string) error

type Service interface {
	ResolveUser(context.Context, string, authz.ReadOperation) (string, error)
	RequireWalletMember(context.Context, string, string) error
	List(context.Context, ListRequest) (Page, error)
}

type service struct {
	repository Repository
	resolve    UserResolver
	member     WalletMembershipChecker
}

func NewService(repository Repository, resolve UserResolver, member WalletMembershipChecker) Service {
	return &service{repository: repository, resolve: resolve, member: member}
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

func (service *service) List(ctx context.Context, request ListRequest) (Page, error) {
	return service.repository.List(ctx, request)
}
