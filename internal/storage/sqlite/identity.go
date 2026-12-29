package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"alece/internal/identity"
)

type IdentityRepository struct {
	db        *sql.DB
	dummyHash string
	hashGate  chan struct{}
}

func NewIdentityRepository(db *sql.DB) (*IdentityRepository, error) {
	secret, err := identity.RandomToken()
	if err != nil {
		return nil, err
	}

	dummy, err := identity.HashPassword(secret)
	if err != nil {
		return nil, err
	}

	return &IdentityRepository{
		db:        db,
		dummyHash: dummy,
		hashGate:  make(chan struct{}, 1),
	}, nil
}

func (r *IdentityRepository) acquire(ctx context.Context) error {
	select {
	case r.hashGate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *IdentityRepository) release() {
	<-r.hashGate
}

func (r *IdentityRepository) Bootstrap(
	ctx context.Context,
	input identity.Registration,
) (identity.User, error) {
	return r.create(ctx, "", input, identity.Admin, true)
}

func (r *IdentityRepository) CreateUser(
	ctx context.Context,
	session string,
	input identity.Registration,
	role identity.Role,
) (identity.User, error) {
	return r.create(ctx, session, input, role, false)
}

func (r *IdentityRepository) create(
	ctx context.Context,
	session string,
	input identity.Registration,
	role identity.Role,
	bootstrap bool,
) (identity.User, error) {
	var empty identity.User

	if role != identity.Admin && role != identity.Common {
		return empty, identity.ErrInvalidInput
	}

	if !bootstrap {
		actor, err := r.Authenticate(ctx, session)
		if err != nil {
			return empty, err
		}
		if actor.Role != identity.Admin {
			return empty, identity.ErrForbidden
		}
	}

	input, err := input.Normalize()
	if err != nil {
		return empty, err
	}

	if err := r.acquire(ctx); err != nil {
		return empty, err
	}
	hash, err := identity.HashPassword(input.Password)
	r.release()

	if err != nil {
		return empty, err
	}

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339Nano)

	if bootstrap {
		result, err := tx.ExecContext(ctx, `
            INSERT INTO installation_state(id, initialized_at)
            SELECT 1, ?
            WHERE NOT EXISTS (SELECT 1 FROM users)
            AND NOT EXISTS (SELECT 1 FROM installation_state)
        `, now)

		if err != nil {
			return empty, err
		}

		count, err := result.RowsAffected()
		if err != nil {
			return empty, err
		}
		if count != 1 {
			return empty, identity.ErrInitialized
		}
	} else {
		actor, err := authenticate(ctx, tx, session)
		if err != nil {
			return empty, err
		}
		if actor.Role != identity.Admin {
			return empty, identity.ErrForbidden
		}
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO users (
            id, display_name, username, email,
            password_hash, role, created_at
        ) VALUES (?, ?, ?, ?, ?, ?, ?)
    `, id, input.DisplayName, input.Username,
		input.Email, hash, string(role), now)

	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return identity.User{
		ID:          id,
		DisplayName: input.DisplayName,
		Username:    input.Username,
		Email:       input.Email,
		Role:        role,
	}, nil
}

func (r *IdentityRepository) Login(
	ctx context.Context,
	identifier, password string,
) (string, error) {
	return r.LoginRemember(ctx, identifier, password, false)
}

func (r *IdentityRepository) LoginRemember(
	ctx context.Context,
	identifier, password string,
	remember bool,
) (string, error) {
	identifier = strings.ToLower(strings.TrimSpace(identifier))

	if identifier == "" || len(identifier) > 254 {
		return "", identity.ErrInvalidCredentials
	}

	if err := r.acquire(ctx); err != nil {
		return "", err
	}
	defer r.release()

	now := time.Now().UTC()
	timestamp := now.Unix()

	// Phase 1: short read-only lookup so Argon2id never holds a SQLite write lock.
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}

	var id, hash string
	var version int64

	err = rtx.QueryRowContext(ctx, `
        SELECT id, password_hash, credential_version
        FROM users
        WHERE (username=? OR email=?)
          AND disabled_at IS NULL
    `, identifier, identifier).Scan(&id, &hash, &version)

	missing := errors.Is(err, sql.ErrNoRows)

	if err != nil && !missing {
		_ = rtx.Rollback()
		return "", err
	}

	subject := attemptSubject(identifier)

	if missing {
		hash = r.dummyHash
	} else {
		subject = attemptSubject(id)
	}

	if err := checkAttempts(
		ctx, rtx, "login", subject, timestamp,
	); err != nil {
		_ = rtx.Rollback()
		if errors.Is(err, identity.ErrRateLimited) {
			return "", identity.ErrInvalidCredentials
		}
		return "", err
	}
	_ = rtx.Rollback()

	// Phase 2: CPU/memory-intensive Argon2id verification outside any SQLite transaction.
	valid := identity.VerifyPassword(password, hash)

	// Phase 3: short write transaction to record failure or persist the new session.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	if err := pruneAttempts(ctx, tx, timestamp); err != nil {
		return "", err
	}

	if err := checkAttempts(
		ctx, tx, "login", subject, timestamp,
	); err != nil {
		if errors.Is(err, identity.ErrRateLimited) {
			return "", identity.ErrInvalidCredentials
		}
		return "", err
	}

	if missing || !valid {
		if err := recordFailure(
			ctx, tx, "login", subject, timestamp,
		); err != nil {
			return "", err
		}

		if err := tx.Commit(); err != nil {
			return "", err
		}

		return "", identity.ErrInvalidCredentials
	}

	// Re-verify account is still active and credentials did not rotate while verifying.
	var currentVersion int64
	if err := tx.QueryRowContext(ctx, `
        SELECT credential_version FROM users
        WHERE id=? AND disabled_at IS NULL
    `, id).Scan(&currentVersion); err != nil || currentVersion != version {
		return "", identity.ErrInvalidCredentials
	}

	token, err := identity.RandomToken()
	if err != nil {
		return "", err
	}

	expiresAt := now.Add(24 * time.Hour).Unix()
	if remember {
		expiresAt = now.AddDate(100, 0, 0).Unix()
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO sessions(
            token_hash, user_id, credential_version,
            created_at, expires_at
        ) VALUES (?, ?, ?, ?, ?)
    `, identity.TokenHash(token), id, version,
		timestamp, expiresAt)

	if err != nil {
		return "", err
	}

	if _, err := tx.ExecContext(ctx, `
        DELETE FROM sessions WHERE expires_at<=?
    `, timestamp); err != nil {
		return "", err
	}

	if err := clearAttempts(
		ctx, tx, "login", subject,
	); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}

	return token, nil
}

