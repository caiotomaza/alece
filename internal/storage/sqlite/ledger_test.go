package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"alece/internal/ledger"
)

func ledgerFixture(t *testing.T) (
	context.Context,
	*sql.DB,
	*LedgerRepository,
) {
	t.Helper()

	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	_, err := db.ExecContext(ctx, `
        INSERT INTO profiles (
            id, name, timezone, created_at
        ) VALUES
            ('p1', 'Family', 'America/Fortaleza',
             '2026-12-21T00:00:00Z'),
            ('p2', 'Other', 'America/Fortaleza',
             '2026-12-21T00:00:00Z');

        INSERT INTO ledger_accounts (
            id, profile_id, name, currency, kind
        ) VALUES
            ('bank', 'p1', 'Bank', 'BRL', 'asset'),
            ('wallet', 'p1', 'Wallet', 'BRL', 'asset'),
            ('expense', 'p1', 'Expense', 'BRL', 'expense'),
            ('foreign', 'p2', 'Other bank', 'BRL', 'asset');
    `)

	if err != nil {
		t.Fatal(err)
	}

	return ctx, db, NewLedgerRepository(db)
}

func settlement() ledger.Event {
	return ledger.Event{
		ID:             "e1",
		ProfileID:      "p1",
		AuthorID:       "u1",
		OriginID:       "expense-1",
		IdempotencyKey: "key-1",
		EffectiveDate:  "2026-12-21",
		RecordedAt: time.Date(
			2026, 12, 21, 12, 0, 0, 0, time.UTC,
		),
		Postings: []ledger.Posting{
			{
				AccountID: "expense",
				Currency:  "BRL",
				Side:      ledger.Debit,
				Amount:    12000,
			},
			{
				AccountID: "bank",
				Currency:  "BRL",
				Side:      ledger.Credit,
				Amount:    7000,
			},
			{
				AccountID: "wallet",
				Currency:  "BRL",
				Side:      ledger.Credit,
				Amount:    5000,
			},
		},
	}
}

func assertBalance(
	t *testing.T,
	ctx context.Context,
	repo *LedgerRepository,
	account string,
	expected ledger.Cents,
) {
	t.Helper()

	value, err := repo.Balance(ctx, "p1", account)
	if err != nil {
		t.Fatal(err)
	}
	if value != expected {
		t.Fatalf(
			"%s: expected %v, got %v",
			account, expected, value,
		)
	}
}

func TestLedgerSettlement(t *testing.T) {
	ctx, _, repo := ledgerFixture(t)

	if _, err := repo.Save(
		ctx, settlement(),
	); err != nil {
		t.Fatal(err)
	}

	assertBalance(t, ctx, repo, "bank", -7000)
	assertBalance(t, ctx, repo, "wallet", -5000)
	assertBalance(t, ctx, repo, "expense", 12000)
}

func TestLedgerIdempotency(t *testing.T) {
	ctx, db, repo := ledgerFixture(t)
	event := settlement()

	if _, err := repo.Save(ctx, event); err != nil {
		t.Fatal(err)
	}

	event.ID = "retry"
	event.RecordedAt = event.RecordedAt.Add(time.Minute)

	id, err := repo.Save(ctx, event)
	if err != nil || id != "e1" {
		t.Fatalf("retry failed: %s %v", id, err)
	}

	event.Postings[0].Amount = 13000
	event.Postings[1].Amount = 8000

	if _, err := repo.Save(
		ctx, event,
	); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected conflict: %v", err)
	}

	var count int
	err = db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM ledger_events",
	).Scan(&count)

	if err != nil || count != 1 {
		t.Fatal("duplicate event persisted")
	}

	assertBalance(t, ctx, repo, "expense", 12000)
}

func TestLedgerProfileIsolation(t *testing.T) {
	ctx, db, repo := ledgerFixture(t)
	event := settlement()
	event.Postings[1].AccountID = "foreign"

	if _, err := repo.Save(
		ctx, event,
	); !errors.Is(err, ErrAccountUnavailable) {
		t.Fatalf("cross-profile posting accepted: %v", err)
	}

	var count int
	err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM ledger_events",
	).Scan(&count)

	if err != nil || count != 0 {
		t.Fatal("failed event persisted")
	}
}

