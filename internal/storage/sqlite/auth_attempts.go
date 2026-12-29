package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"alece/internal/identity"
)

const (
	authWindow      = 15 * time.Minute
	authMaxFailures = 5
)

func attemptSubject(identifier string) string {
	return identity.TokenHash(identifier)
}

func checkAttempts(
	ctx context.Context,
	tx *sql.Tx,
	scope, subject string,
	now int64,
) error {
	var start int64
	var failures int

	err := tx.QueryRowContext(ctx, `
        SELECT window_start, failures
        FROM auth_attempts
        WHERE scope=? AND subject=?
    `, scope, subject).Scan(&start, &failures)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	if now < start {
		return identity.ErrRateLimited
	}

	if now-start < int64(authWindow/time.Second) &&
		failures >= authMaxFailures {
		return identity.ErrRateLimited
	}

	return nil
}

func recordFailure(
	ctx context.Context,
	tx *sql.Tx,
	scope, subject string,
	now int64,
) error {
	cutoff := now - int64(authWindow/time.Second)

	_, err := tx.ExecContext(ctx, `
        INSERT INTO auth_attempts(
            scope, subject, window_start, failures
        ) VALUES (?, ?, ?, 1)
        ON CONFLICT(scope, subject) DO UPDATE SET
            failures = CASE
                WHEN window_start <= ? THEN 1
                ELSE min(failures + 1, 5)
            END,
            window_start = CASE
                WHEN window_start <= ? THEN excluded.window_start
                ELSE window_start
            END
    `, scope, subject, now, cutoff, cutoff)

	return err
}

func clearAttempts(
	ctx context.Context,
	tx *sql.Tx,
	scope, subject string,
) error {
	_, err := tx.ExecContext(ctx, `
        DELETE FROM auth_attempts
        WHERE scope=? AND subject=?
    `, scope, subject)

	return err
}

func pruneAttempts(
	ctx context.Context,
	tx *sql.Tx,
	now int64,
) error {
	_, err := tx.ExecContext(ctx, `
        DELETE FROM auth_attempts
        WHERE window_start <= ?
    `, now-int64(authWindow/time.Second))

	return err
}
