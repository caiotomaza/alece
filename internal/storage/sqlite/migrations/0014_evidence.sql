CREATE TABLE statement_evidence(
 profile_id TEXT NOT NULL,
 evidence_id TEXT NOT NULL,
 file_hash TEXT NOT NULL,
 record_number INTEGER NOT NULL,
 account_id TEXT NOT NULL,
 event_id TEXT NOT NULL,
 description TEXT NOT NULL,
 amount_cents INTEGER NOT NULL,
 effective_date TEXT NOT NULL,
 author_id TEXT NOT NULL REFERENCES users(id),
 linked_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(profile_id,evidence_id),
 UNIQUE(profile_id,event_id,account_id),
 FOREIGN KEY(profile_id,event_id) REFERENCES ledger_events(profile_id,id),
 FOREIGN KEY(profile_id,account_id) REFERENCES financial_accounts(profile_id,account_id)
) STRICT;