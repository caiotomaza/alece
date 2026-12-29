package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func (r *AccountsRepository) CreateAccount(
	ctx context.Context,
	token, profileID string,
	input accounts.AccountInput,
) (accounts.Account, error) {
	var a accounts.Account

	input, err := input.Normalize()
	if err != nil {
		return a, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return a, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return a, err
	}

	if err := authorize(ctx, tx, token,
		profileID, identity.Edit); err != nil {
		return a, err
	}

	id, err := identity.RandomToken()
	if err != nil {
		return a, err
	}

	a = accounts.Account{
		ID:           id,
		ProfileID:    profileID,
		AccountInput: input,
		CreatedAt:    financialNow(),
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id, profile_id, name, currency, kind
        ) VALUES (?, ?, ?, ?, 'asset')
    `, id, profileID, input.Name, input.Currency)

	if err != nil {
		return accounts.Account{}, err
	}

	var openingEvent any
	var openingBalance any

	if input.OpeningBalance != nil {
		openingBalance = int64(*input.OpeningBalance)

		if *input.OpeningBalance != 0 {
			eventID, err := saveOpeningEvent(
				ctx, tx, actor.ID, a,
			)
			if err != nil {
				return accounts.Account{}, err
			}
			openingEvent = eventID
		}
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO financial_accounts(
            profile_id, account_id, category,
            owner, institution, opening_balance_cents,
            reference_date, opening_event_id,
            created_at, created_by
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `, profileID, id, input.Kind, input.Owner,
		input.Institution, openingBalance,
		input.ReferenceDate, openingEvent,
		a.CreatedAt, actor.ID)

	if err != nil {
		return accounts.Account{}, err
	}

	if err := financialAudit(ctx, tx, actor.ID,
		profileID, id, "account_created"); err != nil {
		return accounts.Account{}, err
	}

	if err := tx.Commit(); err != nil {
		return accounts.Account{}, err
	}

	return a, nil
}

func saveOpeningEvent(
	ctx context.Context,
	tx *sql.Tx,
	actorID string,
	a accounts.Account,
) (string, error) {
	equityID := "system:opening:" + a.Currency

	_, err := tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id, profile_id, name, currency, kind
        ) VALUES (?, ?, 'Opening equity', ?, 'equity')
        ON CONFLICT(profile_id, id) DO NOTHING
    `, equityID, a.ProfileID, a.Currency)

	if err != nil {
		return "", err
	}

	var kind, currency string
	err = tx.QueryRowContext(ctx, `
        SELECT kind, currency FROM ledger_accounts
        WHERE profile_id=? AND id=? AND archived_at IS NULL
    `, a.ProfileID, equityID).Scan(&kind, &currency)

	if err != nil {
		return "", err
	}

	if kind != "equity" || currency != a.Currency {
		return "", accounts.ErrUnavailable
	}

	eventID, err := identity.RandomToken()
	if err != nil {
		return "", err
	}

	amount := *a.OpeningBalance
	accountSide := ledger.Debit
	equitySide := ledger.Credit

	if amount < 0 {
		amount, err = amount.Negate()
		if err != nil {
			return "", err
		}
		accountSide = ledger.Credit
		equitySide = ledger.Debit
	}

	event := ledger.Event{
		ID:             eventID,
		ProfileID:      a.ProfileID,
		AuthorID:       actorID,
		OriginID:       a.ID,
		IdempotencyKey: "opening:" + a.ID,
		EffectiveDate:  a.ReferenceDate,
		RecordedAt:     time.Now().UTC(),
		Postings: []ledger.Posting{
			{
				AccountID: a.ID,
				Currency:  a.Currency,
				Side:      accountSide,
				Amount:    amount,
			},
			{
				AccountID: equityID,
				Currency:  a.Currency,
				Side:      equitySide,
				Amount:    amount,
			},
		},
	}

	return saveLedgerEvent(ctx, tx, event)
}

func (r *AccountsRepository) ListAccounts(
	ctx context.Context,
	token, profileID string,
	includeArchived bool,
) ([]accounts.Account, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return nil, err
	}

	if err := authorize(ctx, tx, token,
		profileID, identity.View); err != nil {
		// Administrators may inspect archived profile history.
		if actor.Role != identity.Admin || !includeArchived {
			return nil, err
		}

		var count int
		if err := tx.QueryRowContext(ctx, `
            SELECT count(*) FROM profiles
            WHERE id=? AND archived_at IS NOT NULL
        `, profileID).Scan(&count); err != nil {
			return nil, err
		}
		if count != 1 {
			return nil, identity.ErrForbidden
		}
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT l.id, l.profile_id, l.name, f.category,
            f.owner, f.institution, l.currency,
            f.opening_balance_cents, f.reference_date,
            f.created_at, l.archived_at
        FROM financial_accounts f
        JOIN ledger_accounts l
          ON l.profile_id=f.profile_id AND l.id=f.account_id
        WHERE f.profile_id=?
          AND (l.archived_at IS NULL OR ?=1)
        ORDER BY l.name COLLATE NOCASE, l.id
    `, profileID, includeArchived)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]accounts.Account, 0)

	for rows.Next() {
		var a accounts.Account
		var opening sql.NullInt64

		if err := rows.Scan(
			&a.ID, &a.ProfileID, &a.Name, &a.Kind,
			&a.Owner, &a.Institution, &a.Currency,
			&opening, &a.ReferenceDate,
			&a.CreatedAt, &a.ArchivedAt,
		); err != nil {
			return nil, err
		}

		if opening.Valid {
			amount := ledger.Cents(opening.Int64)
			a.OpeningBalance = &amount
		}

		result = append(result, a)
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

func (r *AccountsRepository) UpdateAccount(
	ctx context.Context,
	token, profileID, accountID string,
	input accounts.AccountUpdate,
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
		profileID, identity.Edit); err != nil {
		return err
	}

	var current accounts.AccountInput

	err = tx.QueryRowContext(ctx, `
        SELECT f.category, l.currency, f.reference_date
        FROM financial_accounts f
        JOIN ledger_accounts l
          ON l.profile_id=f.profile_id AND l.id=f.account_id
        WHERE f.profile_id=? AND f.account_id=?
          AND l.archived_at IS NULL
    `, profileID, accountID).Scan(
		&current.Kind, &current.Currency, &current.ReferenceDate,
	)

	if err != nil {
		return err
	}

	current.Name = input.Name
	current.Owner = input.Owner
	current.Institution = input.Institution

	current, err = current.Normalize()
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
        UPDATE ledger_accounts SET name=?
        WHERE profile_id=? AND id=?
    `, current.Name, profileID, accountID)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
        UPDATE financial_accounts
        SET owner=?, institution=?
        WHERE profile_id=? AND account_id=?
    `, current.Owner, current.Institution, profileID, accountID)

	if err != nil {
		return err
	}

	if input.BalanceCents != nil {
		refDate := strings.TrimSpace(input.ReferenceDate)
		if refDate == "" {
			refDate = time.Now().UTC().Format("2006-01-02")
		}
		if !validFinancialDate(refDate) {
			return accounts.ErrInvalidInput
		}
		if refDate < current.ReferenceDate {
			refDate = current.ReferenceDate
		}

		// Ensure the account has a known opening balance so financialBalanceTx computes its ledger balance.
		if _, err := tx.ExecContext(ctx, `
            UPDATE financial_accounts
            SET opening_balance_cents = 0
            WHERE profile_id=? AND account_id=? AND opening_balance_cents IS NULL
        `, profileID, accountID); err != nil {
			return err
		}

		bal, err := financialBalanceTx(ctx, tx, profileID, accountID, refDate)
		if err != nil {
			return err
		}
		var currentAmt ledger.Cents
		if bal.Amount != nil {
			currentAmt = *bal.Amount
		}
		delta, err := (*input.BalanceCents).Sub(currentAmt)
		if err != nil {
			return err
		}
		if delta != 0 {
			if err := saveBalanceAdjustment(ctx, tx, actor.ID, profileID, accountID, current.Currency, refDate, delta); err != nil {
				return err
			}
		}
	}

	if err := financialAudit(ctx, tx, actor.ID,
		profileID, accountID, "account_updated"); err != nil {
		return err
	}

	return tx.Commit()
}

