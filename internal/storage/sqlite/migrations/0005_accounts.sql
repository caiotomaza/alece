CREATE TABLE financial_accounts (
    profile_id TEXT NOT NULL,
    account_id TEXT NOT NULL,
    category TEXT NOT NULL
        CHECK(category IN ('bank', 'cash', 'other')),
    owner TEXT NOT NULL CHECK(length(trim(owner)) > 0),
    institution TEXT NOT NULL DEFAULT '',
    opening_balance_cents INTEGER,
    reference_date TEXT NOT NULL
        CHECK(length(reference_date) = 10),
    opening_event_id TEXT,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL,
    CHECK(category <> 'bank' OR length(trim(institution)) > 0),
    CHECK(
        (opening_balance_cents IS NULL AND opening_event_id IS NULL)
        OR
        (opening_balance_cents = 0 AND opening_event_id IS NULL)
        OR
        (opening_balance_cents IS NOT NULL
            AND opening_balance_cents <> 0
            AND opening_event_id IS NOT NULL)
    ),
    PRIMARY KEY(profile_id, account_id),
    FOREIGN KEY(profile_id, account_id)
        REFERENCES ledger_accounts(profile_id, id)
        ON DELETE RESTRICT,
    FOREIGN KEY(profile_id, opening_event_id)
        REFERENCES ledger_events(profile_id, id)
        ON DELETE RESTRICT,
    FOREIGN KEY(created_by)
        REFERENCES users(id)
        ON DELETE RESTRICT
) STRICT;

CREATE TABLE financial_management_audit (
    id INTEGER PRIMARY KEY,
    actor_id TEXT NOT NULL,
    profile_id TEXT NOT NULL,
    account_id TEXT,
    action TEXT NOT NULL CHECK(action IN (
        'profile_created',
        'profile_updated',
        'profile_archived',
        'account_created',
        'account_updated',
        'account_archived'
    )),
    recorded_at TEXT NOT NULL,
    FOREIGN KEY(actor_id) REFERENCES users(id)
        ON DELETE RESTRICT,
    FOREIGN KEY(profile_id) REFERENCES profiles(id)
        ON DELETE RESTRICT,
    FOREIGN KEY(profile_id, account_id)
        REFERENCES ledger_accounts(profile_id, id)
        ON DELETE RESTRICT
) STRICT;

CREATE TRIGGER protect_last_active_profile
BEFORE UPDATE OF archived_at ON profiles
WHEN OLD.archived_at IS NULL
 AND NEW.archived_at IS NOT NULL
 AND NOT EXISTS (
     SELECT 1 FROM profiles
     WHERE id <> OLD.id AND archived_at IS NULL
 )
BEGIN
    SELECT RAISE(ABORT, 'last active profile');
END;

CREATE TRIGGER protect_profile_history
BEFORE DELETE ON profiles
BEGIN
    SELECT RAISE(ABORT, 'profile must be archived');
END;

CREATE TRIGGER protect_financial_account_history
BEFORE DELETE ON financial_accounts
BEGIN
    SELECT RAISE(ABORT, 'financial account must be archived');
END;

CREATE TRIGGER protect_opening_balance
BEFORE UPDATE ON financial_accounts
WHEN NEW.profile_id IS NOT OLD.profile_id
 OR NEW.account_id IS NOT OLD.account_id
 OR NEW.category IS NOT OLD.category
 OR NEW.opening_balance_cents IS NOT OLD.opening_balance_cents
 OR NEW.reference_date IS NOT OLD.reference_date
 OR NEW.opening_event_id IS NOT OLD.opening_event_id
 OR NEW.created_at IS NOT OLD.created_at
 OR NEW.created_by IS NOT OLD.created_by
BEGIN
    SELECT RAISE(ABORT, 'immutable opening balance');
END;

CREATE TRIGGER financial_audit_no_update
BEFORE UPDATE ON financial_management_audit
BEGIN
    SELECT RAISE(ABORT, 'immutable audit record');
END;

CREATE TRIGGER financial_audit_no_delete
BEFORE DELETE ON financial_management_audit
BEGIN
    SELECT RAISE(ABORT, 'immutable audit record');
END;
