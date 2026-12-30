package wallets

import (
	"context"
	cryptorand "crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/diazzzdev/bflow-serverless/internal/platform/httpx"
	"github.com/diazzzdev/bflow-serverless/internal/platform/pg"
	"github.com/jackc/pgx/v5"
)

const searchCollaboratorsSQL = `
	SELECT u.id::text, COALESCE(u.name, ''), u.email, u.picture_url,
		CASE WHEN wu.user_id IS NOT NULL THEN 'ALREADY_MEMBER'
			WHEN wi.id IS NOT NULL THEN 'INVITATION_PENDING' ELSE 'INVITABLE' END
	FROM users u
	LEFT JOIN wallet_users wu ON wu.wallet_id=$1::uuid AND wu.user_id=u.id
	LEFT JOIN wallet_invitations wi ON wi.wallet_id=$1::uuid
		AND lower(wi.invited_email)=lower(u.email) AND wi.status='PENDING'
	WHERE u.status='ACTIVE' AND u.id<>$2::uuid
		AND ($3='' OR u.name ILIKE '%'||$3||'%' OR u.email ILIKE '%'||$3||'%')
	ORDER BY u.name, u.email LIMIT 8`

const walletMemberRoleSQL = `SELECT role::text FROM wallet_users
	WHERE wallet_id=$1::uuid AND user_id=$2::uuid`
const walletMemberEmailCountSQL = `SELECT count(*) FROM wallet_users
	WHERE wallet_id=$1::uuid
	AND lower((SELECT email FROM users WHERE id=user_id))=lower($2)`
const pendingInvitationCountSQL = `SELECT count(*) FROM wallet_invitations
	WHERE wallet_id=$1::uuid AND lower(invited_email)=lower($2)
	AND status='PENDING' AND expires_at>now()`

const createInvitationSQL = `
	INSERT INTO wallet_invitations
		(id,wallet_id,invited_by_user_id,invited_user_id,invited_email,status,token,created_at,expires_at)
	SELECT gen_random_uuid(),w.id,u.id,
		(SELECT id FROM users WHERE lower(email)=lower($3)),lower($3),'PENDING',
		$4,now(),now()+interval '7 days'
	FROM wallets w JOIN users u ON u.id=$2::uuid WHERE w.id=$1::uuid
	RETURNING id::text,token,expires_at::text`
const createInvitationNoticeSQL = `
	INSERT INTO notifications
		(id,user_id,type,title,message,reference_id,"read",created_at)
	SELECT gen_random_uuid(),i.invited_user_id,'WALLET_INVITATION',
		'Wallet invitation',u.name||' invited you to join '||w.name,i.id,false,now()
	FROM wallet_invitations i JOIN wallets w ON w.id=i.wallet_id
	JOIN users u ON u.id=i.invited_by_user_id
	WHERE i.id=$1::uuid AND i.invited_user_id IS NOT NULL`

const listInvitationsSQL = `
	SELECT i.id::text,i.wallet_id::text,w.name,i.invited_email,
		COALESCE(owner.name,''),owner.email,owner.picture_url,i.status,
		i.expires_at::text,i.created_at::text,i.responded_at::text,
		invited_user.id::text,invited_user.name
	FROM wallet_invitations i JOIN wallets w ON w.id=i.wallet_id
	JOIN users owner ON owner.id=i.invited_by_user_id
	JOIN users request_user ON request_user.id=$1::uuid
	LEFT JOIN users invited_user ON lower(invited_user.email)=lower(i.invited_email) `
const readInvitationSQL = `
	SELECT i.id::text,i.wallet_id::text,w.name,i.invited_email,
		COALESCE(owner.name,''),owner.email,owner.picture_url,i.status,
		i.expires_at::text,i.created_at::text,i.responded_at::text,COALESCE(invited_user.language,'ES')
	FROM wallet_invitations i JOIN wallets w ON w.id=i.wallet_id
	JOIN users owner ON owner.id=i.invited_by_user_id
	LEFT JOIN users invited_user ON invited_user.id=i.invited_user_id
	WHERE i.id=$1::uuid`
