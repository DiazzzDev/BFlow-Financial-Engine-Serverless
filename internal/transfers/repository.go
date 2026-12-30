package transfers

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/authz"
	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/money"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type database interface {
	pg.Queryer
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type postgresRepository struct {
	database database
	beginner pg.Beginner
}

// NewRepository constructs a new Repository.
func NewRepository(database database, beginner pg.Beginner) Repository {
	return &postgresRepository{database: database, beginner: beginner}
}

func (repository *postgresRepository) ResolveActiveUser(ctx context.Context, subject string) (string, error) {
	var userID, status string
	err := repository.database.QueryRow(ctx, resolveUserSQL, subject).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", authz.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve transfer writer: %w", err)
	}
	if status != "ACTIVE" {
		return "", authz.ErrAccountNotActive
	}
	return userID, nil
}

func (repository *postgresRepository) Create(ctx context.Context, userID string, input TransferInput) (TransferResponse, error) {
	var response TransferResponse
	err := pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		var createErr error
		response, createErr = repository.create(ctx, tx, userID, input)
		return createErr
	})
	return response, err
}

func (repository *postgresRepository) CreateInTransaction(ctx context.Context, tx idempotency.Transaction, userID string, input TransferInput) (TransferResponse, error) {
	return repository.create(ctx, tx, userID, input)
}

func (repository *postgresRepository) create(ctx context.Context, tx idempotency.Transaction, userID string, input TransferInput) (TransferResponse, error) {
	if err := requireMembership(ctx, tx, input.FromWalletID, userID); err != nil {
		return TransferResponse{}, err
	}
	if err := requireMembership(ctx, tx, input.ToWalletID, userID); err != nil {
		return TransferResponse{}, err
	}
	from, to, err := lockTransferWallets(ctx, tx, input.FromWalletID, input.ToWalletID)
	if err != nil {
		return TransferResponse{}, err
	}
	if from.ID == to.ID {
		return TransferResponse{}, ErrTransferSameWallet
	}
	if from.Currency != to.Currency {
		return TransferResponse{}, ErrCurrencyMismatch
	}
	if compareDecimal(from.Balance, input.Amount) < 0 {
		return TransferResponse{}, ErrInsufficientBalance
	}
	return repository.saveTransfer(ctx, tx, userID, input, from, to)
}

func requireMembership(ctx context.Context, tx idempotency.Transaction, walletID, userID string) error {
	var member bool
	if err := tx.QueryRow(ctx, walletMembershipSQL, walletID, userID).Scan(&member); err != nil {
		return fmt.Errorf("check transfer wallet membership: %w", err)
	}
	if !member {
		return ErrTransferWalletDenied
	}
	return nil
}

func lockTransferWallets(ctx context.Context, tx idempotency.Transaction, fromID, toID string) (wallet, wallet, error) {
	firstID, secondID := fromID, toID
	if javaUUIDLess(secondID, firstID) {
		firstID, secondID = secondID, firstID
	}
	first, err := lockWallet(ctx, tx, firstID, walletErrorFor(firstID, fromID, toID))
	if err != nil {
		return wallet{}, wallet{}, err
	}
	if firstID == secondID {
		return first, first, nil
	}
	second, err := lockWallet(ctx, tx, secondID, walletErrorFor(secondID, fromID, toID))
	if err != nil {
		return wallet{}, wallet{}, err
	}
	if first.ID == fromID {
		return first, second, nil
	}
	return second, first, nil
}

func lockWallet(ctx context.Context, tx idempotency.Transaction, id string, missing error) (wallet, error) {
	var item wallet
	err := tx.QueryRow(ctx, lockWalletSQL, id).Scan(&item.ID, &item.Name, &item.Currency, &item.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet{}, missing
	}
	if err != nil {
		return wallet{}, fmt.Errorf("lock transfer wallet: %w", err)
	}
	return item, nil
}

func walletErrorFor(id, fromID, toID string) error {
	if id == fromID {
		return ErrOriginWalletNotFound
	}
	return ErrTargetWalletNotFound
}

func (repository *postgresRepository) saveTransfer(ctx context.Context, tx idempotency.Transaction, userID string, input TransferInput, from, to wallet) (TransferResponse, error) {
	if err := adjustBalance(ctx, tx, from.ID, "-"+input.Amount); err != nil {
		return TransferResponse{}, err
	}
	if err := adjustBalance(ctx, tx, to.ID, input.Amount); err != nil {
		return TransferResponse{}, err
	}
	var id string
	if err := tx.QueryRow(ctx, insertTransferSQL, from.ID, to.ID, input.Amount, input.Description, userID).Scan(&id); err != nil {
		return TransferResponse{}, fmt.Errorf("insert transfer row: %w", err)
	}
	return TransferResponse{ID: id, FromWalletID: from.ID, FromWalletName: from.Name, ToWalletID: to.ID,
		ToWalletName: to.Name, Amount: money.Decimal(input.Amount), Description: input.Description, Status: "COMPLETED"}, nil
}

func adjustBalance(ctx context.Context, tx idempotency.Transaction, walletID, amount string) error {
	if _, err := tx.Exec(ctx, changeBalanceSQL, walletID, amount); err != nil {
		return fmt.Errorf("adjust transfer wallet balance: %w", err)
	}
	return nil
}
