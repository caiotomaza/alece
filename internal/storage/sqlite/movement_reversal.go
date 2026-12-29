package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"alece/internal/identity"
	"alece/internal/ledger"
)

var ErrInvalidMovementReversal = errors.New("invalid movement reversal")

func (r *MovementsRepository) ReverseMovement(
	ctx context.Context,
	token, profileID, eventID, key, date string,
) (MovementReceipt, error) {
	var empty MovementReceipt

	if strings.TrimSpace(eventID) == "" ||
		strings.TrimSpace(key) == "" ||
		len(key) > 128 ||
		!validFinancialDate(date) {
		return empty, ErrInvalidMovementReversal
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}

	if err := authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}

	var amount ledger.Cents

	err = tx.QueryRowContext(ctx, `
        SELECT amount_cents FROM income_receipts
        WHERE profile_id=? AND event_id=?
        UNION ALL
        SELECT amount_cents FROM account_transfers
        WHERE profile_id=? AND event_id=?
        UNION ALL
        SELECT amount_cents FROM card_purchases
        WHERE profile_id=? AND event_id=?
        UNION ALL
        SELECT amount_cents FROM card_invoice_payments
        WHERE profile_id=? AND event_id=?
        UNION ALL
        SELECT amount_cents FROM expense_payments
        WHERE profile_id=? AND event_id=?
    `, profileID, eventID, profileID, eventID, profileID, eventID, profileID, eventID, profileID, eventID).Scan(&amount)

	if errors.Is(err, sql.ErrNoRows) {
		return empty, ErrInvalidMovementReversal
	}

	if err != nil {
		return empty, err
	}

	var previousID, previousAuthor, previousDate string
	var previousOriginal sql.NullString

	err = tx.QueryRowContext(ctx, `
        SELECT id,author_id,effective_date,reversal_of
        FROM ledger_events
        WHERE profile_id=? AND idempotency_key=? AND sealed=1
    `, profileID, key).Scan(
		&previousID, &previousAuthor,
		&previousDate, &previousOriginal,
	)

	if err == nil {
		if !previousOriginal.Valid ||
			previousOriginal.String != eventID ||
			previousAuthor != actor.ID ||
			previousDate != date {
			return empty, ErrIdempotencyConflict
		}

		if err := tx.Commit(); err != nil {
			return empty, err
		}

		return MovementReceipt{previousID, amount}, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}

	var original ledger.Event
	var recorded string

	original.ID = eventID
	original.ProfileID = profileID

	err = tx.QueryRowContext(ctx, `
        SELECT author_id,origin_id,idempotency_key,
               effective_date,recorded_at
        FROM ledger_events
        WHERE profile_id=? AND id=? AND sealed=1
          AND reversal_of IS NULL
    `, profileID, eventID).Scan(
		&original.AuthorID,
		&original.OriginID,
		&original.IdempotencyKey,
		&original.EffectiveDate,
		&recorded,
	)

	if err != nil {
		return empty, err
	}

	original.RecordedAt, err = time.Parse(time.RFC3339Nano, recorded)
	if err != nil {
		return empty, err
	}

	if date < original.EffectiveDate {
		return empty, ErrMovementDate
	}

	if err := movementDate(ctx, tx, profileID, date); err != nil {
		return empty, err
	}

	var reversed int

	err = tx.QueryRowContext(ctx, `
        SELECT count(*) FROM ledger_events
        WHERE profile_id=? AND reversal_of=? AND sealed=1
    `, profileID, eventID).Scan(&reversed)

	if err != nil {
		return empty, err
	}

	if reversed != 0 {
		return empty, ErrReversalConflict
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT account_id,currency,side,amount_cents
        FROM ledger_postings
        WHERE profile_id=? AND event_id=?
        ORDER BY position
    `, profileID, eventID)

	if err != nil {
		return empty, err
	}

	for rows.Next() {
		var posting ledger.Posting

		if err := rows.Scan(
			&posting.AccountID,
			&posting.Currency,
			&posting.Side,
			&posting.Amount,
		); err != nil {
			rows.Close()
			return empty, err
		}

		original.Postings = append(original.Postings, posting)
	}

	err = rows.Err()
	rows.Close()

	if err != nil {
		return empty, err
	}

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	reversal, err := ledger.Reverse(original, ledger.ReversalRequest{
		ID:             id,
		AuthorID:       actor.ID,
		IdempotencyKey: key,
		EffectiveDate:  date,
		RecordedAt:     time.Now().UTC(),
	})

	if err != nil {
		return empty, err
	}

	for _, posting := range reversal.Postings {
		if posting.Side != ledger.Credit {
			continue
		}

		var kind string

		err := tx.QueryRowContext(ctx, `
            SELECT kind FROM ledger_accounts
            WHERE profile_id=? AND id=?
        `, profileID, posting.AccountID).Scan(&kind)

		if err != nil {
			return empty, err
		}

		if kind != "asset" {
			continue
		}

		if err := checkReversalFunds(
			ctx, tx, profileID, posting.AccountID,
			date, posting.Amount,
		); err != nil {
			return empty, err
		}
	}

	if err := validateCardReversal(
		ctx, tx, profileID, eventID, date,
	); err != nil {
		return empty, err
	}

	reversalID, err := saveLedgerEvent(ctx, tx, reversal)
	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return MovementReceipt{reversalID, amount}, nil
}

func checkReversalFunds(
	ctx context.Context,
	tx *sql.Tx,
	profileID, accountID, date string,
	amount ledger.Cents,
) error {
	dates := []string{date}

	rows, err := tx.QueryContext(ctx, `
        SELECT DISTINCT e.effective_date
        FROM ledger_events e
        JOIN ledger_postings p
          ON p.profile_id=e.profile_id AND p.event_id=e.id
        WHERE e.profile_id=? AND p.account_id=?
          AND e.sealed=1 AND e.effective_date>?
        ORDER BY e.effective_date
    `, profileID, accountID, date)

	if err != nil {
		return err
	}

	for rows.Next() {
		var later string

		if err := rows.Scan(&later); err != nil {
			rows.Close()
			return err
		}

		dates = append(dates, later)
	}

	err = rows.Err()
	rows.Close()

	if err != nil {
		return err
	}

	for _, day := range dates {
		balance, err := financialBalanceTx(
			ctx, tx, profileID, accountID, day,
		)

		if err != nil {
			return err
		}

		if balance.Amount == nil {
			return ErrUnknownFunds
		}

		if *balance.Amount < amount {
			return ErrInsufficientFunds
		}
	}

	return nil
}

var ErrCardReversalConflict = errors.New(
	"card reversal conflicts with invoice history",
)

func validateCardReversal(
	ctx context.Context,
	tx *sql.Tx,
	profileID, eventID, date string,
) error {
	var purchaseID string

	err := tx.QueryRowContext(ctx, `
        SELECT id
        FROM card_purchases
        WHERE profile_id=? AND event_id=?
    `, profileID, eventID).Scan(&purchaseID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT invoice_id, SUM(amount_cents)
        FROM card_installments
        WHERE profile_id=? AND purchase_id=?
        GROUP BY invoice_id
    `, profileID, purchaseID)

	if err != nil {
		return err
	}

	type affectedInvoice struct {
		ID     string
		Amount ledger.Cents
	}

	affected := make([]affectedInvoice, 0)

	for rows.Next() {
		var item affectedInvoice

		if err := rows.Scan(
			&item.ID, &item.Amount,
		); err != nil {
			rows.Close()
			return err
		}

		affected = append(affected, item)
	}

	err = rows.Err()
	rows.Close()

	if err != nil {
		return err
	}

	if len(affected) == 0 {
		return ErrCardReversalConflict
	}

	for _, item := range affected {
		invoice, err := readInvoice(
			ctx, tx, profileID, item.ID,
		)
		if err != nil {
			return err
		}

		paid, err := invoicePaidAmount(
			ctx, tx, profileID, item.ID,
		)
		if err != nil {
			return err
		}

		remaining, err := invoice.Amount.Sub(item.Amount)

		if err != nil {
			return err
		}

		if remaining < 0 || paid > remaining {
			return ErrCardReversalConflict
		}

		// Avoid changing an invoice retroactively
		// before a subsequent recorded payment or reversal.
		var laterEvents int

		err = tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM card_invoice_payments p
            JOIN ledger_events e
              ON e.profile_id=p.profile_id
             AND (
                  e.id=p.event_id
                  OR e.reversal_of=p.event_id
             )
            WHERE p.profile_id=?
              AND p.invoice_id=?
              AND e.sealed=1
              AND e.effective_date>?
        `, profileID, item.ID, date).Scan(&laterEvents)

		if err != nil {
			return err
		}

		if laterEvents != 0 {
			return ErrCardReversalConflict
		}
	}

	return nil
}