func saveBalanceAdjustment(
	ctx context.Context,
	tx *sql.Tx,
	actorID, profileID, accountID, currency, refDate string,
	delta ledger.Cents,
) error {
	equityID := "system:opening:" + currency

	if _, err := tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id, profile_id, name, currency, kind
        ) VALUES (?, ?, 'Opening equity', ?, 'equity')
        ON CONFLICT(profile_id, id) DO NOTHING
    `, equityID, profileID, currency); err != nil {
		return err
	}

	var kind, eqCurrency string
	if err := tx.QueryRowContext(ctx, `
        SELECT kind, currency FROM ledger_accounts
        WHERE profile_id=? AND id=? AND archived_at IS NULL
    `, profileID, equityID).Scan(&kind, &eqCurrency); err != nil {
		return err
	}
	if kind != "equity" || eqCurrency != currency {
		return accounts.ErrUnavailable
	}

	eventID, err := identity.RandomToken()
	if err != nil {
		return err
	}

	amount := delta
	accountSide := ledger.Debit
	equitySide := ledger.Credit
	if amount < 0 {
		amount, err = amount.Negate()
		if err != nil {
			return err
		}
		accountSide = ledger.Credit
		equitySide = ledger.Debit
	}

	event := ledger.Event{
		ID:             eventID,
		ProfileID:      profileID,
		AuthorID:       actorID,
		OriginID:       accountID,
		IdempotencyKey: "balance_adjust:" + accountID + ":" + eventID,
		EffectiveDate:  refDate,
		RecordedAt:     time.Now().UTC(),
		Postings: []ledger.Posting{
			{
				AccountID: accountID,
				Currency:  currency,
				Side:      accountSide,
				Amount:    amount,
			},
			{
				AccountID: equityID,
				Currency:  currency,
				Side:      equitySide,
				Amount:    amount,
			},
		},
	}

	_, err = saveLedgerEvent(ctx, tx, event)
	return err
}

func (r *AccountsRepository) ArchiveAccount(
	ctx context.Context,
	token, profileID, accountID string,
) error {
	if strings.TrimSpace(accountID) == "" {
		return accounts.ErrInvalidInput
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
		profileID, identity.Delete); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE ledger_accounts SET archived_at=?
        WHERE profile_id=? AND id=?
          AND archived_at IS NULL
          AND EXISTS (
              SELECT 1 FROM financial_accounts f
              WHERE f.profile_id=ledger_accounts.profile_id
                AND f.account_id=ledger_accounts.id
          )
    `, financialNow(), profileID, accountID)

	if err != nil {
		return err
	}
	if err := requireChanged(result); err != nil {
		return err
	}

	if err := financialAudit(ctx, tx, actor.ID,
		profileID, accountID, "account_archived"); err != nil {
		return err
	}

	return tx.Commit()
}
