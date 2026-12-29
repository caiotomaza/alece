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
	"alece/internal/ledger"
)

type InvoicePaymentReceipt struct {
	EventID   string                `json:"event_id"`
	InvoiceID string                `json:"invoice_id"`
	Amount    ledger.Cents          `json:"amount_cents"`
	Before    cards.InvoicePosition `json:"before"`
	After     cards.InvoicePosition `json:"after"`
}

func readInvoice(
	ctx context.Context,
	tx *sql.Tx,
	profileID, invoiceID string,
) (cards.Invoice, error) {
	var invoice cards.Invoice
	var amount int64

	err := tx.QueryRowContext(ctx, `
        SELECT i.id, i.profile_id, i.card_id, i.currency,
               i.competence, i.closing_date, i.due_date,
               COALESCE((
                   SELECT SUM(s.amount_cents)
                   FROM card_installments s
                   JOIN card_purchases p
                     ON p.profile_id = s.profile_id
                    AND p.id = s.purchase_id
                   JOIN ledger_events e
                     ON e.profile_id = p.profile_id
                    AND e.id = p.event_id
                    AND e.sealed = 1
                   WHERE s.profile_id = i.profile_id
                     AND s.invoice_id = i.id
                     AND NOT EXISTS (
                         SELECT 1 FROM ledger_events r
                         WHERE r.profile_id = e.profile_id
                           AND r.reversal_of = e.id
                           AND r.sealed = 1
                     )
               ), 0)
        FROM card_invoices i
        WHERE i.profile_id = ? AND i.id = ?
    `, profileID, invoiceID).Scan(
		&invoice.ID, &invoice.ProfileID,
		&invoice.CardID, &invoice.Currency,
		&invoice.Cycle.Competence,
		&invoice.Cycle.ClosingDate,
		&invoice.Cycle.DueDate, &amount,
	)

	if err != nil {
		return invoice, err
	}

	invoice.Amount = ledger.Cents(amount)
	return invoice, nil
}

func invoicePaidAmount(
	ctx context.Context,
	tx *sql.Tx,
	profileID, invoiceID string,
) (ledger.Cents, error) {
	var amount int64

	err := tx.QueryRowContext(ctx, `
        SELECT COALESCE(SUM(p.amount_cents), 0)
        FROM card_invoice_payments p
        JOIN ledger_events e
          ON e.profile_id = p.profile_id
         AND e.id = p.event_id
         AND e.sealed = 1
        WHERE p.profile_id = ?
          AND p.invoice_id = ?
          AND NOT EXISTS (
              SELECT 1 FROM ledger_events r
              WHERE r.profile_id = e.profile_id
                AND r.reversal_of = e.id
                AND r.sealed = 1
          )
    `, profileID, invoiceID).Scan(&amount)

	return ledger.Cents(amount), err
}

func (r *CardsRepository) InvoicePosition(
	ctx context.Context,
	token, profileID, invoiceID string,
) (cards.InvoicePosition, error) {
	var empty cards.InvoicePosition

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	if err := authorize(
		ctx, tx, token, profileID, identity.View,
	); err != nil {
		return empty, err
	}

	invoice, err := readInvoice(ctx, tx, profileID, invoiceID)
	if err != nil {
		return empty, err
	}

	paid, err := invoicePaidAmount(ctx, tx, profileID, invoiceID)
	if err != nil {
		return empty, err
	}

	position, err := invoice.Position(paid)
	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return position, nil
}

