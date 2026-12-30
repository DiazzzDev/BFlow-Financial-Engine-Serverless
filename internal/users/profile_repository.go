package users

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const selectUserProfileSQL = `SELECT id::text,email,name,picture_url,status,language FROM users WHERE cognito_sub=$1`
const selectUserRolesSQL = `SELECT role FROM user_roles WHERE user_id=$1::uuid ORDER BY role`
const updateUserProfileSQL = `UPDATE users SET email=COALESCE($2,email),
	name=CASE WHEN $3::text IS NULL THEN name ELSE $3 END,
	name_source=CASE WHEN $3::text IS NULL THEN name_source ELSE 'USER' END,
	language=COALESCE($4,language),updated_at=now() WHERE id=$1::uuid AND status='ACTIVE' RETURNING id`

// Profile performs the corresponding operation for this package.
func (repository *PostgresRepository) Profile(ctx context.Context, subject string, requireActive bool) (Profile, error) {
	var result Profile
	var name, pictureURL *string
	err := repository.db.QueryRow(ctx, selectUserProfileSQL, subject).
		Scan(&result.ID, &result.Email, &name, &pictureURL, &result.Status, &result.Language)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrUserNotFound
	}
	if err != nil {
		return Profile{}, err
	}
	if requireActive && result.Status != "ACTIVE" {
		return Profile{}, ErrAccountNotActive
	}
	result.Name, result.PictureURL = name, pictureURL
	result.Roles, err = repository.userRoles(ctx, result.ID)
	return result, err
}

// UpdateProfile performs the corresponding operation for this package.
func (repository *PostgresRepository) UpdateProfile(ctx context.Context, subject string, patch ProfilePatch) (Profile, error) {
	current, err := repository.Profile(ctx, subject, true)
	if err != nil {
		return Profile{}, err
	}
	var updatedID string
	err = repository.db.QueryRow(ctx, updateUserProfileSQL, current.ID,
		patch.Email, patch.Name, patch.Language).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrAccountNotActive
	}
	if isUniqueViolation(err) {
		return Profile{}, ErrEmailTaken
	}
	if err != nil {
		return Profile{}, err
	}
	return repository.Profile(ctx, subject, true)
}

func (repository *PostgresRepository) userRoles(ctx context.Context, userID string) ([]string, error) {
	rows, err := repository.db.Query(ctx, selectUserRolesSQL, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := make([]string, 0)
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func isUniqueViolation(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && postgresError.Code == "23505"
}
