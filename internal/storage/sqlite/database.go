package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// Open initializes the database used by one ALECE installation.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("database path is required")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}

	uri := url.URL{
		Scheme: "file",
		Path:   uriPath,
	}

	query := uri.Query()
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "synchronous(NORMAL)")
	query.Add("_pragma", "temp_store(MEMORY)")
	query.Add("_pragma", "cache_size(-16000)")
	query.Add("_txlock", "immediate")
	uri.RawQuery = query.Encode()

	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)

	fail := func(err error) (*sql.DB, error) {
		_ = db.Close()
		return nil, err
	}

	if err := db.PingContext(ctx); err != nil {
		return fail(fmt.Errorf("connect database: %w", err))
	}

	var mode string
	err = db.QueryRowContext(
		ctx, "PRAGMA journal_mode=WAL",
	).Scan(&mode)

	if err != nil {
		return fail(fmt.Errorf("configure WAL: %w", err))
	}

	if !strings.EqualFold(mode, "wal") {
		return fail(fmt.Errorf("WAL mode unavailable"))
	}

	var foreignKeys int
	err = db.QueryRowContext(
		ctx, "PRAGMA foreign_keys",
	).Scan(&foreignKeys)

	if err != nil {
		return fail(fmt.Errorf("check foreign keys: %w", err))
	}

	if foreignKeys != 1 {
		return fail(fmt.Errorf("foreign keys are disabled"))
	}

	return db, nil
}