// IsPersistentSession reports whether the given session token was created with "remember me".
func (r *IdentityRepository) IsPersistentSession(ctx context.Context, token string) bool {
	if token == "" {
		return false
	}
	var expiresAt int64
	err := r.db.QueryRowContext(
		ctx,
		`SELECT expires_at FROM sessions WHERE token_hash = ?`,
		identity.TokenHash(token),
	).Scan(&expiresAt)
	if err != nil {
		return false
	}
	return expiresAt > time.Now().UTC().AddDate(1, 0, 0).Unix()
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func authenticate(
	ctx context.Context,
	q queryer,
	token string,
) (identity.User, error) {
	var user identity.User

	if len(token) != 43 {
		return user, identity.ErrInvalidCredentials
	}

	err := q.QueryRowContext(ctx, `
        SELECT u.id, u.display_name, u.username, u.email, u.role,
               COALESCE(u.avatar_path, ''), COALESCE(u.avatar_updated_at, '')
        FROM sessions s
        JOIN users u ON u.id = s.user_id
        WHERE s.token_hash = ?
          AND s.expires_at > ?
          AND s.blocked_at IS NULL
          AND s.credential_version = u.credential_version
          AND u.disabled_at IS NULL
    `, identity.TokenHash(token), time.Now().Unix()).
		Scan(&user.ID, &user.DisplayName,
			&user.Username, &user.Email, &user.Role,
			&user.AvatarPath, &user.AvatarUpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrInvalidCredentials
	}

	return user, err
}

func (r *IdentityRepository) Authenticate(
	ctx context.Context,
	token string,
) (identity.User, error) {
	return authenticate(ctx, r.db, token)
}

func (r *IdentityRepository) Logout(
	ctx context.Context,
	token string,
) error {
	_, err := r.db.ExecContext(ctx, `
        DELETE FROM sessions WHERE token_hash = ?
    `, identity.TokenHash(token))
	return err
}

func (r *IdentityRepository) Authorize(
	ctx context.Context,
	token, profileID string,
	action identity.Action,
) error {
	return authorize(ctx, r.db, token, profileID, action)
}

func authorize(
	ctx context.Context,
	q queryer,
	token, profileID string,
	action identity.Action,
) error {
	if action != identity.View &&
		action != identity.Edit &&
		action != identity.Delete {
		return identity.ErrForbidden
	}

	var role identity.Role
	var permissions identity.Permissions

	err := q.QueryRowContext(ctx, `
        SELECT u.role,
            COALESCE(pp.can_view, 0),
            COALESCE(pp.can_edit, 0),
            COALESCE(pp.can_delete, 0)
        FROM sessions s
        JOIN users u ON u.id = s.user_id
        JOIN profiles p ON p.id = ?
        LEFT JOIN profile_permissions pp
          ON pp.user_id = u.id AND pp.profile_id = p.id
        WHERE s.token_hash = ?
          AND s.expires_at > ?
          AND s.blocked_at IS NULL
          AND s.credential_version = u.credential_version
          AND u.disabled_at IS NULL
          AND p.archived_at IS NULL
    `, profileID, identity.TokenHash(token), time.Now().Unix()).
		Scan(&role, &permissions.View,
			&permissions.Edit, &permissions.Delete)

	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrForbidden
	}
	if err != nil {
		return err
	}

	if role == identity.Admin || permissions.Allows(action) {
		return nil
	}

	return identity.ErrForbidden
}

func (r *IdentityRepository) SetPermissions(
	ctx context.Context,
	session, userID, profileID string,
	permissions identity.Permissions,
) error {
	if err := permissions.Validate(); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, session)
	if err != nil {
		return err
	}

	if actor.Role != identity.Admin {
		return identity.ErrForbidden
	}

	var role identity.Role

	err = tx.QueryRowContext(ctx, `
        SELECT role FROM users
        WHERE id = ? AND disabled_at IS NULL
    `, userID).Scan(&role)

	if err != nil {
		return err
	}

	if role != identity.Common {
		return identity.ErrForbidden
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO profile_permissions (
            user_id, profile_id,
            can_view, can_edit, can_delete
        ) VALUES (?, ?, ?, ?, ?)
        ON CONFLICT(user_id, profile_id)
        DO UPDATE SET
            can_view = excluded.can_view,
            can_edit = excluded.can_edit,
            can_delete = excluded.can_delete
    `, userID, profileID,
		permissions.View, permissions.Edit, permissions.Delete)

	if err != nil {
		return err
	}

	return tx.Commit()
}
