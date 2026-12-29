package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"alece/internal/ledger"
)

var (
	ErrIdempotencyConflict = errors.New("idempotency conflict")
	ErrAccountUnavailable  = errors.New("account unavailable")
	ErrProfileUnavailable  = errors.New("profile unavailable")
	ErrReversalConflict    = errors.New("invalid or duplicate reversal")
)

type LedgerRepository struct {
	db *sql.DB
}

func NewLedgerRepository(db *sql.DB) *LedgerRepository {
	return &LedgerRepository{db: db}
}

func eventHash(event ledger.Event) (string, error) {
	// Server-generated identity and recording time do not
	// change the meaning of an otherwise identical retry.
	event.ID = ""
	event.RecordedAt = time.Time{}

	data, err := json.Marshal(event)
	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

type ledgerExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (r *LedgerRepository) Save(
	ctx context.Context,
	event ledger.Event,
) (string, error) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return "", err
	}

	committed := false
	defer func() {
		if !committed {
			cleanup, cancel := context.WithTimeout(
				context.Background(), 5*time.Second,
			)
			defer cancel()
			_, _ = conn.ExecContext(cleanup, "ROLLBACK")
		}
	}()

	id, err := saveLedgerEvent(ctx, conn, event)
	if err != nil {
		return "", err
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return "", err
	}

	committed = true
	return id, nil
}

// saveLedgerEvent requires a transaction owned by the caller.
// It never commits or rolls back that transaction.
func saveLedgerEvent(
	ctx context.Context,
	conn ledgerExecutor,
	event ledger.Event,
) (string, error) {
	if err := event.Validate(); err != nil {
		return "", err
	}

	hash, err := eventHash(event)
	if err != nil {
		return "", err
	}

	var existingID, existingHash string

	err = conn.QueryRowContext(ctx, `
        SELECT id, payload_hash
        FROM ledger_events
        WHERE profile_id = ?
          AND idempotency_key = ?
          AND sealed = 1
    `, event.ProfileID, event.IdempotencyKey).
		Scan(&existingID, &existingHash)

	if err == nil {
		if existingHash != hash {
			return "", ErrIdempotencyConflict
		}

		return existingID, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	var active int
	err = conn.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM profiles
        WHERE id = ? AND archived_at IS NULL
    `, event.ProfileID).Scan(&active)

	if err != nil {
		return "", err
	}
	if active != 1 {
		return "", ErrProfileUnavailable
	}

	if event.ReversalOf != "" {
		if err := validateReversal(
			ctx, conn, event,
		); err != nil {
			return "", err
		}
	}

	for _, posting := range event.Postings {
		err := conn.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM ledger_accounts
            WHERE profile_id = ?
              AND id = ?
              AND currency = ?
              AND (archived_at IS NULL OR ? <> '')
        `,
			event.ProfileID,
			posting.AccountID,
			posting.Currency,
			event.ReversalOf,
		).Scan(&active)

		if err != nil {
			return "", err
		}
		if active != 1 {
			return "", ErrAccountUnavailable
		}
	}

	var reversal any
	if event.ReversalOf != "" {
		reversal = event.ReversalOf
	}

	_, err = conn.ExecContext(ctx, `
        INSERT INTO ledger_events (
            id, profile_id, author_id,
            origin_id, idempotency_key,
            payload_hash, effective_date,
            recorded_at, reversal_of
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
    `,
		event.ID,
		event.ProfileID,
		event.AuthorID,
		event.OriginID,
		event.IdempotencyKey,
		hash,
		event.EffectiveDate,
		event.RecordedAt.UTC().Format(time.RFC3339Nano),
		reversal,
	)

	if err != nil {
		return "", err
	}

	for position, posting := range event.Postings {
		_, err := conn.ExecContext(ctx, `
            INSERT INTO ledger_postings (
                profile_id, event_id, position,
                account_id, currency, side, amount_cents
            ) VALUES (?, ?, ?, ?, ?, ?, ?)
        `,
			event.ProfileID,
			event.ID,
			position,
			posting.AccountID,
			posting.Currency,
			string(posting.Side),
			int64(posting.Amount),
		)

		if err != nil {
			return "", err
		}
	}

	_, err = conn.ExecContext(ctx, `
        UPDATE ledger_events
        SET sealed = 1
        WHERE profile_id = ? AND id = ?
    `, event.ProfileID, event.ID)

	if err != nil {
		return "", err
	}

	return event.ID, nil
}

