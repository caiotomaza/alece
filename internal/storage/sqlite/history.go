package sqlite

import (
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
	"context"
)

type MovementRow struct {
	Destination            string
	Cash                   ledger.Cents
	ID, Date, Name, Author string
	Amount                 ledger.Cents
	Reversible             bool
}

func (r *MovementsRepository) History(ctx context.Context, token, p, m string) ([]MovementRow, error) {
	if !expenses.ValidCompetence(m) {
		return nil, expenses.ErrInvalidExpense
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, p, identity.View); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT CASE WHEN i.event_id IS NOT NULL OR f.event_id IS NOT NULL OR x.event_id IS NOT NULL OR e.reversal_of IS NOT NULL THEN
(SELECT coalesce(sum(CASE WHEN z.side='debit' THEN z.amount_cents ELSE -z.amount_cents END),0)
 FROM ledger_postings z JOIN financial_accounts a ON a.profile_id=z.profile_id AND a.account_id=z.account_id
 WHERE z.profile_id=e.profile_id AND z.event_id=e.id) ELSE 0 END,
coalesce(t.to_account_id,''),e.id,e.effective_date,
CASE WHEN e.reversal_of IS NOT NULL THEN 'Estorno'
WHEN i.source IS NOT NULL THEN i.source
WHEN t.event_id IS NOT NULL THEN 'Transferência'
WHEN c.event_id IS NOT NULL THEN c.name
WHEN f.event_id IS NOT NULL THEN 'Pagamento de fatura'
WHEN x.event_id IS NOT NULL THEN x.name ELSE 'Saldo inicial' END,
coalesce(u.display_name,'—'),
(SELECT sum(amount_cents) FROM ledger_postings WHERE profile_id=e.profile_id AND event_id=e.id AND side='debit'),
(e.reversal_of IS NULL AND rev.id IS NULL AND coalesce(i.event_id,t.event_id,c.event_id,f.event_id,x.event_id) IS NOT NULL)
FROM ledger_events e
LEFT JOIN users u ON u.id=e.author_id
LEFT JOIN ledger_events rev ON rev.profile_id=e.profile_id AND rev.reversal_of=e.id
LEFT JOIN income_receipts i ON i.profile_id=e.profile_id AND i.event_id=e.id
LEFT JOIN account_transfers t ON t.profile_id=e.profile_id AND t.event_id=e.id
LEFT JOIN card_purchases c ON c.profile_id=e.profile_id AND c.event_id=e.id
LEFT JOIN card_invoice_payments f ON f.profile_id=e.profile_id AND f.event_id=e.id
LEFT JOIN (SELECT pay.profile_id,pay.event_id,ex.name FROM expense_payments pay JOIN expenses ex ON ex.profile_id=pay.profile_id AND ex.id=pay.expense_id) x ON x.profile_id=e.profile_id AND x.event_id=e.id
WHERE e.profile_id=? AND e.sealed=1 AND substr(e.effective_date,1,7)=? ORDER BY e.effective_date DESC,e.recorded_at DESC`, p, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MovementRow{}
	for rows.Next() {
		var v MovementRow
		if err = rows.Scan(&v.Cash, &v.Destination, &v.ID, &v.Date, &v.Name, &v.Author, &v.Amount, &v.Reversible); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