func invoicePaymentHash(
	invoiceID string,
	request cards.PaymentRequest,
) (string, error) {
	request.ID = ""

	data, err := json.Marshal(struct {
		InvoiceID string
		Request   cards.PaymentRequest
	}{invoiceID, request})

	if err != nil {
		return "", err
	}

	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

func invoiceReceipt(
	invoice cards.Invoice,
	eventID string,
	before, amount ledger.Cents,
) (InvoicePaymentReceipt, error) {
	var empty InvoicePaymentReceipt

	previous, err := invoice.Position(before)
	if err != nil {
		return empty, err
	}

	paid, err := before.Add(amount)
	if err != nil {
		return empty, err
	}

	after, err := invoice.Position(paid)
	if err != nil {
		return empty, err
	}

	return InvoicePaymentReceipt{
		EventID:   eventID,
		InvoiceID: invoice.ID,
		Amount:    amount,
		Before:    previous,
		After:     after,
	}, nil
}

func (r *CardsRepository) PayInvoice(
	ctx context.Context,
	token, profileID, invoiceID string,
	request cards.PaymentRequest,
) (InvoicePaymentReceipt, error) {
	var empty InvoicePaymentReceipt

	key := strings.TrimSpace(request.IdempotencyKey)

	if key == "" || len(key) > 256 ||
		!validFinancialDate(request.Date) {
		return empty, cards.ErrInvalidPayment
	}

	request.IdempotencyKey = key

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

	request.AuthorID = actor.ID

	hash, err := invoicePaymentHash(invoiceID, request)
	if err != nil {
		return empty, err
	}

	invoice, err := readInvoice(ctx, tx, profileID, invoiceID)
	if err != nil {
		return empty, err
	}

	var existingID, existingHash string
	var amount, historicalTotal, historicalPaid int64

	err = tx.QueryRowContext(ctx, `
        SELECT event_id, request_hash, amount_cents,
               invoice_amount_cents, paid_before_cents
        FROM card_invoice_payments
        WHERE profile_id = ? AND idempotency_key = ?
    `, profileID, key).Scan(
		&existingID, &existingHash, &amount,
		&historicalTotal, &historicalPaid,
	)

	if err == nil {
		if existingHash != hash {
			return empty, ErrIdempotencyConflict
		}

		invoice.Amount = ledger.Cents(historicalTotal)

		receipt, err := invoiceReceipt(
			invoice, existingID,
			ledger.Cents(historicalPaid),
			ledger.Cents(amount),
		)
		if err != nil {
			return empty, err
		}

		if err := tx.Commit(); err != nil {
			return empty, err
		}

		return receipt, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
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
	today := now.In(location).Format("2006-01-02")

	if request.Date > today {
		return empty, cards.ErrInvalidPayment
	}

	// Do not pay obligations before the underlying purchase.
	var laterPurchases int

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM card_installments s
        JOIN card_purchases p
          ON p.profile_id = s.profile_id
         AND p.id = s.purchase_id
        JOIN ledger_events e
          ON e.profile_id = p.profile_id
         AND e.id = p.event_id
         AND e.sealed = 1
        WHERE s.profile_id = ?
          AND s.invoice_id = ?
          AND p.purchase_date > ?
          AND NOT EXISTS (
              SELECT 1 FROM ledger_events r
              WHERE r.profile_id = e.profile_id
                AND r.reversal_of = e.id
                AND r.sealed = 1
          )
    `, profileID, invoiceID, request.Date).Scan(&laterPurchases)

	if err != nil {
		return empty, err
	}

	if laterPurchases != 0 {
		return empty, cards.ErrInvalidPayment
	}

	_, liability, err := readCard(
		ctx, tx, profileID, invoice.CardID,
	)
	if err != nil {
		return empty, err
	}

	paid, err := invoicePaidAmount(ctx, tx, profileID, invoiceID)
	if err != nil {
		return empty, err
	}

	funding := make(map[string]cards.FundingAccount)

	for _, source := range request.Sources {
		var account cards.FundingAccount

		account.ID = source.AccountID
		account.ProfileID = profileID

		err = tx.QueryRowContext(ctx, `
            SELECT a.currency, a.archived_at IS NOT NULL
            FROM financial_accounts f
            JOIN ledger_accounts a
              ON a.profile_id = f.profile_id
             AND a.id = f.account_id
            WHERE f.profile_id = ?
              AND f.account_id = ?
              AND a.kind = 'asset'
        `, profileID, source.AccountID).Scan(
			&account.Currency, &account.Archived,
		)

		if errors.Is(err, sql.ErrNoRows) {
			return empty, cards.ErrInvalidPayment
		}
		if err != nil {
			return empty, err
		}

		balance, err := financialBalanceTx(
			ctx, tx, profileID, source.AccountID, request.Date,
		)
		if err != nil {
			return empty, err
		}

		account.Balance = balance.Amount

		// Conservative historical balance protection.
		var laterMovements int

		err = tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM ledger_postings p
            JOIN ledger_events e
              ON e.profile_id = p.profile_id
             AND e.id = p.event_id
            WHERE p.profile_id = ?
              AND p.account_id = ?
              AND e.sealed = 1
              AND e.effective_date > ?
        `, profileID, source.AccountID,
			request.Date).Scan(&laterMovements)

		if err != nil {
			return empty, err
		}

		if laterMovements != 0 {
			return empty, cards.ErrInvalidPayment
		}

		funding[source.AccountID] = account
	}

	request.ID, err = identity.RandomToken()
	if err != nil {
		return empty, err
	}

	request.IdempotencyKey = "card-payment:" + key

	payment, err := cards.Pay(
		invoice, paid, liability, request,
		funding, now.UTC(),
	)
	if err != nil {
		return empty, err
	}

	eventID, err := saveLedgerEvent(ctx, tx, payment.Event)
	if err != nil {
		return empty, err
	}

	if eventID != request.ID {
		return empty, ErrIdempotencyConflict
	}

	paymentAmount := payment.Event.Postings[0].Amount

	_, err = tx.ExecContext(ctx, `
        INSERT INTO card_invoice_payments (
            profile_id, invoice_id, event_id,
            idempotency_key, request_hash,
            amount_cents, invoice_amount_cents,
            paid_before_cents
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    `, profileID, invoiceID, eventID, key, hash,
		int64(paymentAmount), int64(invoice.Amount), int64(paid))

	if err != nil {
		return empty, err
	}

	receipt := InvoicePaymentReceipt{
		EventID:   eventID,
		InvoiceID: invoiceID,
		Amount:    paymentAmount,
		Before:    payment.Before,
		After:     payment.After,
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return receipt, nil
}
