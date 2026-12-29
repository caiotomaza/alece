ALTER TABLE users ADD COLUMN avatar_path TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN avatar_updated_at TEXT NOT NULL DEFAULT '';

CREATE TABLE audit_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    occurred_at TEXT NOT NULL,
    actor_id TEXT NOT NULL DEFAULT '',
    actor_name TEXT NOT NULL DEFAULT '',
    actor_role TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL CHECK(length(trim(action)) > 0),
    entity_type TEXT NOT NULL DEFAULT '',
    entity_id TEXT NOT NULL DEFAULT '',
    profile_id TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    details_json TEXT NOT NULL DEFAULT '{}',
    outcome TEXT NOT NULL CHECK(outcome IN ('success', 'failure')),
    prev_hash TEXT NOT NULL,
    entry_hash TEXT NOT NULL
) STRICT;

CREATE INDEX idx_audit_logs_occurred_at ON audit_logs(occurred_at DESC, id DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id, occurred_at DESC);
CREATE INDEX idx_audit_logs_action ON audit_logs(action, occurred_at DESC);

CREATE TRIGGER audit_logs_no_update
BEFORE UPDATE ON audit_logs
BEGIN
    SELECT RAISE(ABORT, 'immutable audit log');
END;

CREATE TRIGGER audit_logs_no_delete
BEFORE DELETE ON audit_logs
BEGIN
    SELECT RAISE(ABORT, 'immutable audit log');
END;
