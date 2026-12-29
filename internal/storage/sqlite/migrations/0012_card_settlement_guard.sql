CREATE TRIGGER card_recurrence_no_direct_payment
BEFORE INSERT ON expense_payments
WHEN EXISTS (
    SELECT 1
    FROM recurrence_occurrences o
    JOIN recurrence_versions v
      ON v.profile_id = o.profile_id
     AND v.recurrence_id = o.recurrence_id
     AND v.valid_from = o.version_from
    WHERE o.profile_id = NEW.profile_id
      AND o.expense_id = NEW.expense_id
      AND v.payment_method = 'card'
)
BEGIN
    SELECT RAISE(
        ABORT,
        'card recurrence must be settled through its invoice'
    );
END;

CREATE TRIGGER card_recurrence_no_expense_posting
BEFORE INSERT ON ledger_events
WHEN NEW.reversal_of IS NULL
AND EXISTS (
    SELECT 1
    FROM recurrence_occurrences o
    JOIN recurrence_versions v
      ON v.profile_id = o.profile_id
     AND v.recurrence_id = o.recurrence_id
     AND v.valid_from = o.version_from
    WHERE o.profile_id = NEW.profile_id
      AND o.expense_id = NEW.origin_id
      AND v.payment_method = 'card'
)
BEGIN
    SELECT RAISE(
        ABORT,
        'card recurrence cannot create direct expense posting'
    );
END;