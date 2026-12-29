package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"alece/internal/identity"
)

type RecoveryStatus struct {
	Remaining int
	Pending   bool
}

func (r *IdentityRepository) RecoveryStatus(
	ctx context.Context,
	token string,
) (RecoveryStatus, error) {
	var status RecoveryStatus

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return status, err
	}
	defer tx.Rollback()

	user, err := authenticate(ctx, tx, token)
	if err != nil {
		return status, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT count(*) FROM recovery_codes
        WHERE user_id=? AND used_at IS NULL
    `, user.ID).Scan(&status.Remaining)

	if err != nil {
		return status, err
	}

	status.Pending = status.Remaining == 0

	return status, tx.Commit()
}

func (r *IdentityRepository) IssueRecoveryCodes(
	ctx context.Context,
	token, currentPassword string,
) ([]string, error) {
	if err := r.acquire(ctx); err != nil {
		return nil, err
	}
	defer r.release()

	// Phase 1: read user/session/attempts in a short read-only transaction.
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}

	user, err := authenticate(ctx, rtx, token)
	if err != nil {
		_ = rtx.Rollback()
		return nil, err
	}

	var hash string
	var sessionCreated int64
	var remaining int

	err = rtx.QueryRowContext(ctx, `
        SELECT u.password_hash, s.created_at
        FROM users u
        JOIN sessions s ON s.user_id=u.id
        WHERE u.id=? AND s.token_hash=?
    `, user.ID, identity.TokenHash(token)).
		Scan(&hash, &sessionCreated)

	if err != nil {
		_ = rtx.Rollback()
		return nil, err
	}

	err = rtx.QueryRowContext(ctx, `
        SELECT count(*) FROM recovery_codes
        WHERE user_id=? AND used_at IS NULL
    `, user.ID).Scan(&remaining)

	if err != nil {
		_ = rtx.Rollback()
		return nil, err
	}

	now := time.Now().Unix()
	recent := now >= sessionCreated &&
		now-sessionCreated <= 120

	subject := attemptSubject(user.ID)

	if err := checkAttempts(
		ctx, rtx, "login", subject, now,
	); err != nil {
		_ = rtx.Rollback()
		return nil, err
	}
	_ = rtx.Rollback()

	// Phase 2: perform Argon2id verification and recovery code hashing outside any DB transaction.
	needPassword := !(remaining == 0 && recent && currentPassword == "")
	passwordOK := !needPassword || identity.VerifyPassword(currentPassword, hash)

	var codes []string
	var verifiers []string
	if passwordOK {
		codes, err = identity.GenerateRecoveryCodes()
		if err != nil {
			return nil, err
		}

		verifiers = make([]string, len(codes))
		for i, code := range codes {
			verifiers[i], err = identity.HashPassword(
				identity.RecoverySecret(user.ID, code),
			)
			if err != nil {
				return nil, err
			}
		}
	}

	// Phase 3: short write transaction.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := authenticate(ctx, tx, token); err != nil {
		return nil, err
	}
	if err := checkAttempts(ctx, tx, "login", subject, now); err != nil {
		return nil, err
	}
	if !passwordOK {
		if err := recordFailure(
			ctx, tx, "login", subject, now,
		); err != nil {
			return nil, err
		}

		if err := tx.Commit(); err != nil {
			return nil, err
		}

		return nil, identity.ErrInvalidCredentials
	}

	if _, err := tx.ExecContext(ctx, `
        DELETE FROM recovery_codes WHERE user_id=?
    `, user.ID); err != nil {
		return nil, err
	}

	for i, verifier := range verifiers {
		_, err := tx.ExecContext(ctx, `
            INSERT INTO recovery_codes(
                user_id, slot, verifier, created_at
            ) VALUES (?, ?, ?, ?)
        `, user.ID, i+1, verifier, now)

		if err != nil {
			return nil, err
		}
	}

	if err := clearAttempts(
		ctx, tx, "login", subject,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return codes, nil
}

func (r *IdentityRepository) RecoverPassword(
	ctx context.Context,
	email, code, password, confirmation string,
) error {
	if password != confirmation {
		return identity.ErrInvalidInput
	}

	if err := identity.ValidatePassword(password); err != nil {
		return err
	}

	email = strings.ToLower(strings.TrimSpace(email))

	if email == "" || len(email) > 254 {
		return identity.ErrInvalidRecovery
	}

	normalized, codeErr := identity.NormalizeRecoveryCode(code)

	if err := r.acquire(ctx); err != nil {
		return err
	}
	defer r.release()

	now := time.Now().Unix()
	subject := attemptSubject(email)

	// Phase 1: short read-only lookup so 7x Argon2id never holds the SQLite write lock.
	rtx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}

	if err := checkAttempts(
		ctx, rtx, "recovery", subject, now,
	); err != nil {
		_ = rtx.Rollback()
		if errors.Is(err, identity.ErrRateLimited) {
			return identity.ErrInvalidRecovery
		}
		return err
	}

	var userID string

	err = rtx.QueryRowContext(ctx, `
        SELECT id FROM users
        WHERE email=? AND disabled_at IS NULL
    `, email).Scan(&userID)

	missing := errors.Is(err, sql.ErrNoRows)

	if err != nil && !missing {
		_ = rtx.Rollback()
		return err
	}

	type candidate struct {
		slot     int
		verifier string
		used     bool
	}

	candidates := make(map[int]candidate)

	if !missing {
		rows, err := rtx.QueryContext(ctx, `
            SELECT slot, verifier, used_at IS NOT NULL
            FROM recovery_codes WHERE user_id=?
        `, userID)

		if err != nil {
			_ = rtx.Rollback()
			return err
		}

		for rows.Next() {
			var c candidate

			if err := rows.Scan(
				&c.slot, &c.verifier, &c.used,
			); err != nil {
				rows.Close()
				_ = rtx.Rollback()
				return err
			}

			candidates[c.slot] = c
		}

		if err := rows.Err(); err != nil {
			rows.Close()
			_ = rtx.Rollback()
			return err
		}

		rows.Close()
	}
	_ = rtx.Rollback()

	// Phase 2: constant-count Argon2id checks + new password hash outside SQLite transaction.
	matchedSlot := 0

	// Perform six verifications even for unknown accounts.
	for slot := 1; slot <= identity.RecoveryCount; slot++ {
		c, exists := candidates[slot]
		verifier := r.dummyHash

		if exists {
			verifier = c.verifier
		}

		valid := identity.VerifyPassword(
			identity.RecoverySecret(userID, normalized),
			verifier,
		)

		if exists && !c.used && valid &&
			codeErr == nil && !missing {
			matchedSlot = slot
		}
	}

	var newHash string
	if matchedSlot != 0 {
		newHash, err = identity.HashPassword(password)
		if err != nil {
			return err
		}
	}

	// Phase 3: short atomic write transaction to consume slot & rotate password.
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := pruneAttempts(ctx, tx, now); err != nil {
		return err
	}

	if err := checkAttempts(
		ctx, tx, "recovery", subject, now,
	); err != nil {
		if errors.Is(err, identity.ErrRateLimited) {
			return identity.ErrInvalidRecovery
		}
		return err
	}

	if matchedSlot == 0 {
		if err := recordFailure(
			ctx, tx, "recovery", subject, now,
		); err != nil {
			return err
		}

		if err := tx.Commit(); err != nil {
			return err
		}

		return identity.ErrInvalidRecovery
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE recovery_codes SET used_at=?
        WHERE user_id=? AND slot=? AND used_at IS NULL
    `, now, userID, matchedSlot)

	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count != 1 {
		return identity.ErrInvalidRecovery
	}

	result, err = tx.ExecContext(ctx, `
        UPDATE users
        SET password_hash=?,
            credential_version=credential_version+1
        WHERE id=? AND disabled_at IS NULL
    `, newHash, userID)

	if err != nil {
		return err
	}

	count, err = result.RowsAffected()
	if err != nil {
		return err
	}

	if count != 1 {
		return identity.ErrInvalidRecovery
	}

	if _, err := tx.ExecContext(ctx, `
        DELETE FROM sessions WHERE user_id=?
    `, userID); err != nil {
		return err
	}

	if err := clearAttempts(
		ctx, tx, "recovery", subject,
	); err != nil {
		return err
	}

	return tx.Commit()
}
