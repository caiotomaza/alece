package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func migrationTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := Open(
		context.Background(),
		filepath.Join(t.TempDir(), "alece.db"),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMigrationIdempotency(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	for i := 0; i < 3; i++ {
		if err := Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}

	var count int
	if err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM schema_migrations",
	).Scan(&count); err != nil {
		t.Fatal(err)
	}

	migrations, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	if count != len(migrations) {
		t.Fatalf("unexpected migration count: got %d, want %d", count, len(migrations))
	}

	var family string
	if err := db.QueryRowContext(ctx,
		"SELECT value FROM installation_metadata WHERE key='schema_family'",
	).Scan(&family); err != nil {
		t.Fatal(err)
	}

	if family != "alece" {
		t.Fatal("invalid installation metadata")
	}
}

func TestMigrationRollback(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	source := fstest.MapFS{
		"migrations/0001_valid.sql": {
			Data: []byte("CREATE TABLE example (id INTEGER PRIMARY KEY);"),
		},
		"migrations/0002_invalid.sql": {
			Data: []byte("INVALID SQL STATEMENT;"),
		},
	}

	if err := migrate(ctx, db, source); err == nil {
		t.Fatal("invalid migration accepted")
	}

	var count int
	err := db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM sqlite_master
        WHERE name IN ('example', 'schema_migrations')
    `).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("partial migration persisted")
	}

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationChecksum(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	source := fstest.MapFS{
		"migrations/0001_initial.sql": {
			Data: []byte("SELECT 1;"),
		},
	}

	if err := migrate(ctx, db, source); err == nil {
		t.Fatal("modified migration accepted")
	}
}

func TestMigrationFutureVersion(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	var current int

	if err := db.QueryRowContext(
		ctx,
		"SELECT COALESCE(MAX(version), 0) FROM schema_migrations",
	).Scan(&current); err != nil {
		t.Fatal(err)
	}

	future := current + 1

	_, err := db.ExecContext(
		ctx,
		`INSERT INTO schema_migrations
         (version, name, checksum, applied_at)
         VALUES (?, ?, ?, ?)`,
		future,
		"future_migration.sql",
		"0000000000000000000000000000000000000000000000000000000000000000",
		"2026-12-21T00:00:00Z",
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, db); err == nil {
		t.Fatal("expected rejection of future migration version")
	}
}

func TestMigrationSequence(t *testing.T) {
	source := fstest.MapFS{
		"migrations/0002_missing_first.sql": {
			Data: []byte("SELECT 1;"),
		},
	}

	if _, err := loadMigrations(source); err == nil {
		t.Fatal("migration sequence with gap accepted")
	}
}

func TestMigrationPreservesData(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	_, err := db.ExecContext(ctx, `
        INSERT INTO installation_metadata VALUES ('test', 'preserved')
    `)
	if err != nil {
		t.Fatal(err)
	}

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	var value string
	err = db.QueryRowContext(ctx, `
        SELECT value FROM installation_metadata WHERE key='test'
    `).Scan(&value)

	if err != nil || value != "preserved" {
		t.Fatal("existing data was not preserved")
	}
}
