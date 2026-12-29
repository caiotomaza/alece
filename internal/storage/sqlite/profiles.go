package sqlite

import (
	"context"
	"database/sql"
	"time"

	"alece/internal/accounts"
	"alece/internal/identity"
)

type AccountsRepository struct {
	db *sql.DB
}

func NewAccountsRepository(db *sql.DB) *AccountsRepository {
	return &AccountsRepository{db: db}
}

func financialNow() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func financialAudit(
	ctx context.Context,
	tx *sql.Tx,
	actor, profile string,
	account any,
	action string,
) error {
	_, err := tx.ExecContext(ctx, `
        INSERT INTO financial_management_audit(
            actor_id, profile_id, account_id, action, recorded_at
        ) VALUES (?, ?, ?, ?, ?)
    `, actor, profile, account, action, financialNow())
	return err
}

func requireChanged(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return accounts.ErrUnavailable
	}
	return nil
}

func (r *AccountsRepository) CreateProfile(
	ctx context.Context,
	token string,
	input accounts.ProfileInput,
) (accounts.Profile, error) {
	var p accounts.Profile

	input, err := input.Normalize()
	if err != nil {
		return p, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return p, err
	}
	if actor.Role != identity.Admin {
		return p, identity.ErrForbidden
	}

	id, err := identity.RandomToken()
	if err != nil {
		return p, err
	}

	p = accounts.Profile{
		ID:        id,
		Name:      input.Name,
		Emoji:     input.Emoji,
		Timezone:  input.Timezone,
		CreatedAt: financialNow(),
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO profiles(id, name, emoji, timezone, created_at)
        VALUES (?, ?, ?, ?, ?)
    `, p.ID, p.Name, p.Emoji, p.Timezone, p.CreatedAt)

	if err != nil {
		return accounts.Profile{}, err
	}

	if err := financialAudit(ctx, tx, actor.ID,
		p.ID, nil, "profile_created"); err != nil {
		return accounts.Profile{}, err
	}

	if err := tx.Commit(); err != nil {
		return accounts.Profile{}, err
	}

	return p, nil
}

func (r *AccountsRepository) ListProfiles(
	ctx context.Context,
	token string,
	includeArchived bool,
) ([]accounts.Profile, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT p.id, p.name, COALESCE(p.emoji, ''), p.timezone,
            p.created_at, p.archived_at
        FROM profiles p
        LEFT JOIN profile_permissions pp
          ON pp.profile_id=p.id AND pp.user_id=?
        WHERE (?='admin' OR pp.can_view=1)
          AND (
              p.archived_at IS NULL
              OR (?=1 AND ?='admin')
          )
        ORDER BY p.name COLLATE NOCASE, p.id
    `, actor.ID, actor.Role, includeArchived, actor.Role)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]accounts.Profile, 0)

	for rows.Next() {
		var p accounts.Profile
		if err := rows.Scan(&p.ID, &p.Name, &p.Emoji,
			&p.Timezone, &p.CreatedAt, &p.ArchivedAt); err != nil {
			return nil, err
		}
		result = append(result, p)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows.Close()

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}

func (r *AccountsRepository) UpdateProfile(
	ctx context.Context,
	token, profileID string,
	input accounts.ProfileInput,
) error {
	input, err := input.Normalize()
	if err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return err
	}

	if err := authorize(ctx, tx, token,
		profileID, identity.Edit); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE profiles SET name=?, emoji=?, timezone=?
        WHERE id=? AND archived_at IS NULL
    `, input.Name, input.Emoji, input.Timezone, profileID)

	if err != nil {
		return err
	}
	if err := requireChanged(result); err != nil {
		return err
	}

	if err := financialAudit(ctx, tx, actor.ID,
		profileID, nil, "profile_updated"); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *AccountsRepository) ArchiveProfile(
	ctx context.Context,
	token, profileID string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return err
	}

	if err := authorize(ctx, tx, token,
		profileID, identity.Delete); err != nil {
		return err
	}

	var count int
	if err := tx.QueryRowContext(ctx, `
        SELECT count(*) FROM profiles
        WHERE archived_at IS NULL
    `).Scan(&count); err != nil {
		return err
	}

	if count <= 1 {
		return accounts.ErrLastProfile
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE profiles SET archived_at=?
        WHERE id=? AND archived_at IS NULL
    `, financialNow(), profileID)

	if err != nil {
		return err
	}
	if err := requireChanged(result); err != nil {
		return err
	}

	if err := financialAudit(ctx, tx, actor.ID,
		profileID, nil, "profile_archived"); err != nil {
		return err
	}

	return tx.Commit()
}
