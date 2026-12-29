package sqlite

import (
	"alece/internal/identity"
	"context"
	"database/sql"
	"strings"
	"time"
)

func (r *IdentityRepository) ConfirmPassword(ctx context.Context, token, password string) error {
	if err := r.acquire(ctx); err != nil {
		return err
	}
	defer r.release()

	now := time.Now().Unix()
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	user, err := authenticate(ctx, rtx, token)
	if err != nil {
		_ = rtx.Rollback()
		return err
	}
	subject := attemptSubject(user.ID)
	if err = checkAttempts(ctx, rtx, "login", subject, now); err != nil {
		_ = rtx.Rollback()
		return err
	}
	var hash string
	if err = rtx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", user.ID).Scan(&hash); err != nil {
		_ = rtx.Rollback()
		return err
	}
	_ = rtx.Rollback()

	if identity.VerifyPassword(password, hash) {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = recordFailure(ctx, tx, "login", subject, now); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return identity.ErrInvalidCredentials
}

func (r *IdentityRepository) UpdateSelf(ctx context.Context, token, current string, input identity.Registration, change bool) error {
	if !change {
		input.Password = current
	}
	reg, err := input.Normalize()
	if err != nil {
		return err
	}
	if err = r.acquire(ctx); err != nil {
		return err
	}
	defer r.release()

	now := time.Now().Unix()
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	user, err := authenticate(ctx, rtx, token)
	if err != nil {
		_ = rtx.Rollback()
		return err
	}
	subject := attemptSubject(user.ID)
	if err = checkAttempts(ctx, rtx, "login", subject, now); err != nil {
		_ = rtx.Rollback()
		return err
	}
	var hash string
	if err = rtx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", user.ID).Scan(&hash); err != nil {
		_ = rtx.Rollback()
		return err
	}
	_ = rtx.Rollback()

	valid := identity.VerifyPassword(current, hash)
	nextHash := hash
	if valid && change {
		nextHash, err = identity.HashPassword(reg.Password)
		if err != nil {
			return err
		}
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := authenticate(ctx, tx, token); err != nil {
		return err
	}
	if err = checkAttempts(ctx, tx, "login", subject, now); err != nil {
		return err
	}
	if !valid {
		if err = recordFailure(ctx, tx, "login", subject, now); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return identity.ErrInvalidCredentials
	}
	_, err = tx.ExecContext(ctx, "UPDATE users SET display_name=?,username=?,email=?,password_hash=?,credential_version=credential_version+1 WHERE id=?", reg.DisplayName, reg.Username, reg.Email, nextHash, user.ID)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", user.ID); err != nil {
		return err
	}
	if change {
		if _, err = tx.ExecContext(ctx, "DELETE FROM recovery_codes WHERE user_id=?", user.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateSelfProfile updates DisplayName, Username and Email inline without forcing logout.
func (r *IdentityRepository) UpdateSelfProfile(ctx context.Context, token string, input identity.Registration) (identity.User, error) {
	reg, err := input.NormalizeProfile()
	if err != nil {
		return identity.User{}, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return identity.User{}, err
	}
	defer tx.Rollback()

	user, err := authenticate(ctx, tx, token)
	if err != nil {
		return identity.User{}, err
	}
	_, err = tx.ExecContext(ctx,
		"UPDATE users SET display_name=?, username=?, email=? WHERE id=?",
		reg.DisplayName, reg.Username, reg.Email, user.ID,
	)
	if err != nil {
		return identity.User{}, err
	}
	if err = tx.Commit(); err != nil {
		return identity.User{}, err
	}
	user.DisplayName = reg.DisplayName
	user.Username = reg.Username
	user.Email = reg.Email
	return user, nil
}

// UpdateSelfPassword verifies the current password, updates the password hash,
// invalidates active sessions, and clears old recovery codes.
func (r *IdentityRepository) UpdateSelfPassword(ctx context.Context, token, current, next, confirmation string) error {
	if next != confirmation {
		return identity.ErrInvalidInput
	}
	if err := identity.ValidatePassword(next); err != nil {
		return err
	}
	if err := r.acquire(ctx); err != nil {
		return err
	}
	defer r.release()

	now := time.Now().Unix()
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	user, err := authenticate(ctx, rtx, token)
	if err != nil {
		_ = rtx.Rollback()
		return err
	}
	subject := attemptSubject(user.ID)
	if err = checkAttempts(ctx, rtx, "login", subject, now); err != nil {
		_ = rtx.Rollback()
		return err
	}
	var hash string
	if err = rtx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", user.ID).Scan(&hash); err != nil {
		_ = rtx.Rollback()
		return err
	}
	_ = rtx.Rollback()

	valid := identity.VerifyPassword(current, hash)
	var newHash string
	if valid {
		newHash, err = identity.HashPassword(next)
		if err != nil {
			return err
		}
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := authenticate(ctx, tx, token); err != nil {
		return err
	}
	if err = checkAttempts(ctx, tx, "login", subject, now); err != nil {
		return err
	}
	if !valid {
		if err = recordFailure(ctx, tx, "login", subject, now); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return identity.ErrInvalidCredentials
	}
	if _, err = tx.ExecContext(ctx, "UPDATE users SET password_hash=?, credential_version=credential_version+1 WHERE id=?", newHash, user.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", user.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM recovery_codes WHERE user_id=?", user.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// VerifyAdminPassword authenticates the active session token, ensures the user
// is an administrator, enforces login rate-limiting, and checks the provided
// password against the stored password hash.
func (r *IdentityRepository) VerifyAdminPassword(ctx context.Context, token, password string) (identity.User, error) {
	if strings.TrimSpace(password) == "" {
		return identity.User{}, identity.ErrInvalidCredentials
	}
	if err := r.acquire(ctx); err != nil {
		return identity.User{}, err
	}
	defer r.release()

	now := time.Now().Unix()
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return identity.User{}, err
	}
	user, err := authenticate(ctx, rtx, token)
	if err != nil {
		_ = rtx.Rollback()
		return identity.User{}, err
	}
	if user.Role != identity.Admin {
		_ = rtx.Rollback()
		return identity.User{}, identity.ErrForbidden
	}
	subject := attemptSubject(user.ID)
	if err = checkAttempts(ctx, rtx, "login", subject, now); err != nil {
		_ = rtx.Rollback()
		return identity.User{}, err
	}
	var hash string
	if err = rtx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", user.ID).Scan(&hash); err != nil {
		_ = rtx.Rollback()
		return identity.User{}, err
	}
	_ = rtx.Rollback()

	if identity.VerifyPassword(password, hash) {
		return user, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return identity.User{}, err
	}
	defer tx.Rollback()
	if err = checkAttempts(ctx, tx, "login", subject, now); err != nil {
		return identity.User{}, err
	}
	if err = recordFailure(ctx, tx, "login", subject, now); err != nil {
		return identity.User{}, err
	}
	if err = tx.Commit(); err != nil {
		return identity.User{}, err
	}
	return identity.User{}, identity.ErrInvalidCredentials
}
