package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"alece/internal/cards"
	"alece/internal/identity"
)

type CardsRepository struct {
	db *sql.DB
}

func NewCardsRepository(db *sql.DB) *CardsRepository {
	return &CardsRepository{db: db}
}

func (r *CardsRepository) CreateCard(
	ctx context.Context,
	token, profileID string,
	input cards.Card,
) (cards.Card, error) {
	var empty cards.Card

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	input.ID = id
	input.ProfileID = profileID
	input.Name = strings.TrimSpace(input.Name)
	input.Issuer = strings.TrimSpace(input.Issuer)
	input.PaymentAccountID = strings.TrimSpace(input.PaymentAccountID)
	input.Archived = false

	if err := input.Validate(); err != nil {
		return empty, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}

	if err := authorize(
		ctx, tx, token, profileID, identity.Edit,
	); err != nil {
		return empty, err
	}

	var paymentAccount any

	if input.PaymentAccountID != "" {
		var exists int

		err = tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM financial_accounts f
            JOIN ledger_accounts a
              ON a.profile_id = f.profile_id
             AND a.id = f.account_id
            WHERE f.profile_id = ?
              AND f.account_id = ?
              AND a.currency = ?
              AND a.kind = 'asset'
              AND a.archived_at IS NULL
        `, profileID, input.PaymentAccountID,
			input.Currency).Scan(&exists)

		if err != nil {
			return empty, err
		}

		if exists != 1 {
			return empty, cards.ErrInvalidCard
		}

		paymentAccount = input.PaymentAccountID
	}

	liability := "system:card:" + id

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts
            (profile_id, id, name, currency, kind)
        VALUES (?, ?, ?, ?, 'liability')
    `, profileID, liability, input.Name, input.Currency)

	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO credit_cards (
            profile_id, id, name, issuer, currency,
            closing_day, due_day, payment_account_id,
            liability_account_id, created_by, created_at
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `, profileID, id, input.Name, input.Issuer,
		input.Currency, input.ClosingDay, input.DueDay,
		paymentAccount, liability, actor.ID, financialNow())

	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return input, nil
}

func readCard(
	ctx context.Context,
	tx *sql.Tx,
	profileID, cardID string,
) (cards.Card, string, error) {
	var card cards.Card
	var liability string

	err := tx.QueryRowContext(ctx, `
        SELECT id, profile_id, name, issuer, currency,
               closing_day, due_day,
               COALESCE(payment_account_id, ''),
               archived_at IS NOT NULL,
               liability_account_id
        FROM credit_cards
        WHERE profile_id = ? AND id = ?
    `, profileID, cardID).Scan(
		&card.ID, &card.ProfileID,
		&card.Name, &card.Issuer, &card.Currency,
		&card.ClosingDay, &card.DueDay,
		&card.PaymentAccountID, &card.Archived,
		&liability,
	)

	return card, liability, err
}

func (r *CardsRepository) ListCards(
	ctx context.Context,
	token, profileID string,
	includeArchived bool,
) ([]cards.Card, error) {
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
        SELECT id, profile_id, name, issuer, currency,
               closing_day, due_day,
               COALESCE(payment_account_id, ''),
               archived_at IS NOT NULL
        FROM credit_cards
        WHERE profile_id = ?
          AND (? OR archived_at IS NULL)
        ORDER BY name, id
    `, profileID, includeArchived)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]cards.Card, 0)

	for rows.Next() {
		var card cards.Card

		if err := rows.Scan(
			&card.ID, &card.ProfileID,
			&card.Name, &card.Issuer, &card.Currency,
			&card.ClosingDay, &card.DueDay,
			&card.PaymentAccountID, &card.Archived,
		); err != nil {
			return nil, err
		}

		result = append(result, card)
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
