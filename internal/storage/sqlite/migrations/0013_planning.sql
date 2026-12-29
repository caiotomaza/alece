CREATE TABLE monthly_plans (
 profile_id TEXT NOT NULL REFERENCES profiles(id),
 competence TEXT NOT NULL,
 revision INTEGER NOT NULL,
 author_id TEXT NOT NULL REFERENCES users(id),
 recorded_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 document TEXT NOT NULL CHECK(json_valid(document)),
 PRIMARY KEY(profile_id,competence,revision)
) STRICT;