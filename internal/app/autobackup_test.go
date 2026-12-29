package app

import (
	"alece/internal/identity"
	"alece/internal/storage/sqlite"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutoBackupRetention(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "live.db")
	backupDir := filepath.Join(dir, "backups")
	a, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	base := time.Date(2026, 12, 18, 22, 0, 0, 0, time.UTC)

	// Antes do primeiro cadastro, não deve gerar backup nem falhar.
	if path, err := a.AutoBackup(ctx, backupDir, 3, base); err != nil || path != "" {
		t.Fatalf("esperava skip sem erro antes do bootstrap, obteve path=%q err=%v", path, err)
	}

	u, err := sqlite.NewIdentityRepository(a.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = u.Bootstrap(ctx, identity.Registration{
		DisplayName: "Ana",
		Username:    "ana",
		Email:       "ana@example.test",
		Password:    "test-password",
	}); err != nil {
		t.Fatal(err)
	}

	for i := range 4 {
		if _, err = a.AutoBackup(ctx, backupDir, 3, base.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("esperava 3 backups, obteve %d", len(entries))
	}
	if _, err = os.Stat(filepath.Join(backupDir, "2026-12-18.zip")); !os.IsNotExist(err) {
		t.Fatal("backup mais antigo deveria ter sido removido")
	}
	if _, err = os.Stat(filepath.Join(backupDir, "2026-12-21.zip")); err != nil {
		t.Fatal("backup mais recente ausente")
	}
}

func TestPruneDailyBackupsUnifiedOnePerDay(t *testing.T) {
	backupDir := t.TempDir()
	writeWithTime := func(name string, ts time.Time) {
		t.Helper()
		p := filepath.Join(backupDir, name)
		if err := os.WriteFile(p, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, ts, ts); err != nil {
			t.Fatal(err)
		}
	}

	loc := time.Local
	// Dia 22 (mais antigo, fora da janela de 3 dias)
	writeWithTime("2026-12-22.zip", time.Date(2026, 12, 22, 23, 12, 1, 0, loc))
	writeWithTime("pre-repair-2026-12-22-224853.zip", time.Date(2026, 12, 22, 22, 48, 53, 0, loc))

	// Dia 23 (mantém apenas 23:19:14)
	writeWithTime("pre-repair-2026-12-23-221517.zip", time.Date(2026, 12, 23, 22, 15, 17, 0, loc))
	writeWithTime("2026-12-23.zip", time.Date(2026, 12, 23, 23, 19, 14, 0, loc))

	// Dia 24 (mantém apenas 18:12:15)
	writeWithTime("pre-repair-2026-12-24-174503.zip", time.Date(2026, 12, 24, 17, 45, 3, 0, loc))
	writeWithTime("2026-12-24.zip", time.Date(2026, 12, 24, 17, 59, 36, 0, loc))
	writeWithTime("pre-repair-2026-12-24-181215.zip", time.Date(2026, 12, 24, 18, 12, 15, 0, loc))

	// Dia 25 (mantém apenas pre-update-v1.0.0d.zip às 10:10:05)
	writeWithTime("alece-backup-2026-12-25-090047.zip", time.Date(2026, 12, 25, 9, 0, 47, 0, loc))
	writeWithTime("pre-update-v1.0.0d.zip", time.Date(2026, 12, 25, 10, 10, 5, 0, loc))

	if err := PruneDailyBackups(backupDir, 3); err != nil {
		t.Fatalf("PruneDailyBackups: %v", err)
	}

	got, err := ListAllBackups(backupDir)
	if err != nil {
		t.Fatalf("ListAllBackups: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("esperava exatamente 3 backups (1 por dia nos 3 dias mais recentes), obteve %d: %+v", len(got), got)
	}
	wantNames := []string{
		"pre-update-v1.0.0d.zip",
		"pre-repair-2026-12-24-181215.zip",
		"2026-12-23.zip",
	}
	for i, want := range wantNames {
		if got[i].Name != want {
			t.Fatalf("posição %d: esperava %q, obteve %q (lista: %+v)", i, want, got[i].Name, got)
		}
	}

	// Novo backup no dia 26: mantém 26, 25 e 24, removendo o dia 23.
	writeWithTime("alece-backup-2026-12-26-083000.zip", time.Date(2026, 12, 26, 8, 30, 0, 0, loc))
	writeWithTime("2026-12-26.zip", time.Date(2026, 12, 26, 19, 0, 0, 0, loc))
	if err := PruneDailyBackups(backupDir, 3); err != nil {
		t.Fatalf("PruneDailyBackups dia 26: %v", err)
	}
	got, err = ListAllBackups(backupDir)
	if err != nil {
		t.Fatalf("ListAllBackups dia 26: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("esperava 3 backups após dia 26, obteve %d: %+v", len(got), got)
	}
	wantAfter26 := []string{
		"2026-12-26.zip",
		"pre-update-v1.0.0d.zip",
		"pre-repair-2026-12-24-181215.zip",
	}
	for i, want := range wantAfter26 {
		if got[i].Name != want {
			t.Fatalf("após dia 26 posição %d: esperava %q, obteve %q", i, want, got[i].Name)
		}
	}
}
