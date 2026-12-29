CREATE TABLE card_invoice_payments (
    profile_id TEXT NOT NULL,
    invoice_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    idempotency_key TEXT NOT NULL
        CHECK(length(trim(idempotency_key)) > 0),
    request_hash TEXT NOT NULL CHECK(length(request_hash) = 64),
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    invoice_amount_cents INTEGER NOT NULL
        CHECK(invoice_amount_cents > 0),
    paid_before_cents INTEGER NOT NULL
        CHECK(paid_before_cents >= 0),
    PRIMARY KEY(profile_id, event_id),
    UNIQUE(profile_id, idempotency_key),
    CHECK(paid_before_cents <= invoice_amount_cents - amount_cents),
    FOREIGN KEY(profile_id, invoice_id)
        REFERENCES card_invoices(profile_id, id),
    FOREIGN KEY(profile_id, event_id)
        REFERENCES ledger_events(profile_id, id)
) STRICT;

CREATE INDEX card_payments_by_invoice
    ON card_invoice_payments(profile_id, invoice_id);

CREATE TRIGGER card_payment_requires_ledger
BEFORE INSERT ON card_invoice_payments
WHEN NOT EXISTS (
    SELECT 1
    FROM ledger_events e
    JOIN card_invoices i
      ON i.profile_id = NEW.profile_id
     AND i.id = NEW.invoice_id
    JOIN credit_cards c
      ON c.profile_id = i.profile_id
     AND c.id = i.card_id
    JOIN ledger_postings p
      ON p.profile_id = e.profile_id
     AND p.event_id = e.id
    WHERE e.profile_id = NEW.profile_id
      AND e.id = NEW.event_id
      AND e.origin_id = NEW.invoice_id
      AND e.sealed = 1
      AND e.reversal_of IS NULL
      AND p.position = 0
      AND p.account_id = c.liability_account_id
      AND p.side = 'debit'
      AND p.amount_cents = NEW.amount_cents
)
OR EXISTS (
    SELECT 1
    FROM ledger_postings p
    LEFT JOIN financial_accounts f
      ON f.profile_id = p.profile_id
     AND f.account_id = p.account_id
    WHERE p.profile_id = NEW.profile_id
      AND p.event_id = NEW.event_id
      AND p.position > 0
      AND (p.side <> 'credit' OR f.account_id IS NULL)
)
BEGIN
    SELECT RAISE(ABORT, 'invalid invoice payment event');
END;

CREATE TRIGGER card_payment_no_update
BEFORE UPDATE ON card_invoice_payments
BEGIN
    SELECT RAISE(ABORT, 'immutable invoice payment');
END;

CREATE TRIGGER card_payment_no_delete
BEFORE DELETE ON card_invoice_payments
BEGIN
    SELECT RAISE(ABORT, 'immutable invoice payment');
END;