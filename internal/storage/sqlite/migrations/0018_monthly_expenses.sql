ALTER TABLE expenses ADD COLUMN series TEXT;
ALTER TABLE expenses ADD COLUMN stop_month TEXT;
UPDATE expenses SET series=id,frequency='Mensal'
 WHERE kind='predictable' AND category IN ('Essential','Strategic','Optional')
 AND NOT EXISTS (SELECT 1 FROM recurrence_occurrences o WHERE o.profile_id=expenses.profile_id AND o.expense_id=expenses.id);
CREATE UNIQUE INDEX expense_series_month ON expenses(profile_id,series,competence);
