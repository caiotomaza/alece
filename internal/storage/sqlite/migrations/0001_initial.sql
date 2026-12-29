CREATE TABLE installation_metadata (
    key TEXT PRIMARY KEY NOT NULL,
    value TEXT NOT NULL
) STRICT;

INSERT INTO installation_metadata (key, value)
VALUES ('schema_family', 'alece');