CREATE TABLE users (
    id TEXT PRIMARY KEY NOT NULL,
    display_name TEXT NOT NULL
        CHECK(length(trim(display_name)) > 0),
    username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    email TEXT NOT NULL COLLATE NOCASE UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL
        CHECK(role IN ('admin', 'common')),
    created_at TEXT NOT NULL,
    disabled_at TEXT,
    credential_version INTEGER NOT NULL DEFAULT 1
        CHECK(credential_version > 0)
) STRICT;

CREATE TABLE installation_state (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    initialized_at TEXT NOT NULL
) STRICT;

CREATE TABLE profile_permissions (
    user_id TEXT NOT NULL,
    profile_id TEXT NOT NULL,
    can_view INTEGER NOT NULL CHECK(can_view IN (0, 1)),
    can_edit INTEGER NOT NULL CHECK(can_edit IN (0, 1)),
    can_delete INTEGER NOT NULL CHECK(can_delete IN (0, 1)),
    CHECK(can_view = 1 OR (can_edit = 0 AND can_delete = 0)),
    PRIMARY KEY(user_id, profile_id),
    FOREIGN KEY(user_id) REFERENCES users(id)
        ON DELETE CASCADE,
    FOREIGN KEY(profile_id) REFERENCES profiles(id)
        ON DELETE CASCADE
) STRICT;

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY NOT NULL
        CHECK(length(token_hash) = 64),
    user_id TEXT NOT NULL,
    credential_version INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    CHECK(expires_at > created_at),
    FOREIGN KEY(user_id) REFERENCES users(id)
        ON DELETE CASCADE
) STRICT;

CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expiration ON sessions(expires_at);

CREATE TRIGGER protect_last_admin_update
BEFORE UPDATE OF role, disabled_at ON users
WHEN OLD.role = 'admin'
 AND OLD.disabled_at IS NULL
 AND (NEW.role <> 'admin' OR NEW.disabled_at IS NOT NULL)
 AND NOT EXISTS (
     SELECT 1 FROM users
     WHERE role = 'admin'
       AND disabled_at IS NULL
       AND id <> OLD.id
 )
BEGIN
    SELECT RAISE(ABORT, 'last administrator');
END;

CREATE TRIGGER protect_last_admin_delete
BEFORE DELETE ON users
WHEN OLD.role = 'admin'
 AND OLD.disabled_at IS NULL
 AND NOT EXISTS (
     SELECT 1 FROM users
     WHERE role = 'admin'
       AND disabled_at IS NULL
       AND id <> OLD.id
 )
BEGIN
    SELECT RAISE(ABORT, 'last administrator');
END;

CREATE TRIGGER protect_installation_state
BEFORE DELETE ON installation_state
BEGIN
    SELECT RAISE(ABORT, 'installation already initialized');
END;