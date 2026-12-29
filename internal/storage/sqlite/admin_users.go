package sqlite

import (
	"alece/internal/identity"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrLastAdmin = fmt.Errorf("último administrador ativo: %w", identity.ErrForbidden)

// AdminUpdateUser updates another user's account fields (name, username, email, role, optional password).
// Own account edits must go through Conta (UpdateSelfProfile / UpdateSelfPassword).
func (r *IdentityRepository) AdminUpdateUser(
	ctx context.Context,
	token, targetID string,
	input identity.Registration,
	role identity.Role,
) (identity.User, error) {
	if role != identity.Admin && role != identity.Common {
		return identity.User{}, identity.ErrInvalidInput
	}
	reg, err := input.NormalizeProfile()
	if err != nil {
		return identity.User{}, err
	}
	changePassword := strings.TrimSpace(input.Password) != ""
	if changePassword {
		if err := identity.ValidatePassword(input.Password); err != nil {
			return identity.User{}, err
		}
	}

	var newPasswordHash string
	if changePassword {
		if err := r.acquire(ctx); err != nil {
			return identity.User{}, err
		}
		hash, err := identity.HashPassword(input.Password)
		r.release()
		if err != nil {
			return identity.User{}, err
		}
		newPasswordHash = hash
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return identity.User{}, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return identity.User{}, err
	}
	if actor.Role != identity.Admin {
		return identity.User{}, identity.ErrForbidden
	}
	if targetID == "" || targetID == actor.ID {
		return identity.User{}, identity.ErrForbidden
	}

	var currentRole identity.Role
	var avatarPath, avatarUpdatedAt string
	err = tx.QueryRowContext(ctx, `
		SELECT role, COALESCE(avatar_path, ''), COALESCE(avatar_updated_at, '')
		FROM users
		WHERE id = ? AND disabled_at IS NULL
	`, targetID).Scan(&currentRole, &avatarPath, &avatarUpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrInvalidInput
	}
	if err != nil {
		return identity.User{}, err
	}

	if currentRole == identity.Admin && role != identity.Admin {
		var otherAdmins int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM users
			WHERE role = 'admin' AND disabled_at IS NULL AND id <> ?
		`, targetID).Scan(&otherAdmins); err != nil {
			return identity.User{}, err
		}
		if otherAdmins == 0 {
			return identity.User{}, ErrLastAdmin
		}
	}

	if changePassword {
		_, err = tx.ExecContext(ctx, `
			UPDATE users
			SET display_name = ?, username = ?, email = ?, role = ?,
			    password_hash = ?, credential_version = credential_version + 1
			WHERE id = ? AND disabled_at IS NULL
		`, reg.DisplayName, reg.Username, reg.Email, role, newPasswordHash, targetID)
		if err != nil {
			return identity.User{}, err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", targetID); err != nil {
			return identity.User{}, err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM recovery_codes WHERE user_id = ?", targetID); err != nil {
			return identity.User{}, err
		}
	} else {
		_, err = tx.ExecContext(ctx, `
			UPDATE users
			SET display_name = ?, username = ?, email = ?, role = ?
			WHERE id = ? AND disabled_at IS NULL
		`, reg.DisplayName, reg.Username, reg.Email, role, targetID)
		if err != nil {
			return identity.User{}, err
		}
		if currentRole != role {
			if _, err = tx.ExecContext(ctx, "UPDATE users SET credential_version = credential_version + 1 WHERE id = ?", targetID); err != nil {
				return identity.User{}, err
			}
			if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", targetID); err != nil {
				return identity.User{}, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return identity.User{}, err
	}

	return identity.User{
		ID:              targetID,
		DisplayName:     reg.DisplayName,
		Username:        reg.Username,
		Email:           reg.Email,
		Role:            role,
		AvatarPath:      avatarPath,
		AvatarUpdatedAt: avatarUpdatedAt,
	}, nil
}

// AdminDisableUser soft-disables another user while preserving all historical authorship and audit links.
func (r *IdentityRepository) AdminDisableUser(ctx context.Context, token, targetID string) (identity.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return identity.User{}, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return identity.User{}, err
	}
	if actor.Role != identity.Admin {
		return identity.User{}, identity.ErrForbidden
	}
	if targetID == "" || targetID == actor.ID {
		return identity.User{}, identity.ErrForbidden
	}

	var target identity.User
	err = tx.QueryRowContext(ctx, `
		SELECT id, display_name, username, email, role,
		       COALESCE(avatar_path, ''), COALESCE(avatar_updated_at, '')
		FROM users
		WHERE id = ? AND disabled_at IS NULL
	`, targetID).Scan(&target.ID, &target.DisplayName, &target.Username, &target.Email, &target.Role, &target.AvatarPath, &target.AvatarUpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrInvalidInput
	}
	if err != nil {
		return identity.User{}, err
	}

	if target.Role == identity.Admin {
		var otherAdmins int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM users
			WHERE role = 'admin' AND disabled_at IS NULL AND id <> ?
		`, targetID).Scan(&otherAdmins); err != nil {
			return identity.User{}, err
		}
		if otherAdmins == 0 {
			return identity.User{}, ErrLastAdmin
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `
		UPDATE users
		SET disabled_at = ?, credential_version = credential_version + 1
		WHERE id = ? AND disabled_at IS NULL
	`, now, targetID); err != nil {
		return identity.User{}, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", targetID); err != nil {
		return identity.User{}, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM profile_permissions WHERE user_id = ?", targetID); err != nil {
		return identity.User{}, err
	}

	if err := tx.Commit(); err != nil {
		return identity.User{}, err
	}
	return target, nil
}

// UpdateAvatar stores the new relative avatar filename for the authenticated user and returns the previous path.
func (r *IdentityRepository) UpdateAvatar(ctx context.Context, token, avatarPath string) (string, identity.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", identity.User{}, err
	}
	defer tx.Rollback()

	user, err := authenticate(ctx, tx, token)
	if err != nil {
		return "", identity.User{}, err
	}
	prev := user.AvatarPath
	updatedAt := ""
	if avatarPath != "" {
		updatedAt = time.Now().UTC().Format(time.RFC3339)
		if _, err := tx.ExecContext(ctx, `
			UPDATE users SET avatar_path = ?, avatar_updated_at = ?
			WHERE id = ? AND disabled_at IS NULL
		`, avatarPath, updatedAt, user.ID); err != nil {
			return "", identity.User{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE users SET avatar_path = '', avatar_updated_at = '', avatar_data = NULL
			WHERE id = ? AND disabled_at IS NULL
		`, user.ID); err != nil {
			return "", identity.User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", identity.User{}, err
	}
	user.AvatarPath = avatarPath
	user.AvatarUpdatedAt = updatedAt
	return prev, user, nil
}

// SaveAvatarData persists normalized PNG avatar bytes inside SQLite so backups and restores
// always preserve user profile photos even across environments.
func (r *IdentityRepository) SaveAvatarData(ctx context.Context, userID string, data []byte) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET avatar_data = ?
		WHERE id = ? AND disabled_at IS NULL
	`, data, userID)
	return err
}

// UserAvatar returns the stored avatar filename for a user ID.
func (r *IdentityRepository) UserAvatar(ctx context.Context, userID string) (string, error) {
	var path string
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(avatar_path, '')
		FROM users
		WHERE id = ? AND disabled_at IS NULL
	`, userID).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return "", identity.ErrInvalidInput
	}
	return path, err
}

// UserAvatarData returns both the stored avatar filename and optional embedded PNG bytes.
func (r *IdentityRepository) UserAvatarData(ctx context.Context, userID string) (string, []byte, error) {
	var path string
	var data []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(avatar_path, ''), avatar_data
		FROM users
		WHERE id = ? AND disabled_at IS NULL
	`, userID).Scan(&path, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, identity.ErrInvalidInput
	}
	return path, data, err
}