func validateReversal(
	ctx context.Context,
	conn ledgerExecutor,
	event ledger.Event,
) error {
	var origin, recorded string
	var previousReversal sql.NullString

	err := conn.QueryRowContext(ctx, `
        SELECT origin_id, recorded_at, reversal_of
        FROM ledger_events
        WHERE profile_id = ?
          AND id = ?
          AND sealed = 1
    `, event.ProfileID, event.ReversalOf).
		Scan(&origin, &recorded, &previousReversal)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrReversalConflict
	}
	if err != nil {
		return err
	}

	originalTime, err := time.Parse(
		time.RFC3339Nano, recorded,
	)
	if err != nil {
		return err
	}

	if previousReversal.Valid ||
		origin != event.OriginID ||
		event.RecordedAt.Before(originalTime) {
		return ErrReversalConflict
	}

	var count int
	err = conn.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM ledger_events
        WHERE profile_id = ?
          AND reversal_of = ?
    `, event.ProfileID, event.ReversalOf).Scan(&count)

	if err != nil {
		return err
	}
	if count != 0 {
		return ErrReversalConflict
	}

	rows, err := conn.QueryContext(ctx, `
        SELECT account_id, currency, side, amount_cents
        FROM ledger_postings
        WHERE profile_id = ? AND event_id = ?
        ORDER BY position
    `, event.ProfileID, event.ReversalOf)

	if err != nil {
		return err
	}
	defer rows.Close()

	position := 0

	for rows.Next() {
		var original ledger.Posting
		var side string

		if err := rows.Scan(
			&original.AccountID,
			&original.Currency,
			&side,
			&original.Amount,
		); err != nil {
			return err
		}

		original.Side = ledger.Side(side)

		if position >= len(event.Postings) {
			return ErrReversalConflict
		}

		inverse := event.Postings[position]

		if inverse.AccountID != original.AccountID ||
			inverse.Currency != original.Currency ||
			inverse.Amount != original.Amount ||
			inverse.Side == original.Side {
			return ErrReversalConflict
		}

		position++
	}

	if err := rows.Err(); err != nil {
		return err
	}

	if position != len(event.Postings) {
		return ErrReversalConflict
	}

	return nil
}

// Balance returns the natural-side ledger balance.
// It does not assert that an external account balance is known.
func (r *LedgerRepository) Balance(
	ctx context.Context,
	profileID, accountID string,
) (ledger.Cents, error) {
	var kind string

	err := r.db.QueryRowContext(ctx, `
        SELECT kind FROM ledger_accounts
        WHERE profile_id = ? AND id = ?
    `, profileID, accountID).Scan(&kind)

	if err != nil {
		return 0, err
	}

	rows, err := r.db.QueryContext(ctx, `
        SELECT p.side, p.amount_cents
        FROM ledger_postings p
        JOIN ledger_events e
          ON e.profile_id = p.profile_id
         AND e.id = p.event_id
        WHERE p.profile_id = ?
          AND p.account_id = ?
          AND e.sealed = 1
        ORDER BY e.recorded_at, e.id, p.position
    `, profileID, accountID)

	if err != nil {
		return 0, err
	}
	defer rows.Close()

	debitNormal := kind == "asset" || kind == "expense"
	var balance ledger.Cents

	for rows.Next() {
		var side string
		var amount ledger.Cents

		if err := rows.Scan(&side, &amount); err != nil {
			return 0, err
		}

		positive := (side == "debit") == debitNormal

		if positive {
			balance, err = balance.Add(amount)
		} else {
			balance, err = balance.Sub(amount)
		}

		if err != nil {
			return 0, fmt.Errorf("balance: %w", err)
		}
	}

	if err := rows.Err(); err != nil {
		return 0, err
	}

	return balance, nil
}
