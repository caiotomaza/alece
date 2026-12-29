CREATE TABLE recurrence_card_links (
    profile_id TEXT NOT NULL,
    recurrence_id TEXT NOT NULL,
    competence TEXT NOT NULL,
    purchase_id TEXT NOT NULL,
    linked_by TEXT NOT NULL,
    linked_at TEXT NOT NULL,

    PRIMARY KEY(profile_id, recurrence_id, competence),
    UNIQUE(profile_id, purchase_id),

    FOREIGN KEY(profile_id, recurrence_id, competence)
        REFERENCES recurrence_occurrences(
            profile_id, recurrence_id, competence
        ) ON DELETE RESTRICT,

    FOREIGN KEY(profile_id, purchase_id)
        REFERENCES card_purchases(profile_id, id)
        ON DELETE RESTRICT,

    FOREIGN KEY(linked_by)
        REFERENCES users(id) ON DELETE RESTRICT
) STRICT;

CREATE TRIGGER recurrence_card_reference_guard
BEFORE INSERT ON recurrence_versions
WHEN NEW.payment_method = 'card'
AND NOT EXISTS (
    SELECT 1 FROM credit_cards c
    WHERE c.profile_id = NEW.profile_id
      AND c.id = NEW.payment_reference
      AND c.currency = NEW.currency
      AND c.archived_at IS NULL
)
BEGIN
    SELECT RAISE(ABORT, 'invalid recurrence card');
END;

CREATE TRIGGER recurrence_card_link_guard
BEFORE INSERT ON recurrence_card_links
WHEN NOT EXISTS (
    SELECT 1
    FROM recurrence_occurrences o
    JOIN recurrence_versions v
      ON v.profile_id = o.profile_id
     AND v.recurrence_id = o.recurrence_id
     AND v.valid_from = o.version_from
    JOIN card_purchases p
      ON p.profile_id = o.profile_id
     AND p.id = NEW.purchase_id
    JOIN ledger_events e
      ON e.profile_id = p.profile_id
     AND e.id = p.event_id
    WHERE o.profile_id = NEW.profile_id
      AND o.recurrence_id = NEW.recurrence_id
      AND o.competence = NEW.competence
      AND v.payment_method = 'card'
      AND v.payment_reference = p.card_id
      AND v.currency = p.currency
      AND v.amount_cents = p.amount_cents
      AND p.installments = 1
      AND substr(p.purchase_date, 1, 7) = o.competence
      AND e.sealed = 1
      AND NOT EXISTS (
          SELECT 1 FROM ledger_events reversal
          WHERE reversal.profile_id = e.profile_id
            AND reversal.reversal_of = e.id
            AND reversal.sealed = 1
      )
)
BEGIN
    SELECT RAISE(ABORT, 'invalid recurrence card link');
END;

CREATE TRIGGER recurrence_card_link_no_update
BEFORE UPDATE ON recurrence_card_links
BEGIN
    SELECT RAISE(ABORT, 'immutable recurrence card link');
END;

CREATE TRIGGER recurrence_card_link_no_delete
BEFORE DELETE ON recurrence_card_links
BEGIN
    SELECT RAISE(ABORT, 'immutable recurrence card link');
END;