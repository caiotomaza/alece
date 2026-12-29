package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMigrateLegacyDataFromDirFresh(t *testing.T) {
	legacyDir := t.TempDir()
	targetDir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(legacyDir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(legacyDir, "uploads", "avatars"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "data", "alece.db"), []byte("live-db-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "uploads", "avatars", "u1.png"), []byte("png-data"), 0600); err != nil {
		t.Fatal(err)
	}

	migrated, err := migrateLegacyDataFromDir(legacyDir, targetDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !migrated {
		t.Fatal("expected migration to run")
	}

	gotDB, err := os.ReadFile(filepath.Join(targetDir, "data", "alece.db"))
	if err != nil || string(gotDB) != "live-db-bytes" {
		t.Fatalf("expected migrated db, got %q err=%v", string(gotDB), err)
	}
	gotAvatar, err := os.ReadFile(filepath.Join(targetDir, "uploads", "avatars", "u1.png"))
	if err != nil || string(gotAvatar) != "png-data" {
		t.Fatalf("expected migrated avatar, got %q err=%v", string(gotAvatar), err)
	}

	// Second call must be a no-op because of marker.
	migratedAgain, err := migrateLegacyDataFromDir(legacyDir, targetDir)
	if err != nil || migratedAgain {
		t.Fatalf("expected second migration to be no-op, got migrated=%v err=%v", migratedAgain, err)
	}
}

func TestMigrateLegacyDataFromDirNewerLegacyBacksUpStaleTarget(t *testing.T) {
	legacyDir := t.TempDir()
	targetDir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(legacyDir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(targetDir, "data"), 0700); err != nil {
		t.Fatal(err)
	}

	staleTarget := filepath.Join(targetDir, "data", "alece.db")
	if err := os.WriteFile(staleTarget, []byte("old-appdata-db"), 0600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-24 * time.Hour)
	_ = os.Chtimes(staleTarget, oldTime, oldTime)

	newerLegacy := filepath.Join(legacyDir, "data", "alece.db")
	if err := os.WriteFile(newerLegacy, []byte("newer-programfiles-db"), 0600); err != nil {
		t.Fatal(err)
	}

	migrated, err := migrateLegacyDataFromDir(legacyDir, targetDir)
	if err != nil || !migrated {
		t.Fatalf("expected newer legacy db to migrate, got migrated=%v err=%v", migrated, err)
	}

	gotDB, err := os.ReadFile(staleTarget)
	if err != nil || string(gotDB) != "newer-programfiles-db" {
		t.Fatalf("expected newer legacy db in target, got %q err=%v", string(gotDB), err)
	}

	entries, err := os.ReadDir(filepath.Join(targetDir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	foundOldBackup := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "alece.db.old-") {
			foundOldBackup = true
		}
	}
	if !foundOldBackup {
		t.Fatal("expected stale target db to be preserved with .old- suffix")
	}
}

func TestDesktopIdleWatchdogTriggersAfterTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())

	triggered := make(chan struct{}, 1)
	go startDesktopIdleWatchdog(ctx, &lastActivity, 60*time.Millisecond, 10*time.Millisecond, func() {
		triggered <- struct{}{}
	})

	select {
	case <-triggered:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected idle watchdog to trigger after timeout")
	}
}

func TestDesktopIdleWatchdogResetsOnActivity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())

	var fired atomic.Bool
	go startDesktopIdleWatchdog(ctx, &lastActivity, 80*time.Millisecond, 10*time.Millisecond, func() {
		fired.Store(true)
	})

	for i := 0; i < 4; i++ {
		time.Sleep(30 * time.Millisecond)
		lastActivity.Store(time.Now().UnixNano())
	}
	if fired.Load() {
		t.Fatal("expected idle watchdog not to trigger while activity keeps arriving")
	}
}
