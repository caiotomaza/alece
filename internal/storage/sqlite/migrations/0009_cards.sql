CREATE TABLE credit_cards (
    profile_id TEXT NOT NULL,
    id TEXT NOT NULL,
    name TEXT NOT NULL CHECK(length(trim(name)) > 0),
    issuer TEXT NOT NULL CHECK(length(trim(issuer)) > 0),
    currency TEXT NOT NULL CHECK(currency = 'BRL'),
    closing_day INTEGER NOT NULL CHECK(closing_day BETWEEN 1 AND 31),
    due_day INTEGER NOT NULL CHECK(due_day BETWEEN 1 AND 31),
    payment_account_id TEXT,
    liability_account_id TEXT NOT NULL,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    archived_at TEXT,
    PRIMARY KEY(profile_id, id),
    UNIQUE(profile_id, liability_account_id),
    CHECK(closing_day <> due_day),
    FOREIGN KEY(profile_id) REFERENCES profiles(id),
    FOREIGN KEY(created_by) REFERENCES users(id),
    FOREIGN KEY(profile_id, payment_account_id)
        REFERENCES financial_accounts(profile_id, account_id),
    FOREIGN KEY(profile_id, liability_account_id, currency)
        REFERENCES ledger_accounts(profile_id, id, currency)
) STRICT;

CREATE TABLE card_purchases (
    profile_id TEXT NOT NULL,
    id TEXT NOT NULL,
    card_id TEXT NOT NULL,
    name TEXT NOT NULL CHECK(length(trim(name)) > 0),
    purchase_date TEXT NOT NULL CHECK(length(purchase_date) = 10),
    currency TEXT NOT NULL CHECK(currency = 'BRL'),
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    installments INTEGER NOT NULL CHECK(installments BETWEEN 1 AND 120),
    event_id TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL CHECK(length(request_hash) = 64),
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY(profile_id, id),
    UNIQUE(profile_id, id, card_id),
    UNIQUE(profile_id, event_id),
    UNIQUE(profile_id, idempotency_key),
    CHECK(amount_cents >= installments),
    FOREIGN KEY(profile_id, card_id)
        REFERENCES credit_cards(profile_id, id),
    FOREIGN KEY(profile_id, event_id)
        REFERENCES ledger_events(profile_id, id),
    FOREIGN KEY(created_by) REFERENCES users(id)
) STRICT;

CREATE TABLE card_invoices (
    profile_id TEXT NOT NULL,
    id TEXT NOT NULL,
    card_id TEXT NOT NULL,
    competence TEXT NOT NULL CHECK(length(competence) = 7),
    closing_date TEXT NOT NULL CHECK(length(closing_date) = 10),
    due_date TEXT NOT NULL CHECK(length(due_date) = 10),
    currency TEXT NOT NULL CHECK(currency = 'BRL'),
    created_at TEXT NOT NULL,
    PRIMARY KEY(profile_id, id),
    UNIQUE(profile_id, id, card_id),
    UNIQUE(profile_id, card_id, closing_date),
    CHECK(due_date > closing_date),
    FOREIGN KEY(profile_id, card_id)
        REFERENCES credit_cards(profile_id, id)
) STRICT;

CREATE TABLE card_installments (
    profile_id TEXT NOT NULL,
    purchase_id TEXT NOT NULL,
    card_id TEXT NOT NULL,
    invoice_id TEXT NOT NULL,
    installment_number INTEGER NOT NULL CHECK(installment_number > 0),
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    PRIMARY KEY(profile_id, purchase_id, installment_number),
    FOREIGN KEY(profile_id, purchase_id, card_id)
        REFERENCES card_purchases(profile_id, id, card_id),
    FOREIGN KEY(profile_id, invoice_id, card_id)
        REFERENCES card_invoices(profile_id, id, card_id)
) STRICT;

CREATE INDEX card_purchases_by_date
    ON card_purchases(profile_id, card_id, purchase_date);

CREATE INDEX card_invoices_by_due
    ON card_invoices(profile_id, due_date);

CREATE INDEX card_installments_by_invoice
    ON card_installments(profile_id, invoice_id);

CREATE TRIGGER card_purchase_requires_ledger
BEFORE INSERT ON card_purchases
WHEN NOT EXISTS (
    SELECT 1
    FROM ledger_events e
    JOIN credit_cards c
      ON c.profile_id = NEW.profile_id
     AND c.id = NEW.card_id
    JOIN ledger_postings p
      ON p.profile_id = e.profile_id
     AND p.event_id = e.id
    WHERE e.profile_id = NEW.profile_id
      AND e.id = NEW.event_id
      AND e.origin_id = NEW.id
      AND e.author_id = NEW.created_by
      AND e.effective_date = NEW.purchase_date
      AND e.sealed = 1
      AND e.reversal_of IS NULL
      AND p.account_id = c.liability_account_id
      AND p.side = 'credit'
      AND p.amount_cents = NEW.amount_cents
)
BEGIN
    SELECT RAISE(ABORT, 'invalid card purchase ledger event');
END;

CREATE TRIGGER card_installment_limit
BEFORE INSERT ON card_installments
WHEN NEW.installment_number > (
    SELECT installments
    FROM card_purchases
    WHERE profile_id = NEW.profile_id
      AND id = NEW.purchase_id
)
OR NEW.amount_cents + COALESCE((
    SELECT SUM(amount_cents)
    FROM card_installments
    WHERE profile_id = NEW.profile_id
      AND purchase_id = NEW.purchase_id
), 0) > (
    SELECT amount_cents
    FROM card_purchases
    WHERE profile_id = NEW.profile_id
      AND id = NEW.purchase_id
)
BEGIN
    SELECT RAISE(ABORT, 'invalid installment allocation');
END;

CREATE TRIGGER card_purchase_no_update
BEFORE UPDATE ON card_purchases
BEGIN
    SELECT RAISE(ABORT, 'immutable card purchase');
END;

CREATE TRIGGER card_purchase_no_delete
BEFORE DELETE ON card_purchases
BEGIN
    SELECT RAISE(ABORT, 'immutable card purchase');
END;

CREATE TRIGGER card_installment_no_update
BEFORE UPDATE ON card_installments
BEGIN
    SELECT RAISE(ABORT, 'immutable card installment');
END;

CREATE TRIGGER card_installment_no_delete
BEFORE DELETE ON card_installments
BEGIN
    SELECT RAISE(ABORT, 'immutable card installment');
END;

CREATE TRIGGER card_invoice_no_update
BEFORE UPDATE ON card_invoices
BEGIN
    SELECT RAISE(ABORT, 'immutable invoice cycle');
END;

CREATE TRIGGER card_invoice_no_delete
BEFORE DELETE ON card_invoices
BEGIN
    SELECT RAISE(ABORT, 'immutable invoice cycle');
END;

CREATE TRIGGER card_no_delete
BEFORE DELETE ON credit_cards
BEGIN
    SELECT RAISE(ABORT, 'credit cards must be archived');
END;