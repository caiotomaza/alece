CREATE TABLE expenses (
    profile_id TEXT NOT NULL,
    id TEXT NOT NULL,
    name TEXT NOT NULL CHECK(length(trim(name)) > 0),
    kind TEXT NOT NULL
        CHECK(kind IN ('predictable', 'unexpected')),
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    expense_date TEXT NOT NULL CHECK(length(expense_date)=10),
    competence TEXT NOT NULL CHECK(length(competence)=7),
    currency TEXT NOT NULL CHECK(currency='BRL'),
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TEXT NOT NULL,
    PRIMARY KEY(profile_id, id),
    FOREIGN KEY(profile_id) REFERENCES profiles(id)
        ON DELETE RESTRICT
) STRICT;

CREATE INDEX idx_expenses_competence
ON expenses(profile_id, competence);

CREATE TABLE expense_payments (
    profile_id TEXT NOT NULL,
    expense_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    request_hash TEXT NOT NULL CHECK(length(request_hash)=64),
    idempotency_key TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    settled_before_cents INTEGER NOT NULL
        CHECK(settled_before_cents >= 0),
    PRIMARY KEY(profile_id, event_id),
    UNIQUE(profile_id, idempotency_key),
    FOREIGN KEY(profile_id, expense_id)
        REFERENCES expenses(profile_id, id),
    FOREIGN KEY(profile_id, event_id)
        REFERENCES ledger_events(profile_id, id)
) STRICT;

CREATE INDEX idx_expense_payments_expense
ON expense_payments(profile_id, expense_id);

CREATE TRIGGER expense_payment_event_guard
BEFORE INSERT ON expense_payments
BEGIN
    SELECT CASE WHEN NOT EXISTS (
        SELECT 1 FROM ledger_events
        WHERE profile_id=NEW.profile_id
          AND id=NEW.event_id
          AND origin_id=NEW.expense_id
          AND sealed=1
          AND reversal_of IS NULL
    ) THEN RAISE(ABORT, 'invalid payment event') END;

    SELECT CASE WHEN NOT EXISTS (
        SELECT 1 FROM ledger_postings
        WHERE profile_id=NEW.profile_id
          AND event_id=NEW.event_id
          AND position=0
          AND account_id='system:expenses:BRL'
          AND side='debit'
          AND amount_cents=NEW.amount_cents
    ) THEN RAISE(ABORT, 'invalid payment amount') END;
END;

CREATE TRIGGER expense_payment_update_guard
BEFORE UPDATE ON expense_payments
BEGIN
    SELECT RAISE(ABORT, 'immutable payment');
END;

CREATE TRIGGER expense_payment_delete_guard
BEFORE DELETE ON expense_payments
BEGIN
    SELECT RAISE(ABORT, 'immutable payment');
END;