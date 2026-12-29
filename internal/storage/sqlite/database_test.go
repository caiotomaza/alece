package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "alece.db")

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var enabled int
	if err := db.QueryRowContext(
		ctx, "PRAGMA foreign_keys",
	).Scan(&enabled); err != nil {
		t.Fatal(err)
	}

	if enabled != 1 {
		t.Fatal("foreign keys must be enabled")
	}

	var mode string
	if err := db.QueryRowContext(
		ctx, "PRAGMA journal_mode",
	).Scan(&mode); err != nil {
		t.Fatal(err)
	}

	if mode != "wal" {
		t.Fatalf("unexpected journal mode: %s", mode)
	}
}

func TestForeignKeyIntegrity(t *testing.T) {
	ctx := context.Background()

	db, err := Open(
		ctx, filepath.Join(t.TempDir(), "alece.db"),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	statements := []string{
		"CREATE TABLE parent (id INTEGER PRIMARY KEY)",
		`CREATE TABLE child (
id INTEGER PRIMARY KEY,
parent_id INTEGER NOT NULL REFERENCES parent(id)
)`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	_, err = db.ExecContext(
		ctx, "INSERT INTO child VALUES (1, 999)",
	)
	if err == nil {
		t.Fatal("invalid foreign key was accepted")
	}
}

func TestPersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "alece.db")

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.ExecContext(
		ctx, "CREATE TABLE sample (value INTEGER NOT NULL)",
	); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(
		ctx, "INSERT INTO sample VALUES (12000)",
	); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	var value int64
	if err := reopened.QueryRowContext(
		ctx, "SELECT value FROM sample",
	).Scan(&value); err != nil {
		t.Fatal(err)
	}

	if value != 12000 {
		t.Fatalf("unexpected value: %d", value)
	}
}

func TestRollback(t *testing.T) {
	ctx := context.Background()

	db, err := Open(
		ctx, filepath.Join(t.TempDir(), "alece.db"),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.ExecContext(
		ctx, "CREATE TABLE sample (value INTEGER NOT NULL)",
	); err != nil {
		t.Fatal(err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(
		ctx, "INSERT INTO sample VALUES (7000)",
	); err != nil {
		t.Fatal(err)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := db.QueryRowContext(
		ctx, "SELECT COUNT(*) FROM sample",
	).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("rollback did not restore database state")
	}
}
