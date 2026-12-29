ALTER TABLE sessions ADD COLUMN ip_address TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN client_os TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN client_app TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN last_seen_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sessions ADD COLUMN blocked_at INTEGER;

UPDATE sessions SET last_seen_at = created_at WHERE last_seen_at = 0;
