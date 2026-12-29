CREATE TABLE income_receipts (
    profile_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    source TEXT NOT NULL CHECK(length(trim(source)) > 0),
    competence TEXT NOT NULL CHECK(length(competence) = 7),
    account_id TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL CHECK(length(request_hash) = 64),
    PRIMARY KEY(profile_id, event_id),
    UNIQUE(profile_id, idempotency_key),
    FOREIGN KEY(profile_id, event_id)
        REFERENCES ledger_events(profile_id, id),
    FOREIGN KEY(profile_id, account_id)
        REFERENCES financial_accounts(profile_id, account_id)
) STRICT;

CREATE TABLE account_transfers (
    profile_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    from_account_id TEXT NOT NULL,
    to_account_id TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL CHECK(length(request_hash) = 64),
    CHECK(from_account_id <> to_account_id),
    PRIMARY KEY(profile_id, event_id),
    UNIQUE(profile_id, idempotency_key),
    FOREIGN KEY(profile_id, event_id)
        REFERENCES ledger_events(profile_id, id),
    FOREIGN KEY(profile_id, from_account_id)
        REFERENCES financial_accounts(profile_id, account_id),
    FOREIGN KEY(profile_id, to_account_id)
        REFERENCES financial_accounts(profile_id, account_id)
) STRICT;

CREATE INDEX income_receipts_competence
    ON income_receipts(profile_id, competence);

CREATE TRIGGER income_receipts_no_update
BEFORE UPDATE ON income_receipts
BEGIN
    SELECT RAISE(ABORT, 'immutable income receipt');
END;

CREATE TRIGGER income_receipts_no_delete
BEFORE DELETE ON income_receipts
BEGIN
    SELECT RAISE(ABORT, 'immutable income receipt');
END;

CREATE TRIGGER account_transfers_no_update
BEFORE UPDATE ON account_transfers
BEGIN
    SELECT RAISE(ABORT, 'immutable transfer');
END;

CREATE TRIGGER account_transfers_no_delete
BEFORE DELETE ON account_transfers
BEGIN
    SELECT RAISE(ABORT, 'immutable transfer');
END;