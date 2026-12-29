package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRecurrenceDatabaseIntegrity(t *testing.T) {
	ctx := context.Background()

	db, err := Open(
		ctx, filepath.Join(t.TempDir(), "recurrence.db"),
	)

	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
        INSERT INTO profiles (
            id, name, timezone, created_at
        ) VALUES (
            'p1', 'Personal', 'UTC', '2026-12-21'
        );

        INSERT INTO users (
            id, display_name, username, email,
            password_hash, role, created_at
        ) VALUES (
            'u1', 'Test', 'test',
            'test@example.test', 'fixture',
            'admin', '2026-12-21'
        );
    `)

	if err != nil {
		t.Fatal(err)
	}

	insert := `
        INSERT INTO recurrence_versions (
            profile_id, recurrence_id,
            valid_from, valid_until,
            name, purpose, amount_cents,
            due_day, currency, payment_method,
            payment_reference, created_by, created_at
        ) VALUES (
            'p1', 'internet', ?, ?,
            'Internet', 'Home', 12000,
            31, 'BRL', 'undefined',
            '', 'u1', '2026-12-21'
        )
    `

	if _, err := db.ExecContext(
		ctx, insert, "2026-01", nil,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(
		ctx, insert, "2026-12", nil,
	); err == nil {
		t.Fatal("overlapping version accepted")
	}

	if _, err := db.ExecContext(ctx, `
        UPDATE recurrence_versions
        SET amount_cents = 15000
    `); err == nil {
		t.Fatal("historical amount modified")
	}

	if _, err := db.ExecContext(ctx, `
        UPDATE recurrence_versions
        SET valid_until = '2026-12'
    `); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(
		ctx, insert, "2027-01", nil,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(ctx, `
        DELETE FROM recurrence_versions
    `); err == nil {
		t.Fatal("historical version deleted")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	versions, err := readRecurrences(ctx, tx, "p1")
	if err != nil {
		t.Fatal(err)
	}

	if len(versions) != 2 {
		t.Fatalf("expected two versions: %d", len(versions))
	}

	occurrence, err := versions[0].Generate("2026-02")
	if err != nil {
		t.Fatal(err)
	}

	if occurrence.DueDate != "2026-02-28" {
		t.Fatal("invalid due date")
	}

	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	repository := NewRecurrencesRepository(db)

	if _, err := repository.Generate(
		ctx, "invalid-token", "p1", "2026-02",
	); err == nil {
		t.Fatal("unauthorized generation accepted")
	}

	var count int

	if err := db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM ledger_events
    `).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("recurrence modified financial ledger")
	}
}
