package sqlite

import (
	"alece/internal/identity"
	"alece/internal/ledger"
	"context"
)

type LastIncome struct {
	Month  string
	Amount ledger.Cents
}

func (r *FinanceRepository) LastIncome(ctx context.Context, t, p string) (LastIncome, error) {
	var result LastIncome
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.View); err != nil {
		return result, err
	}
	const active = ` FROM income_receipts i JOIN ledger_events e ON e.profile_id=i.profile_id AND e.id=i.event_id WHERE i.profile_id=? AND e.sealed=1 AND NOT EXISTS(SELECT 1 FROM ledger_events rev WHERE rev.profile_id=e.profile_id AND rev.reversal_of=e.id AND rev.sealed=1)`
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(max(i.competence),'')"+active, p).Scan(&result.Month); err != nil {
		return result, err
	}
	result.Amount, err = financeSum(ctx, tx, "SELECT i.amount_cents"+active+" AND i.competence=?", p, result.Month)
	return result, err
}
