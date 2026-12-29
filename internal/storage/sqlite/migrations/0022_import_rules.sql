CREATE TABLE IF NOT EXISTS import_rules (
    profile_id TEXT NOT NULL,
    pattern TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_name TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT '',
    account_id TEXT NOT NULL DEFAULT '',
    hits INTEGER NOT NULL DEFAULT 1,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (profile_id, pattern)
) STRICT;

CREATE TABLE IF NOT EXISTS imported_entries (
    profile_id TEXT NOT NULL,
    evidence_id TEXT NOT NULL,
    file_hash TEXT NOT NULL,
    effective_date TEXT NOT NULL,
    amount_cents INTEGER NOT NULL,
    target_type TEXT NOT NULL,
    target_name TEXT NOT NULL,
    applied_at TEXT NOT NULL,
    PRIMARY KEY (profile_id, evidence_id)
) STRICT;
