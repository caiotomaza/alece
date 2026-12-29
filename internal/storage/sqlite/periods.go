package sqlite

import (
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
	"context"
)

func (r *FinanceRepository) Periods(ctx context.Context, t, p string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.View); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT substr(effective_date,1,7) AS period FROM ledger_events WHERE profile_id=?1 AND sealed=1
UNION SELECT competence FROM expenses WHERE profile_id=?1
UNION SELECT competence FROM income_receipts WHERE profile_id=?1
UNION SELECT competence FROM monthly_plans WHERE profile_id=?1
UNION SELECT competence FROM card_invoices WHERE profile_id=?1
UNION SELECT valid_from FROM recurrence_versions WHERE profile_id=?1 ORDER BY period DESC`, p)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	periods := []string{}
	for rows.Next() {
		var s string
		if err = rows.Scan(&s); err != nil {
			return nil, err
		}
		periods = append(periods, s)
	}
	return periods, rows.Err()
}

type AccountEntry struct {
	ID, Date string
	Amount   ledger.Cents
}

func (r *AccountsRepository) Statement(ctx context.Context, t, p, id, m string) ([]AccountEntry, error) {
	if !expenses.ValidCompetence(m) {
		return nil, expenses.ErrInvalidExpense
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.View); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.id,e.effective_date,CASE WHEN l.side='debit' THEN l.amount_cents ELSE -l.amount_cents END
FROM ledger_events e JOIN ledger_postings l ON e.profile_id=l.profile_id AND e.id=l.event_id
JOIN financial_accounts a ON a.profile_id=l.profile_id AND a.account_id=l.account_id
WHERE e.profile_id=? AND l.account_id=? AND e.sealed=1 AND substr(e.effective_date,1,7)=?
ORDER BY e.effective_date DESC,e.recorded_at DESC`, p, id, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AccountEntry{}
	for rows.Next() {
		var e AccountEntry
		if err = rows.Scan(&e.ID, &e.Date, &e.Amount); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
