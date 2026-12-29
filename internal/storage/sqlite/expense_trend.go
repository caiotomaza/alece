package sqlite

import (
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
	"context"
)

type TrendItem struct {
	Month, ID, Name, Category, Frequency, Installment, Account, Date, CreatedAt string
	Amount                                                                      ledger.Cents
}

// A linked forecast is replaced by the actual installments in their invoice months.
func (r *ExpensesRepository) Trend(ctx context.Context, token, profile, month string) ([]TrendItem, error) {
	if !expenses.ValidCompetence(month) {
		return nil, expenses.ErrInvalidExpense
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profile, identity.View); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `
 SELECT e.competence,e.id,e.name,CASE WHEN e.kind='unexpected' THEN 'Unexpected' ELSE e.category END,
 CASE WHEN o.expense_id IS NOT NULL THEN coalesce(nullif(trim(e.frequency), ''), 'Mensal') ELSE e.frequency END,e.installment,coalesce(a.name,''),e.amount_cents,e.expense_date,e.created_at
 FROM expenses e
 LEFT JOIN ledger_accounts a ON a.profile_id=e.profile_id AND a.id=e.funding_id
 LEFT JOIN recurrence_occurrences o ON o.profile_id=e.profile_id AND o.expense_id=e.id
 LEFT JOIN recurrence_card_links l ON l.profile_id=o.profile_id AND l.recurrence_id=o.recurrence_id AND l.competence=o.competence
 WHERE e.profile_id=?1 AND e.competence BETWEEN ?2 AND ?3 AND l.purchase_id IS NULL
 AND NOT (coalesce(e.series, '') = '' AND e.stop_month IS NOT NULL)
 UNION ALL
 SELECT i.competence,p.id,p.name,coalesce(e.category,''),'',
 CASE WHEN p.installments>1 THEN s.installment_number||'/'||p.installments ELSE '' END,c.name,s.amount_cents,v.effective_date,v.recorded_at
 FROM card_installments s
 JOIN card_invoices i ON i.profile_id=s.profile_id AND i.id=s.invoice_id
 JOIN credit_cards c ON c.profile_id=s.profile_id AND c.id=s.card_id
 JOIN card_purchases p ON p.profile_id=s.profile_id AND p.id=s.purchase_id
 JOIN ledger_events v ON v.profile_id=p.profile_id AND v.id=p.event_id AND v.sealed=1
 LEFT JOIN recurrence_card_links l ON l.profile_id=p.profile_id AND l.purchase_id=p.id
 LEFT JOIN recurrence_occurrences o ON o.profile_id=l.profile_id AND o.recurrence_id=l.recurrence_id AND o.competence=l.competence
 LEFT JOIN expenses e ON e.profile_id=o.profile_id AND e.id=o.expense_id
 WHERE s.profile_id=?1 AND i.competence BETWEEN ?2 AND ?3
 AND NOT EXISTS (SELECT 1 FROM ledger_events r WHERE r.profile_id=v.profile_id AND r.reversal_of=v.id AND r.sealed=1)
 ORDER BY 1,9 DESC,10 DESC,2 DESC`, profile, month[:4]+"-01", month[:4]+"-12")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []TrendItem{}
	for rows.Next() {
		var item TrendItem
		if err = rows.Scan(&item.Month, &item.ID, &item.Name, &item.Category, &item.Frequency, &item.Installment, &item.Account, &item.Amount, &item.Date, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
