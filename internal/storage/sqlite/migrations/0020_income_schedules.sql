CREATE TABLE income_schedules (
    id TEXT PRIMARY KEY CHECK(length(trim(id)) > 0),
    profile_id TEXT NOT NULL REFERENCES profiles(id),
    source TEXT NOT NULL CHECK(length(trim(source)) > 0),
    account_id TEXT NOT NULL,
    amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
    rule TEXT NOT NULL CHECK(rule IN ('fixed_day', 'fifth_business_day', 'once')),
    start_date TEXT NOT NULL CHECK(length(start_date) = 10),
    day_of_month INTEGER NOT NULL DEFAULT 1 CHECK(day_of_month BETWEEN 1 AND 31),
    active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0, 1)),
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX idx_income_schedules_profile_active
    ON income_schedules(profile_id, active, start_date);

CREATE TABLE income_schedule_events (
    schedule_id TEXT NOT NULL REFERENCES income_schedules(id),
    competence TEXT NOT NULL CHECK(length(competence) = 7),
    status TEXT NOT NULL CHECK(status IN ('received', 'skipped')),
    receipt_event_id TEXT,
    resolved_at TEXT NOT NULL,
    PRIMARY KEY (schedule_id, competence)
) STRICT;
