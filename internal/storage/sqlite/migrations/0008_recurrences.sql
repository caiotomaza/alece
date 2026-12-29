CREATE TABLE recurrence_versions (
    profile_id TEXT NOT NULL,
    recurrence_id TEXT NOT NULL,
    valid_from TEXT NOT NULL CHECK(length(valid_from) = 7),
    valid_until TEXT,
    name TEXT NOT NULL CHECK(length(trim(name)) > 0),
    purpose TEXT NOT NULL CHECK(length(trim(purpose)) > 0),
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    due_day INTEGER NOT NULL CHECK(due_day BETWEEN 1 AND 31),
    currency TEXT NOT NULL CHECK(currency = 'BRL'),
    payment_method TEXT NOT NULL
        CHECK(payment_method IN ('account','card','undefined')),
    payment_reference TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY(profile_id, recurrence_id, valid_from),
    FOREIGN KEY(profile_id) REFERENCES profiles(id)
        ON DELETE RESTRICT,
    FOREIGN KEY(created_by) REFERENCES users(id)
        ON DELETE RESTRICT,
    CHECK(valid_until IS NULL OR
        (length(valid_until) = 7 AND valid_until >= valid_from)),
    CHECK(
        (payment_method = 'undefined' AND payment_reference = '')
        OR
        (payment_method IN ('account','card')
            AND length(trim(payment_reference)) > 0)
    )
) STRICT;

CREATE INDEX recurrence_versions_period
ON recurrence_versions(profile_id, valid_from, valid_until);

CREATE TABLE recurrence_occurrences (
    profile_id TEXT NOT NULL,
    recurrence_id TEXT NOT NULL,
    competence TEXT NOT NULL CHECK(length(competence) = 7),
    version_from TEXT NOT NULL,
    expense_id TEXT NOT NULL,
    generated_by TEXT NOT NULL,
    generated_at TEXT NOT NULL,
    PRIMARY KEY(profile_id, recurrence_id, competence),
    UNIQUE(profile_id, expense_id),
    FOREIGN KEY(profile_id, recurrence_id, version_from)
        REFERENCES recurrence_versions(
            profile_id, recurrence_id, valid_from
        ) ON DELETE RESTRICT,
    FOREIGN KEY(profile_id, expense_id)
        REFERENCES expenses(profile_id, id)
        ON DELETE RESTRICT,
    FOREIGN KEY(generated_by) REFERENCES users(id)
        ON DELETE RESTRICT
) STRICT;

CREATE TRIGGER recurrence_no_overlap
BEFORE INSERT ON recurrence_versions
WHEN EXISTS (
    SELECT 1
    FROM recurrence_versions AS previous
    WHERE previous.profile_id = NEW.profile_id
      AND previous.recurrence_id = NEW.recurrence_id
      AND (
          previous.valid_until IS NULL
          OR previous.valid_until >= NEW.valid_from
      )
      AND (
          NEW.valid_until IS NULL
          OR NEW.valid_until >= previous.valid_from
      )
)
BEGIN
    SELECT RAISE(ABORT, 'overlapping recurrence versions');
END;

CREATE TRIGGER recurrence_version_update_guard
BEFORE UPDATE ON recurrence_versions
WHEN NOT (
    NEW.profile_id = OLD.profile_id
    AND NEW.recurrence_id = OLD.recurrence_id
    AND NEW.valid_from = OLD.valid_from
    AND NEW.name = OLD.name
    AND NEW.purpose = OLD.purpose
    AND NEW.amount_cents = OLD.amount_cents
    AND NEW.due_day = OLD.due_day
    AND NEW.currency = OLD.currency
    AND NEW.payment_method = OLD.payment_method
    AND NEW.payment_reference = OLD.payment_reference
    AND NEW.created_by = OLD.created_by
    AND NEW.created_at = OLD.created_at
    AND NEW.valid_until IS NOT NULL
    AND (
        OLD.valid_until IS NULL
        OR NEW.valid_until < OLD.valid_until
    )
    AND NOT EXISTS (
        SELECT 1 FROM recurrence_occurrences AS occurrence
        WHERE occurrence.profile_id = OLD.profile_id
          AND occurrence.recurrence_id = OLD.recurrence_id
          AND occurrence.version_from = OLD.valid_from
          AND occurrence.competence > NEW.valid_until
    )
)
BEGIN
    SELECT RAISE(ABORT, 'immutable recurrence history');
END;

CREATE TRIGGER recurrence_version_no_delete
BEFORE DELETE ON recurrence_versions
BEGIN
    SELECT RAISE(ABORT, 'immutable recurrence history');
END;

CREATE TRIGGER recurrence_occurrence_no_update
BEFORE UPDATE ON recurrence_occurrences
BEGIN
    SELECT RAISE(ABORT, 'immutable recurrence occurrence');
END;

CREATE TRIGGER recurrence_occurrence_no_delete
BEFORE DELETE ON recurrence_occurrences
BEGIN
    SELECT RAISE(ABORT, 'immutable recurrence occurrence');
END;