func TestLedgerReversal(t *testing.T) {
	ctx, _, repo := ledgerFixture(t)
	original := settlement()

	if _, err := repo.Save(ctx, original); err != nil {
		t.Fatal(err)
	}

	reversed, err := ledger.Reverse(
		original,
		ledger.ReversalRequest{
			ID:             "e2",
			AuthorID:       "u1",
			IdempotencyKey: "key-2",
			EffectiveDate:  "2026-12-22",
			RecordedAt:     original.RecordedAt.Add(time.Hour),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Save(ctx, reversed); err != nil {
		t.Fatal(err)
	}

	assertBalance(t, ctx, repo, "bank", 0)
	assertBalance(t, ctx, repo, "wallet", 0)
	assertBalance(t, ctx, repo, "expense", 0)

	reversed.ID = "e3"
	reversed.IdempotencyKey = "key-3"

	if _, err := repo.Save(
		ctx, reversed,
	); !errors.Is(err, ErrReversalConflict) {
		t.Fatalf("duplicate reversal accepted: %v", err)
	}
}

func TestLedgerInvalidReversal(t *testing.T) {
	ctx, _, repo := ledgerFixture(t)
	original := settlement()

	if _, err := repo.Save(ctx, original); err != nil {
		t.Fatal(err)
	}

	reversed := settlement()
	reversed.ID = "e2"
	reversed.IdempotencyKey = "key-2"
	reversed.ReversalOf = original.ID

	if _, err := repo.Save(
		ctx, reversed,
	); !errors.Is(err, ErrReversalConflict) {
		t.Fatalf("non-inverse reversal accepted: %v", err)
	}
}

func TestLedgerImmutableHistory(t *testing.T) {
	ctx, db, repo := ledgerFixture(t)

	if _, err := repo.Save(
		ctx, settlement(),
	); err != nil {
		t.Fatal(err)
	}

	statements := []string{
		`UPDATE ledger_events SET origin_id='changed'`,
		`UPDATE ledger_events SET sealed=0`,
		`DELETE FROM ledger_events`,
		`UPDATE ledger_postings SET amount_cents=1`,
		`DELETE FROM ledger_postings`,
		`INSERT INTO ledger_postings VALUES
            ('p1','e1',3,'bank','BRL','credit',1)`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(
			ctx, statement,
		); err == nil {
			t.Fatalf("history mutation accepted: %s", statement)
		}
	}

	assertBalance(t, ctx, repo, "expense", 12000)
}

func TestLedgerDatabaseBalanceGuard(t *testing.T) {
	ctx, db, _ := ledgerFixture(t)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_events (
            id, profile_id, author_id,
            origin_id, idempotency_key,
            payload_hash, effective_date, recorded_at
        ) VALUES (
            'invalid', 'p1', 'u1',
            'origin', 'invalid-key',
            ?, '2026-12-21', '2026-12-21T00:00:00Z'
        )
    `, "0000000000000000000000000000000000000000000000000000000000000000")

	if err != nil {
		t.Fatal(err)
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_postings VALUES
            ('p1','invalid',0,'expense','BRL','debit',100),
            ('p1','invalid',1,'bank','BRL','credit',99)
    `)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := tx.ExecContext(ctx, `
        UPDATE ledger_events SET sealed=1
        WHERE id='invalid'
    `); err == nil {
		t.Fatal("database accepted unbalanced event")
	}
}

func TestLedgerAtomicRollback(t *testing.T) {
	ctx, db, repo := ledgerFixture(t)

	_, err := db.ExecContext(ctx, `
        CREATE TRIGGER test_failure
        BEFORE INSERT ON ledger_postings
        WHEN NEW.position = 2
        BEGIN
            SELECT RAISE(ABORT, 'simulated failure');
        END;
    `)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Save(
		ctx, settlement(),
	); err == nil {
		t.Fatal("simulated failure was ignored")
	}

	for _, table := range []string{
		"ledger_events",
		"ledger_postings",
	} {
		var count int
		err := db.QueryRowContext(
			ctx, "SELECT COUNT(*) FROM "+table,
		).Scan(&count)

		if err != nil || count != 0 {
			t.Fatalf("partial transaction: %s", table)
		}
	}
}

func TestLedgerArchivedAccount(t *testing.T) {
	ctx, db, repo := ledgerFixture(t)

	_, err := db.ExecContext(ctx, `
        UPDATE ledger_accounts
        SET archived_at = '2026-12-21T00:00:00Z'
        WHERE profile_id='p1' AND id='bank'
    `)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Save(
		ctx, settlement(),
	); !errors.Is(err, ErrAccountUnavailable) {
		t.Fatalf("archived account accepted: %v", err)
	}
}
