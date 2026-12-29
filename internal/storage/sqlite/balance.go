package sqlite

import (
	"context"
	"database/sql"
	"time"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func validFinancialDate(value string) bool {
	date, err := time.Parse("2006-01-02", value)
	return err == nil && date.Format("2006-01-02") == value
}

// financialBalanceTx calculates a balance without opening
// another database connection or transaction.
func financialBalanceTx(
	ctx context.Context,
	tx *sql.Tx,
	profileID, accountID, date string,
) (accounts.Balance, error) {
	result := accounts.Balance{
		AccountID: accountID,
		AsOf:      date,
	}

	if !validFinancialDate(date) {
		return result, accounts.ErrInvalidInput
	}

	var opening sql.NullInt64
	var reference string

	err := tx.QueryRowContext(ctx, `
        SELECT l.currency, f.opening_balance_cents,
               f.reference_date
        FROM financial_accounts f
        JOIN ledger_accounts l
          ON l.profile_id=f.profile_id
         AND l.id=f.account_id
        WHERE f.profile_id=? AND f.account_id=?
    `, profileID, accountID).Scan(
		&result.Currency, &opening, &reference,
	)

	if err != nil {
		return result, err
	}

	// An unknown opening balance must not become zero.
	if !opening.Valid || date < reference {
		return result, nil
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT p.side, p.amount_cents
        FROM ledger_postings p
        JOIN ledger_events e
          ON e.profile_id=p.profile_id
         AND e.id=p.event_id
        WHERE p.profile_id=?
          AND p.account_id=?
          AND e.sealed=1
          AND e.effective_date<=?
        ORDER BY e.effective_date,
                 e.recorded_at, e.id, p.position
    `, profileID, accountID, date)

	if err != nil {
		return result, err
	}
	defer rows.Close()

	var amount ledger.Cents

	for rows.Next() {
		var side ledger.Side
		var value ledger.Cents

		if err := rows.Scan(&side, &value); err != nil {
			return result, err
		}

		switch side {
		case ledger.Debit:
			amount, err = amount.Add(value)
		case ledger.Credit:
			amount, err = amount.Sub(value)
		default:
			return result, ledger.ErrInvalidPosting
		}

		if err != nil {
			return result, err
		}
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	result.Amount = &amount
	return result, nil
}

func (r *AccountsRepository) Balances(
	ctx context.Context,
	token, profileID, date string,
) (accounts.BalanceSummary, error) {
	var empty accounts.BalanceSummary

	if !validFinancialDate(date) {
		return empty, accounts.ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	if err := authorize(
		ctx, tx, token, profileID, identity.View,
	); err != nil {
		return empty, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT f.account_id
        FROM financial_accounts f
        JOIN ledger_accounts l
          ON l.profile_id=f.profile_id
         AND l.id=f.account_id
        WHERE f.profile_id=?
          AND f.reference_date<=?
          AND (
              l.archived_at IS NULL
              OR substr(l.archived_at,1,10)>?
          )
        ORDER BY f.account_id
    `, profileID, date, date)

	if err != nil {
		return empty, err
	}
	defer rows.Close()

	ids := make([]string, 0)

	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return empty, err
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return empty, err
	}
	if err := rows.Close(); err != nil {
		return empty, err
	}

	balances := make([]accounts.Balance, 0, len(ids))

	for _, id := range ids {
		balance, err := financialBalanceTx(
			ctx, tx, profileID, id, date,
		)
		if err != nil {
			return empty, err
		}

		balances = append(balances, balance)
	}

	result, err := accounts.Summarize(
		profileID, date, balances,
	)
	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return result, nil
}