const invitationForUpdateSQL = `SELECT id::text,wallet_id::text,invited_email,status
	FROM wallet_invitations WHERE `
const activeUserEmailSQL = `SELECT email FROM users
	WHERE id=$1::uuid AND status='ACTIVE'`
const addWalletMemberSQL = `INSERT INTO wallet_users
	(id,wallet_id,user_id,role,created_at,is_default)
	VALUES(gen_random_uuid(),$1::uuid,$2::uuid,'MEMBER',now(),false)
	ON CONFLICT(wallet_id,user_id) DO NOTHING`
const updateInvitationStatusSQL = `UPDATE wallet_invitations
	SET status=$2,responded_at=now() WHERE id=$1::uuid`
const cancelInvitationSQL = `
	UPDATE wallet_invitations i SET status='CANCELED',responded_at=now()
	FROM wallet_users wu WHERE i.id=$1::uuid AND wu.wallet_id=i.wallet_id
	AND wu.user_id=$2::uuid AND wu.role='OWNER' AND i.status='PENDING'`

type invitationFieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (r *postgresWriteRepository) SearchCollaborators(ctx context.Context, uid, wid, q string) ([]Collaborator, error) {
	err := requireWalletOwnerForQuery(ctx, r.database, wid, uid)
	if err != nil {
		return nil, err
	}
	rows, err := r.database.Query(ctx, searchCollaboratorsSQL, wid, uid, strings.TrimSpace(q))
	if err != nil {
		return nil, fmt.Errorf("search wallet collaborators: %w", err)
	}
	defer rows.Close()

	out := []Collaborator{}
	for rows.Next() {
		var item Collaborator
		scanErr := rows.Scan(&item.ID, &item.Name, &item.Email, &item.PictureURL, &item.Status)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func requireWalletOwnerForQuery(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, wid, uid string) error {
	var role string
	err := q.QueryRow(ctx, walletMemberRoleSQL, wid, uid).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrWalletDenied
	}
	if err != nil {
		return err
	}
	if role != "OWNER" {
		return httpx.NewAPIError(403, "FORBIDDEN", "Only wallet owners can manage invitations.", nil)
	}
	return nil
}

func (r *postgresWriteRepository) Invite(ctx context.Context, uid, wid, email string) (out Invitation, err error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return out, httpx.ValidationFailure("invitedEmail: Invited email is required.", []invitationFieldError{{Field: "invitedEmail", Code: "NotBlank", Message: "Invited email is required."}})
	}
	token, tokenErr := newWalletInvitationToken()
	if tokenErr != nil {
		return out, tokenErr
	}
	err = pg.WithTx(ctx, r.beginner, func(tx pgx.Tx) error {
		ownerErr := requireWalletOwner(ctx, tx, wid, uid)
		if ownerErr != nil {
			return ownerErr
		}
		var count int
		countErr := tx.QueryRow(ctx, walletMemberEmailCountSQL, wid, email).Scan(&count)
		if countErr != nil {
			return countErr
		}
		if count > 0 {
			return httpx.NewAPIError(409, "CONFLICT", "User is already a wallet member.", nil)
		}
		countErr = tx.QueryRow(ctx, pendingInvitationCountSQL, wid, email).Scan(&count)
		if countErr != nil {
			return countErr
		}
		if count > 0 {
			return httpx.NewAPIError(409, "CONFLICT", "A pending invitation already exists.", nil)
		}
		scanErr := tx.QueryRow(ctx, createInvitationSQL, wid, uid, email, token).Scan(
			&out.ID, &out.Token, &out.ExpiresAt,
		)
		if scanErr != nil {
			return fmt.Errorf("create wallet invitation: %w", scanErr)
		}
		_, noticeErr := tx.Exec(ctx, createInvitationNoticeSQL, out.ID)
		if noticeErr != nil {
			return fmt.Errorf("create wallet invitation notice: %w", noticeErr)
		}
		return readInvitation(ctx, tx, out.ID, &out)
	})
	return
}

