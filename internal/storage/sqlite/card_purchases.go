package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"alece/internal/cards"
	"alece/internal/identity"
)

func cardPurchaseHash(
	purchase cards.Purchase,
	author string,
) (string, error) {
	purchase.ID = ""

	data, err := json.Marshal(struct {
		Purchase cards.Purchase
		Author   string
	}{purchase, author})

	if err != nil {
		return "", err
	}

	digest := sha256.Sum256(data)

	return hex.EncodeToString(digest[:]), nil
}

func (r *CardsRepository) CreatePurchase(
	ctx context.Context,
	token, profileID, cardID, key string,
	input cards.Purchase,
) (cards.Purchase, error) {
	var empty cards.Purchase

	key = strings.TrimSpace(key)

	if key == "" || len(key) > 256 {
		return empty, cards.ErrInvalidPurchase
	}

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	input.ID = id
	input.ProfileID = profileID
	input.CardID = cardID
	input.Name = strings.TrimSpace(input.Name)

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

	hash, err := cardPurchaseHash(input, actor.ID)
	if err != nil {
		return empty, err
	}

	var existingID, existingHash string

	err = tx.QueryRowContext(ctx, `
        SELECT id, request_hash
        FROM card_purchases
        WHERE profile_id = ? AND idempotency_key = ?
    `, profileID, key).Scan(&existingID, &existingHash)

	if err == nil {
		if existingHash != hash {
			return empty, ErrIdempotencyConflict
		}

		input.ID = existingID

		if err := tx.Commit(); err != nil {
			return empty, err
		}

		return input, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}

	card, liability, err := readCard(
		ctx, tx, profileID, cardID,
	)

	if err != nil {
		return empty, err
	}

	installments, err := input.Schedule(card)
	if err != nil {
		return empty, err
	}

	var timezone string

	err = tx.QueryRowContext(ctx, `
        SELECT timezone FROM profiles WHERE id = ?
    `, profileID).Scan(&timezone)

	if err != nil {
		return empty, err
	}

	location, err := time.LoadLocation(timezone)
	if err != nil {
		return empty, err
	}

	now := time.Now()

	if input.Date > now.In(location).Format("2006-01-02") {
		return empty, cards.ErrInvalidPurchase
	}

	const expenseAccount = "system:expenses:BRL"

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts
            (profile_id, id, name, currency, kind)
        VALUES (?, ?, 'Expenses', 'BRL', 'expense')
        ON CONFLICT(profile_id, id) DO NOTHING
    `, profileID, expenseAccount)

	if err != nil {
		return empty, err
	}

	var validAccounts int

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM ledger_accounts
        WHERE profile_id = ?
          AND currency = 'BRL'
          AND archived_at IS NULL
          AND (
              (id = ? AND kind = 'expense')
              OR
              (id = ? AND kind = 'liability')
          )
    `, profileID, expenseAccount, liability).Scan(&validAccounts)

	if err != nil {
		return empty, err
	}

	if validAccounts != 2 {
		return empty, cards.ErrInvalidPurchase
	}

	eventID, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	event, err := input.Event(card, cards.PurchasePosting{
		EventID:            eventID,
		AuthorID:           actor.ID,
		IdempotencyKey:     "card-purchase:" + key,
		ExpenseAccountID:   expenseAccount,
		LiabilityAccountID: liability,
		RecordedAt:         now.UTC(),
	})

	if err != nil {
		return empty, err
	}

	savedID, err := saveLedgerEvent(ctx, tx, event)
	if err != nil {
		return empty, err
	}

	if savedID != eventID {
		return empty, ErrIdempotencyConflict
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO card_purchases (
            profile_id, id, card_id, name, purchase_date,
            currency, amount_cents, installments, event_id,
            idempotency_key, request_hash, created_by, created_at
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `, profileID, input.ID, cardID, input.Name,
		input.Date, input.Currency, int64(input.Amount),
		input.Installments, eventID, key, hash,
		actor.ID, financialNow())

	if err != nil {
		return empty, err
	}

	for _, item := range installments {
		invoiceID, err := identity.RandomToken()
		if err != nil {
			return empty, err
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO card_invoices (
                profile_id, id, card_id, competence,
                closing_date, due_date, currency, created_at
            ) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
            ON CONFLICT(profile_id, card_id, closing_date)
            DO NOTHING
        `, profileID, invoiceID, cardID,
			item.Cycle.Competence,
			item.Cycle.ClosingDate,
			item.Cycle.DueDate,
			input.Currency, financialNow())

		if err != nil {
			return empty, err
		}

		var dueDate, competence string

		err = tx.QueryRowContext(ctx, `
            SELECT id, due_date, competence
            FROM card_invoices
            WHERE profile_id = ?
              AND card_id = ?
              AND closing_date = ?
        `, profileID, cardID,
			item.Cycle.ClosingDate).Scan(
			&invoiceID, &dueDate, &competence,
		)

		if err != nil {
			return empty, err
		}

		if dueDate != item.Cycle.DueDate ||
			competence != item.Cycle.Competence {
			return empty, cards.ErrInvalidInvoice
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO card_installments (
                profile_id, purchase_id, card_id,
                invoice_id, installment_number, amount_cents
            ) VALUES (?, ?, ?, ?, ?, ?)
        `, profileID, input.ID, cardID,
			invoiceID, item.Number, int64(item.Amount))

		if err != nil {
			return empty, err
		}
	}

	var count int
	var total int64

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*), COALESCE(SUM(amount_cents), 0)
        FROM card_installments
        WHERE profile_id = ? AND purchase_id = ?
    `, profileID, input.ID).Scan(&count, &total)

	if err != nil {
		return empty, err
	}

	if count != input.Installments ||
		total != int64(input.Amount) {
		return empty, cards.ErrInvalidPurchase
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return input, nil
}
