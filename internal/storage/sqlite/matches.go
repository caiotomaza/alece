package sqlite

import (
	"alece/internal/identity"
	"context"
)

type CardMatch struct {
	Expense, Recurrence, Purchase, Name, Date string
	Exact, Linked                             bool
}

func (r *RecurrencesRepository) Matches(ctx context.Context, t, p, m string) ([]CardMatch, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.View); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT o.expense_id,o.recurrence_id,coalesce(c.id,''),coalesce(c.name,''),coalesce(c.purchase_date,''),
coalesce(c.purchase_date=x.expense_date AND lower(trim(c.name))=lower(trim(x.name)),0),l.purchase_id IS NOT NULL
FROM recurrence_occurrences o
JOIN recurrence_versions v ON v.profile_id=o.profile_id AND v.recurrence_id=o.recurrence_id AND v.valid_from=o.version_from
JOIN expenses x ON x.profile_id=o.profile_id AND x.id=o.expense_id
LEFT JOIN card_purchases c ON c.profile_id=o.profile_id AND c.card_id=v.payment_reference AND c.amount_cents=v.amount_cents AND c.installments=1 AND substr(c.purchase_date,1,7)=o.competence
AND NOT EXISTS(SELECT 1 FROM ledger_events e WHERE e.profile_id=c.profile_id AND e.reversal_of=c.event_id)
AND NOT EXISTS(SELECT 1 FROM recurrence_card_links z WHERE z.profile_id=c.profile_id AND z.purchase_id=c.id AND (z.recurrence_id<>o.recurrence_id OR z.competence<>o.competence))
LEFT JOIN recurrence_card_links l ON l.profile_id=o.profile_id AND l.recurrence_id=o.recurrence_id AND l.competence=o.competence AND l.purchase_id=c.id
WHERE o.profile_id=? AND o.competence=? AND v.payment_method='card'`, p, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CardMatch{}
	for rows.Next() {
		var x CardMatch
		if err = rows.Scan(&x.Expense, &x.Recurrence, &x.Purchase, &x.Name, &x.Date, &x.Exact, &x.Linked); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