func newWalletInvitationToken() (string, error) {
	var uuidBytes [16]byte
	if _, err := cryptorand.Read(uuidBytes[:]); err != nil {
		return "", fmt.Errorf("generate wallet invitation token: %w", err)
	}
	uuidBytes[6] = uuidBytes[6]&0x0f | 0x40
	uuidBytes[8] = uuidBytes[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", uuidBytes[:4], uuidBytes[4:6], uuidBytes[6:8], uuidBytes[8:10], uuidBytes[10:]), nil
}

func (r *postgresWriteRepository) PendingInvitations(ctx context.Context, uid string) ([]Invitation, error) {
	return r.listInvitations(ctx, `WHERE lower(i.invited_email)=lower(request_user.email)
		AND i.status='PENDING' AND i.expires_at>now()`, uid)
}

func (r *postgresWriteRepository) SentInvitations(ctx context.Context, uid, wid string) ([]Invitation, error) {
	err := requireWalletOwnerForQuery(ctx, r.database, wid, uid)
	if err != nil {
		return nil, err
	}
	return r.listInvitations(ctx,
		`WHERE i.invited_by_user_id=$1::uuid AND i.wallet_id=$2::uuid`, uid, wid)
}

func (r *postgresWriteRepository) listInvitations(
	ctx context.Context,
	where string,
	args ...any,
) ([]Invitation, error) {
	query := listInvitationsSQL + where + ` ORDER BY i.created_at DESC`
	rows, err := r.database.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Invitation{}
	for rows.Next() {
		var item Invitation
		scanErr := rows.Scan(&item.ID, &item.WalletID, &item.WalletName, &item.InvitedEmail,
			&item.InvitedByName, &item.InvitedByEmail, &item.InvitedByPictureURL, &item.Status,
			&item.ExpiresAt, &item.CreatedAt, &item.RespondedAt, &item.InvitedUserID,
			&item.InvitedUserName)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func readInvitation(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id string, item *Invitation) error {
	return q.QueryRow(ctx, readInvitationSQL, id).Scan(&item.ID, &item.WalletID, &item.WalletName,
		&item.InvitedEmail, &item.InvitedByName, &item.InvitedByEmail, &item.InvitedByPictureURL,
		&item.Status, &item.ExpiresAt, &item.CreatedAt, &item.RespondedAt, &item.Language)
}

//nolint:gocognit // Invitation resolution keeps token, expiry, and membership checks in lock order.
func (r *postgresWriteRepository) RespondInvitation(
	ctx context.Context,
	uid, key, byID string,
	accept bool,
) (out Wallet, err error) {
	err = pg.WithTx(ctx, r.beginner, func(tx pgx.Tx) error {
		field := "token"
		if byID == "id" {
			field = "id"
		}
		var id, wid, email, status string
		query := invitationForUpdateSQL + field + `=$1 FOR UPDATE`
		err := tx.QueryRow(ctx, query, key).Scan(&id, &wid, &email, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Invitation not found.", err)
		}
		if err != nil {
			return err
		}
		if status != "PENDING" {
			return httpx.NewAPIError(409, "CONFLICT", "Invitation is no longer pending.", nil)
		}
		var userEmail string
		userErr := tx.QueryRow(ctx, activeUserEmailSQL, uid).Scan(&userEmail)
		if userErr != nil {
			return httpx.ErrUserNotFound
		}
		if !strings.EqualFold(userEmail, email) {
			return httpx.NewAPIError(403, "FORBIDDEN", "Invitation belongs to another email address.", nil)
		}
		next := "REJECTED"
		if accept {
			next = "ACCEPTED"
			_, memberErr := tx.Exec(ctx, addWalletMemberSQL, wid, uid)
			if memberErr != nil {
				return memberErr
			}
		}
		_, updateErr := tx.Exec(ctx, updateInvitationStatusSQL, id, next)
		if updateErr != nil {
			return updateErr
		}
		if accept {
			out, err = readWrittenWallet(ctx, tx, uid, wid)
		}
		return err
	})
	return
}

func (r *postgresWriteRepository) CancelInvitation(ctx context.Context, uid, id string) error {
	tag, err := r.database.Exec(ctx, cancelInvitationSQL, id, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NewAPIError(404, "RESOURCE_NOT_FOUND", "Invitation not found.", nil)
	}

	return nil
}
