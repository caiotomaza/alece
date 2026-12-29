package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type migration struct {
	version  int
	name     string
	content  string
	checksum string
}

func loadMigrations(source fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(source, "migrations")
	if err != nil {
		return nil, err
	}

	var result []migration

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}

		name := entry.Name()
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("invalid migration name: %s", name)
		}

		version, err := strconv.Atoi(prefix)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version: %s", name)
		}

		data, err := fs.ReadFile(source, "migrations/"+name)
		if err != nil {
			return nil, err
		}

		content := strings.ReplaceAll(string(data), "\r\n", "\n")
		if strings.TrimSpace(content) == "" {
			return nil, fmt.Errorf("empty migration: %s", name)
		}

		hash := sha256.Sum256([]byte(content))

		result = append(result, migration{
			version:  version,
			name:     name,
			content:  content,
			checksum: hex.EncodeToString(hash[:]),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].version < result[j].version
	})

	if len(result) == 0 {
		return nil, fmt.Errorf("no migrations available")
	}

	for i, item := range result {
		if item.version != i+1 {
			return nil, fmt.Errorf("missing or duplicate migration version: %d", item.version)
		}
	}

	return result, nil
}

func Migrate(ctx context.Context, db *sql.DB) error {
	return migrate(ctx, db, migrationFiles)
}

func migrate(ctx context.Context, db *sql.DB, source fs.FS) error {
	migrations, err := loadMigrations(source)
	if err != nil {
		return err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Reserve the SQLite writer before inspecting migration history.
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			cleanup, cancel := context.WithTimeout(
				context.Background(), 5*time.Second,
			)
			defer cancel()
			_, _ = conn.ExecContext(cleanup, "ROLLBACK")
		}
	}()

	_, err = conn.ExecContext(ctx, `
        CREATE TABLE IF NOT EXISTS schema_migrations (
            version INTEGER PRIMARY KEY CHECK(version > 0),
            name TEXT NOT NULL UNIQUE,
            checksum TEXT NOT NULL CHECK(length(checksum) = 64),
            applied_at TEXT NOT NULL
        ) STRICT
    `)
	if err != nil {
		return fmt.Errorf("initialize migration history: %w", err)
	}

	rows, err := conn.QueryContext(ctx, `
        SELECT version, name, checksum
        FROM schema_migrations
        ORDER BY version
    `)
	if err != nil {
		return err
	}

	applied := 0

	for rows.Next() {
		var version int
		var name, checksum string

		if err := rows.Scan(&version, &name, &checksum); err != nil {
			rows.Close()
			return err
		}

		if version != applied+1 || version > len(migrations) {
			rows.Close()
			return fmt.Errorf("unsupported migration history: %d", version)
		}

		expected := migrations[version-1]
		if name != expected.name || checksum != expected.checksum {
			rows.Close()
			return fmt.Errorf("migration integrity mismatch: %d", version)
		}

		applied++
	}

	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}

	for _, item := range migrations[applied:] {
		if _, err := conn.ExecContext(ctx, item.content); err != nil {
			return fmt.Errorf("apply migration %s: %w", item.name, err)
		}

		_, err := conn.ExecContext(ctx, `
            INSERT INTO schema_migrations
                (version, name, checksum, applied_at)
            VALUES (?, ?, ?, ?)
        `,
			item.version,
			item.name,
			item.checksum,
			time.Now().UTC().Format(time.RFC3339Nano),
		)
		if err != nil {
			return err
		}
	}

	violations, err := conn.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}

	invalid := violations.Next()
	err = violations.Err()
	violations.Close()

	if err != nil {
		return err
	}
	if invalid {
		return fmt.Errorf("foreign key integrity violation")
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}

	committed = true
	return nil
}
