package sqlite

import (
	"context"
	"database/sql"

	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func (r *ExpensesRepository) MonthlySummary(
	ctx context.Context,
	token string,
	profileID string,
	competence string,
) (expenses.MonthlySummary, error) {
	var empty expenses.MonthlySummary

	if !expenses.ValidCompetence(competence) {
		return empty, expenses.ErrInvalidExpense
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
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
        SELECT id, profile_id, name, coalesce(description, ''), kind, amount_cents,
               expense_date, competence, currency, category,
               funding_id, frequency, installment
        FROM expenses
        WHERE profile_id = ?
          AND competence = ?
          AND NOT (coalesce(series, '') = '' AND stop_month IS NOT NULL)
        ORDER BY expense_date, id
    `, profileID, competence)
	if err != nil {
		return empty, err
	}

	list := make([]expenses.Expense, 0)
	for rows.Next() {
		var e expenses.Expense
		if err := rows.Scan(
			&e.ID, &e.ProfileID, &e.Name, &e.Description, &e.Kind,
			&e.Amount, &e.Date, &e.Competence, &e.Currency,
			&e.Category, &e.FundingID, &e.Frequency, &e.Installment,
		); err != nil {
			rows.Close()
			return empty, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return empty, err
	}
	if err := rows.Close(); err != nil {
		return empty, err
	}

	paymentsByExpense := make(map[string][]expenses.PaymentRecord, len(list))
	settledByExpense := make(map[string]ledger.Cents, len(list))

	if len(list) > 0 {
		pRows, err := tx.QueryContext(ctx, `
            SELECT p.expense_id,
                   p.event_id,
                   le.effective_date,
                   COALESCE(NULLIF(p.description, ''), NULLIF(ex.description, ''), ''),
                   COALESCE(
                       NULLIF(p.account_name, ''),
                       (
                           SELECT a.name
                           FROM ledger_postings lp
                           JOIN ledger_accounts a
                             ON a.profile_id = lp.profile_id
                            AND a.id = lp.account_id
                           WHERE lp.profile_id = p.profile_id
                             AND lp.event_id = p.event_id
                             AND lp.side = 'credit'
                           LIMIT 1
                       ),
                       ''
                   ) AS account_name,
                   p.amount_cents
            FROM expense_payments p
            JOIN expenses ex
              ON ex.profile_id = p.profile_id
             AND ex.id = p.expense_id
            JOIN ledger_events le
              ON le.profile_id = p.profile_id
             AND le.id = p.event_id
            WHERE ex.profile_id = ?
              AND ex.competence = ?
              AND NOT (coalesce(ex.series, '') = '' AND ex.stop_month IS NOT NULL)
              AND le.sealed = 1
              AND NOT EXISTS (
                  SELECT 1 FROM ledger_events rev
                  WHERE rev.profile_id = le.profile_id
                    AND rev.reversal_of = le.id
                    AND rev.sealed = 1
              )
            ORDER BY le.effective_date DESC, p.event_id DESC
        `, profileID, competence)
		if err != nil {
			return empty, err
		}
		for pRows.Next() {
			var expID string
			var rec expenses.PaymentRecord
			if err := pRows.Scan(&expID, &rec.EventID, &rec.Date, &rec.Description, &rec.Account, &rec.Amount); err != nil {
				pRows.Close()
				return empty, err
			}
			nextTotal, err := settledByExpense[expID].Add(rec.Amount)
			if err != nil {
				pRows.Close()
				return empty, err
			}
			settledByExpense[expID] = nextTotal
			paymentsByExpense[expID] = append(paymentsByExpense[expID], rec)
		}
		if err := pRows.Err(); err != nil {
			pRows.Close()
			return empty, err
		}
		if err := pRows.Close(); err != nil {
			return empty, err
		}
	}

	entries := make([]expenses.Entry, 0, len(list))
	for _, expense := range list {
		settled := settledByExpense[expense.ID]
		position, err := expense.Position(settled)
		if err != nil {
			return empty, err
		}
		entries = append(entries, expenses.Entry{
			Expense:  expense,
			Position: position,
			Payments: paymentsByExpense[expense.ID],
		})
	}

	result, err := expenses.Summarize(
		profileID, competence, entries,
	)
	if err != nil {
		return empty, err
	}

	return result, nil
}
