package sqlite

import (
	"context"

	"alece/internal/cards"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func (r *CardsRepository) ListInvoices(
	ctx context.Context,
	token, profileID, cardID string,
) ([]cards.Invoice, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := authorize(
		ctx, tx, token, profileID, identity.View,
	); err != nil {
		return nil, err
	}

	if _, _, err := readCard(
		ctx, tx, profileID, cardID,
	); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT i.id, i.profile_id, i.card_id, i.currency,
               i.competence, i.closing_date, i.due_date,
               SUM(s.amount_cents)
        FROM card_invoices i
        JOIN card_installments s
          ON s.profile_id = i.profile_id
         AND s.invoice_id = i.id
         AND s.card_id = i.card_id
        JOIN card_purchases p
          ON p.profile_id = s.profile_id
         AND p.id = s.purchase_id
        JOIN ledger_events e
          ON e.profile_id = p.profile_id
         AND e.id = p.event_id
         AND e.sealed = 1
        WHERE i.profile_id = ?
          AND i.card_id = ?
          AND NOT EXISTS (
              SELECT 1 FROM ledger_events reversal
              WHERE reversal.profile_id = e.profile_id
                AND reversal.reversal_of = e.id
                AND reversal.sealed = 1
          )
        GROUP BY i.profile_id, i.id
        ORDER BY i.due_date, i.id
    `, profileID, cardID)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]cards.Invoice, 0)

	for rows.Next() {
		var invoice cards.Invoice
		var amount int64

		if err := rows.Scan(
			&invoice.ID, &invoice.ProfileID,
			&invoice.CardID, &invoice.Currency,
			&invoice.Cycle.Competence,
			&invoice.Cycle.ClosingDate,
			&invoice.Cycle.DueDate,
			&amount,
		); err != nil {
			return nil, err
		}

		invoice.Amount = ledger.Cents(amount)

		if err := invoice.Validate(); err != nil {
			return nil, err
		}

		result = append(result, invoice)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}
