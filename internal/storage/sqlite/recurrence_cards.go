package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"alece/internal/expenses"
	"alece/internal/identity"
)

var ErrRecurrenceCardLink = errors.New(
	"invalid recurrence card purchase link",
)

type RecurrenceCardLink struct {
	RecurrenceID string `json:"recurrence_id"`
	Competence   string `json:"competence"`
	PurchaseID   string `json:"purchase_id"`
	Active       bool   `json:"active"`
}

func (r *RecurrencesRepository) LinkCardPurchase(
	ctx context.Context,
	token, profileID, recurrenceID, competence, purchaseID string,
) error {
	if strings.TrimSpace(recurrenceID) == "" ||
		strings.TrimSpace(purchaseID) == "" ||
		!validFinancialDate(competence+"-01") {
		return expenses.ErrInvalidRecurrence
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

	if err := authorize(
		ctx, tx, token, profileID, identity.Edit,
	); err != nil {
		return err
	}

	var existing string

	err = tx.QueryRowContext(ctx, `
        SELECT purchase_id
        FROM recurrence_card_links
        WHERE profile_id = ?
          AND recurrence_id = ?
          AND competence = ?
    `, profileID, recurrenceID, competence).Scan(&existing)

	if err == nil {
		if existing != purchaseID {
			return ErrRecurrenceCardLink
		}
		return tx.Commit()
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var eligible int

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM recurrence_occurrences o
        JOIN recurrence_versions v
          ON v.profile_id = o.profile_id
         AND v.recurrence_id = o.recurrence_id
         AND v.valid_from = o.version_from
        JOIN card_purchases p
          ON p.profile_id = o.profile_id
         AND p.id = ?
        JOIN ledger_events e
          ON e.profile_id = p.profile_id
         AND e.id = p.event_id
        WHERE o.profile_id = ?
          AND o.recurrence_id = ?
          AND o.competence = ?
          AND v.payment_method = 'card'
          AND v.payment_reference = p.card_id
          AND v.currency = p.currency
          AND v.amount_cents = p.amount_cents
          AND p.installments = 1
          AND substr(p.purchase_date, 1, 7) = o.competence
          AND e.sealed = 1
          AND NOT EXISTS (
              SELECT 1 FROM ledger_events reversal
              WHERE reversal.profile_id = e.profile_id
                AND reversal.reversal_of = e.id
                AND reversal.sealed = 1
          )
          AND NOT EXISTS (
              SELECT 1 FROM recurrence_card_links l
              WHERE l.profile_id = p.profile_id
                AND l.purchase_id = p.id
          )
    `, purchaseID, profileID, recurrenceID, competence).Scan(&eligible)

	if err != nil {
		return err
	}

	if eligible != 1 {
		return ErrRecurrenceCardLink
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO recurrence_card_links (
            profile_id, recurrence_id, competence,
            purchase_id, linked_by, linked_at
        ) VALUES (?, ?, ?, ?, ?, ?)
    `, profileID, recurrenceID, competence,
		purchaseID, actor.ID, financialNow())

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *RecurrencesRepository) CardLinks(
	ctx context.Context,
	token, profileID string,
) ([]RecurrenceCardLink, error) {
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

	rows, err := tx.QueryContext(ctx, `
        SELECT l.recurrence_id, l.competence, l.purchase_id,
               NOT EXISTS (
                   SELECT 1 FROM ledger_events reversal
                   WHERE reversal.profile_id = p.profile_id
                     AND reversal.reversal_of = p.event_id
                     AND reversal.sealed = 1
               )
        FROM recurrence_card_links l
        JOIN card_purchases p
          ON p.profile_id = l.profile_id
         AND p.id = l.purchase_id
        WHERE l.profile_id = ?
        ORDER BY l.competence, l.recurrence_id
    `, profileID)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]RecurrenceCardLink, 0)

	for rows.Next() {
		var item RecurrenceCardLink

		if err := rows.Scan(
			&item.RecurrenceID,
			&item.Competence,
			&item.PurchaseID,
			&item.Active,
		); err != nil {
			return nil, err
		}

		result = append(result, item)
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
