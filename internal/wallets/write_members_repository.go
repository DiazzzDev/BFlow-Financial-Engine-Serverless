package wallets

import (
	"context"
	"errors"
	"fmt"

	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

//nolint:gocognit // Removal and self-leave share transactional membership and ownership rules.
func (repository *postgresWriteRepository) RemoveMember(ctx context.Context, userID, walletID, memberID string, leave bool) error {
	return pg.WithTx(ctx, repository.beginner, func(tx pgx.Tx) error {
		target := memberID
		if leave {
			target = userID
		} else {
			role, err := walletRole(ctx, tx, walletID, userID)
			if err != nil {
				return err
			}
			if role != "OWNER" {
				return ErrWalletOwnerAction
			}
		}
		var role string
		err := tx.QueryRow(ctx, `SELECT role::text FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid`, walletID, target).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			if leave {
				return ErrWalletNotMember
			}
			return ErrWalletMemberNotFound
		}
		if err != nil {
			return fmt.Errorf("load wallet member: %w", err)
		}
		if role == "OWNER" {
			if leave {
				return ErrWalletOwnerCannotLeave
			}
			return ErrWalletOwnerCannotBeRemoved
		}
		if _, err := tx.Exec(ctx, `DELETE FROM wallet_users WHERE wallet_id=$1::uuid AND user_id=$2::uuid`, walletID, target); err != nil {
			return fmt.Errorf("remove wallet member: %w", err)
		}
		return nil
	})
}
