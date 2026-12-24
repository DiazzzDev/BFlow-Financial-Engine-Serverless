package transactions

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/idempotency"
	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/jackc/pgx/v5"
)

func checkMembership(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, walletID, userID string) error {
	var member bool
	if err := queryer.QueryRow(ctx, membershipSQL, walletID, userID).Scan(&member); err != nil {
		return fmt.Errorf("check wallet membership: %w", err)
	}
	if !member {
		return httpx.ErrWalletAccessDenied
	}
	return nil
}

func lockWallet(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, walletID string, missing error) error {
	var lockedID string
	err := queryer.QueryRow(ctx, walletLockSQL, walletID).Scan(&lockedID)
	if err == pgx.ErrNoRows {
		return missing
	}
	if err != nil {
		return fmt.Errorf("lock transaction wallet: %w", err)
	}
	return nil
}

func lockPair(ctx context.Context, tx pgx.Tx, oldID, newID string) error {
	if oldID == newID {
		return lockWallet(ctx, tx, oldID, ErrWalletNotFound)
	}
	first, second := oldID, newID
	if javaUUIDGreater(first, second) {
		first, second = second, first
	}
	if err := lockWallet(ctx, tx, first, ErrWalletNotFound); err != nil {
		if first == oldID {
			return fmt.Errorf("origin wallet lock: %w", err)
		}
		return fmt.Errorf("target wallet lock: %w", err)
	}
	if err := lockWallet(ctx, tx, second, ErrWalletNotFound); err != nil {
		if second == oldID {
			return fmt.Errorf("origin wallet lock: %w", err)
		}
		return fmt.Errorf("target wallet lock: %w", err)
	}
	return nil
}

func javaUUIDGreater(left, right string) bool {
	left = strings.ReplaceAll(left, "-", "")
	right = strings.ReplaceAll(right, "-", "")
	leftBytes, leftErr := hexUUID(left)
	rightBytes, rightErr := hexUUID(right)
	if leftErr != nil || rightErr != nil {
		return left > right
	}
	leftMost := int64(binary.BigEndian.Uint64(leftBytes[:8]))
	rightMost := int64(binary.BigEndian.Uint64(rightBytes[:8]))
	if leftMost != rightMost {
		return leftMost > rightMost
	}
	return int64(binary.BigEndian.Uint64(leftBytes[8:])) > int64(binary.BigEndian.Uint64(rightBytes[8:]))
}

func hexUUID(value string) ([]byte, error) {
	if len(value) != 32 {
		return nil, fmt.Errorf("invalid uuid")
	}
	return hex.DecodeString(value)
}

func adjustWallet(ctx context.Context, tx idempotency.Transaction, walletID, amount string) error {
	if _, err := tx.Exec(ctx, adjustWalletBalanceSQL, walletID, amount); err != nil {
		return fmt.Errorf("adjust wallet balance: %w", err)
	}
	return nil
}
