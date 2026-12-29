CREATE TABLE recovery_codes (
    user_id TEXT NOT NULL,
    slot INTEGER NOT NULL CHECK(slot BETWEEN 1 AND 6),
    verifier TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    used_at INTEGER,
    CHECK(used_at IS NULL OR used_at >= created_at),
    PRIMARY KEY(user_id, slot),
    FOREIGN KEY(user_id) REFERENCES users(id)
        ON DELETE CASCADE
) STRICT;

CREATE TABLE auth_attempts (
    scope TEXT NOT NULL CHECK(scope IN ('login', 'recovery')),
    subject TEXT NOT NULL,
    window_start INTEGER NOT NULL,
    failures INTEGER NOT NULL CHECK(failures BETWEEN 0 AND 5),
    PRIMARY KEY(scope, subject)
) STRICT;

CREATE INDEX idx_auth_attempts_window
ON auth_attempts(window_start);