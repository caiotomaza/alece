CREATE TABLE profiles (
    id TEXT PRIMARY KEY NOT NULL
        CHECK(length(trim(id)) > 0),
    name TEXT NOT NULL
        CHECK(length(trim(name)) > 0),
    timezone TEXT NOT NULL
        CHECK(length(trim(timezone)) > 0),
    created_at TEXT NOT NULL,
    archived_at TEXT
) STRICT;

CREATE TABLE ledger_accounts (
    id TEXT NOT NULL,
    profile_id TEXT NOT NULL,
    name TEXT NOT NULL
        CHECK(length(trim(name)) > 0),
    currency TEXT NOT NULL DEFAULT 'BRL'
        CHECK(currency GLOB '[A-Z][A-Z][A-Z]'),
    kind TEXT NOT NULL
        CHECK(kind IN (
            'asset',
            'liability',
            'equity',
            'income',
            'expense'
        )),
    archived_at TEXT,
    PRIMARY KEY(profile_id, id),
    UNIQUE(profile_id, id, currency),
    FOREIGN KEY(profile_id)
        REFERENCES profiles(id)
        ON DELETE RESTRICT
) STRICT;

CREATE TABLE ledger_events (
    id TEXT NOT NULL,
    profile_id TEXT NOT NULL,
    author_id TEXT NOT NULL
        CHECK(length(trim(author_id)) > 0),
    origin_id TEXT NOT NULL
        CHECK(length(trim(origin_id)) > 0),
    idempotency_key TEXT NOT NULL
        CHECK(length(trim(idempotency_key)) > 0),
    payload_hash TEXT NOT NULL
        CHECK(length(payload_hash) = 64),
    effective_date TEXT NOT NULL
        CHECK(length(effective_date) = 10),
    recorded_at TEXT NOT NULL,
    reversal_of TEXT,
    sealed INTEGER NOT NULL DEFAULT 0
        CHECK(sealed IN (0, 1)),
    PRIMARY KEY(profile_id, id),
    UNIQUE(profile_id, idempotency_key),
    UNIQUE(profile_id, reversal_of),
    CHECK(reversal_of IS NULL OR reversal_of <> id),
    FOREIGN KEY(profile_id)
        REFERENCES profiles(id)
        ON DELETE RESTRICT,
    FOREIGN KEY(profile_id, reversal_of)
        REFERENCES ledger_events(profile_id, id)
        ON DELETE RESTRICT
) STRICT;

CREATE TABLE ledger_postings (
    profile_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    position INTEGER NOT NULL
        CHECK(position >= 0),
    account_id TEXT NOT NULL,
    currency TEXT NOT NULL,
    side TEXT NOT NULL
        CHECK(side IN ('debit', 'credit')),
    amount_cents INTEGER NOT NULL
        CHECK(amount_cents > 0),
    PRIMARY KEY(profile_id, event_id, position),
    FOREIGN KEY(profile_id, event_id)
        REFERENCES ledger_events(profile_id, id)
        ON DELETE RESTRICT,
    FOREIGN KEY(profile_id, account_id, currency)
        REFERENCES ledger_accounts(profile_id, id, currency)
        ON DELETE RESTRICT
) STRICT;

CREATE INDEX idx_ledger_events_date
ON ledger_events(profile_id, effective_date);

CREATE INDEX idx_ledger_events_origin
ON ledger_events(profile_id, origin_id);

CREATE INDEX idx_ledger_postings_account
ON ledger_postings(profile_id, account_id, currency);

CREATE TRIGGER ledger_event_insert_guard
BEFORE INSERT ON ledger_events
WHEN NEW.sealed <> 0
BEGIN
    SELECT RAISE(ABORT, 'event must start unsealed');
END;

CREATE TRIGGER ledger_event_seal_guard
BEFORE UPDATE OF sealed ON ledger_events
WHEN OLD.sealed = 0 AND NEW.sealed = 1
BEGIN
    SELECT CASE WHEN (
        SELECT COUNT(*)
        FROM ledger_postings
        WHERE profile_id = NEW.profile_id
          AND event_id = NEW.id
    ) < 2
    THEN RAISE(ABORT, 'insufficient postings') END;

    SELECT CASE WHEN EXISTS (
        SELECT currency
        FROM ledger_postings
        WHERE profile_id = NEW.profile_id
          AND event_id = NEW.id
        GROUP BY currency
        HAVING
            SUM(CASE WHEN side = 'debit'
                THEN amount_cents ELSE 0 END)
            <>
            SUM(CASE WHEN side = 'credit'
                THEN amount_cents ELSE 0 END)
    )
    THEN RAISE(ABORT, 'unbalanced event') END;
END;

CREATE TRIGGER ledger_event_update_guard
BEFORE UPDATE ON ledger_events
WHEN OLD.sealed = 1
    OR NEW.sealed <> 1
    OR NEW.id IS NOT OLD.id
    OR NEW.profile_id IS NOT OLD.profile_id
    OR NEW.author_id IS NOT OLD.author_id
    OR NEW.origin_id IS NOT OLD.origin_id
    OR NEW.idempotency_key IS NOT OLD.idempotency_key
    OR NEW.payload_hash IS NOT OLD.payload_hash
    OR NEW.effective_date IS NOT OLD.effective_date
    OR NEW.recorded_at IS NOT OLD.recorded_at
    OR NEW.reversal_of IS NOT OLD.reversal_of
BEGIN
    SELECT RAISE(ABORT, 'immutable financial event');
END;

CREATE TRIGGER ledger_event_delete_guard
BEFORE DELETE ON ledger_events
WHEN OLD.sealed = 1
BEGIN
    SELECT RAISE(ABORT, 'immutable financial event');
END;

CREATE TRIGGER ledger_posting_insert_guard
BEFORE INSERT ON ledger_postings
WHEN EXISTS (
    SELECT 1 FROM ledger_events
    WHERE profile_id = NEW.profile_id
      AND id = NEW.event_id
      AND sealed = 1
)
BEGIN
    SELECT RAISE(ABORT, 'event already sealed');
END;

CREATE TRIGGER ledger_posting_update_guard
BEFORE UPDATE ON ledger_postings
BEGIN
    SELECT RAISE(ABORT, 'immutable posting');
END;

CREATE TRIGGER ledger_posting_delete_guard
BEFORE DELETE ON ledger_postings
BEGIN
    SELECT RAISE(ABORT, 'immutable posting');
END;