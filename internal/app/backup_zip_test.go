package app

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/storage/sqlite"
)

func TestFullZipBackupRestoreAndThreeDayRotation(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "alece.db")

	application, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open app: %v", err)
	}
	defer application.Close()

	users, err := sqlite.NewIdentityRepository(application.db)
	if err != nil {
		t.Fatalf("identity repo: %v", err)
	}
	if _, err := users.Bootstrap(ctx, identity.Registration{
		DisplayName: "Admin Backup",
		Username:    "admin",
		Email:       "admin@example.com",
		Password:    "SenhaForte123!",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	// Create a sample avatar inside uploads/avatars to verify it is included in ZIP.
	avatarDir := filepath.Join(dataDir, "uploads", "avatars")
	if err := os.MkdirAll(avatarDir, 0700); err != nil {
		t.Fatalf("mkdir avatars: %v", err)
	}
	avatarFile := filepath.Join(avatarDir, "0123456789abcdef0123456789abcdef.png")
	if err := os.WriteFile(avatarFile, []byte("fake-png-bytes"), 0600); err != nil {
		t.Fatalf("write avatar: %v", err)
	}

	// 1. Full ZIP backup + validation.
	backupZip := filepath.Join(t.TempDir(), "manual.zip")
	if err := application.BackupZip(ctx, backupZip); err != nil {
		t.Fatalf("backup zip: %v", err)
	}
	if err := application.BackupZip(ctx, backupZip); !os.IsExist(err) {
		t.Fatal("existing manual backup must be preserved", err)
	}
	manifest, err := ValidateBackupZip(ctx, backupZip)
	if err != nil {
		t.Fatalf("validate zip: %v", err)
	}
	if _, ok := manifest.Files["alece.db"]; !ok {
		t.Fatalf("manifest missing alece.db")
	}
	if _, ok := manifest.Files["uploads/avatars/0123456789abcdef0123456789abcdef.png"]; !ok {
		t.Fatalf("manifest missing avatar file")
	}

	// 2. Reject invalid / zip-slip archive.
	badZip := filepath.Join(t.TempDir(), "zipslip.zip")
	f, err := os.Create(badZip)
	if err != nil {
		t.Fatalf("create bad zip: %v", err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../evil.txt")
	_, _ = w.Write([]byte("evil"))
	_ = zw.Close()
	_ = f.Close()
	if _, err := ValidateBackupZip(ctx, badZip); err == nil {
		t.Fatalf("expected zip-slip archive to be rejected")
	}

	// 3. Unified 3-day rotation keeps only the single latest backup per day across the 3 most recent days.
	backupDir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatalf("mkdir backups: %v", err)
	}
	preventive := filepath.Join(backupDir, "preventive-20261220-100000.zip")
	if err := os.WriteFile(preventive, []byte("older-day-20"), 0600); err != nil {
		t.Fatalf("write preventive: %v", err)
	}
	olderDay20 := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	_ = os.Chtimes(preventive, olderDay20, olderDay20)
	baseDay := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		if _, err := application.AutoBackup(ctx, backupDir, 3, baseDay.AddDate(0, 0, i)); err != nil {
			t.Fatalf("auto backup day %d: %v", i, err)
		}
	}
	allBackups, err := ListAllBackups(backupDir)
	if err != nil {
		t.Fatalf("list all backups: %v", err)
	}
	if len(allBackups) != 3 {
		t.Fatalf("expected exactly 3 backups after unified rotation, got %d (%+v)", len(allBackups), allBackups)
	}
	if _, err := os.Stat(preventive); !os.IsNotExist(err) {
		t.Fatalf("older same-day preventive backup should be replaced by the newer backup from that day")
	}

	if root := resolveRootDir(filepath.Join("/data", "alece.db")); root != filepath.Clean("/data") {
		t.Fatal("volume root", root)
	}
	dest := filepath.Join(t.TempDir(), "data")
	if err := RestoreZipToDir(ctx, backupZip, dest); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, filepath.Join(dest, "alece.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _, err = os.Stat(filepath.Join(restored.DataDir(), "uploads", "avatars", filepath.Base(avatarFile))); err != nil {
		t.Fatal(err)
	}
	for _, failAt := range []int{1, 2, 3, 4} {
		attempts := 0
		_, err = application.restoreZip(ctx, backupZip, func(from, to string) error {
			attempts++
			if attempts == failAt {
				return os.ErrPermission
			}
			return os.Rename(from, to)
		})
		if err == nil || attempts < failAt {
			t.Fatalf("expected failure at move %d", failAt)
		}
		var n int
		if err = application.db.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil || n != 1 {
			t.Fatal("original database unavailable", err, n)
		}
		if _, err = os.Stat(avatarFile); err != nil {
			t.Fatal(err)
		}
	}
	// 4. Safe in-place restore creates preventive backup and restores avatar + DB.
	_ = os.Remove(avatarFile)
	prevPath, err := application.RestoreZip(ctx, backupZip)
	if err != nil {
		t.Fatalf("restore zip: %v", err)
	}
	if _, err := os.Stat(prevPath); err != nil {
		t.Fatalf("expected preventive backup to exist: %v", err)
	}
	if _, err := os.Stat(avatarFile); err != nil {
		t.Fatalf("expected avatar file to be restored: %v", err)
	}

	// 5. Profile emoji and user avatar blob survive full BackupZip + RestoreZip cycle.
	idRepo, err := sqlite.NewIdentityRepository(application.db)
	if err != nil {
		t.Fatalf("identity repo after restore: %v", err)
	}
	token, err := idRepo.Login(ctx, "admin", "SenhaForte123!")
	if err != nil {
		t.Fatalf("login after restore: %v", err)
	}
	accRepo := sqlite.NewAccountsRepository(application.db)
	createdProf, err := accRepo.CreateProfile(ctx, token, accounts.ProfileInput{
		Name:     "Casa",
		Emoji:    "🏠",
		Timezone: "America/Fortaleza",
	})
	if err != nil {
		t.Fatalf("create profile with emoji: %v", err)
	}
	if _, _, err := idRepo.UpdateAvatar(ctx, token, filepath.Base(avatarFile)); err != nil {
		t.Fatalf("update avatar: %v", err)
	}
	if err := os.WriteFile(avatarFile, []byte("persisted-avatar-png"), 0600); err != nil {
		t.Fatalf("write avatar bytes: %v", err)
	}
	backupWithEmoji := filepath.Join(t.TempDir(), "backup-emoji-avatar.zip")
	if err := application.BackupZip(ctx, backupWithEmoji); err != nil {
		t.Fatalf("backup with emoji+avatar: %v", err)
	}
	// Remove disk avatar and clear emoji before restoring to verify full recovery.
	_ = os.Remove(avatarFile)
	if err := accRepo.UpdateProfile(ctx, token, createdProf.ID, accounts.ProfileInput{
		Name:     "Casa",
		Emoji:    "",
		Timezone: "America/Fortaleza",
	}); err != nil {
		t.Fatalf("clear emoji: %v", err)
	}
	if _, err := application.RestoreZip(ctx, backupWithEmoji); err != nil {
		t.Fatalf("restore emoji+avatar zip: %v", err)
	}
	idRepo2, err := sqlite.NewIdentityRepository(application.db)
	if err != nil {
		t.Fatalf("identity repo 2: %v", err)
	}
	token2, err := idRepo2.Login(ctx, "admin", "SenhaForte123!")
	if err != nil {
		t.Fatalf("re-login: %v", err)
	}
	profs, err := sqlite.NewAccountsRepository(application.db).ListProfiles(ctx, token2, false)
	if err != nil || len(profs) == 0 || profs[0].Emoji != "🏠" {
		t.Fatalf("expected restored profile emoji 🏠, got %+v (err=%v)", profs, err)
	}
	gotBytes, err := os.ReadFile(avatarFile)
	if err != nil || string(gotBytes) != "persisted-avatar-png" {
		t.Fatalf("expected restored avatar file bytes, got %q (err=%v)", string(gotBytes), err)
	}
}

func TestFactoryResetRequiresAdminPasswordAndResetsToFactory(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "alece.db")

	application, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open app: %v", err)
	}
	defer application.Close()

	idRepo, err := sqlite.NewIdentityRepository(application.db)
	if err != nil {
		t.Fatalf("identity repo: %v", err)
	}
	if _, err := idRepo.Bootstrap(ctx, identity.Registration{
		DisplayName: "Admin",
		Username:    "admin",
		Email:       "admin@example.com",
		Password:    "SenhaForte123!",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	token, err := idRepo.Login(ctx, "admin", "SenhaForte123!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	uploadFile := filepath.Join(dataDir, "uploads", "avatars", "admin.png")
	if err := os.MkdirAll(filepath.Dir(uploadFile), 0700); err != nil {
		t.Fatalf("mkdir uploads: %v", err)
	}
	if err := os.WriteFile(uploadFile, []byte("avatar-bytes"), 0600); err != nil {
		t.Fatalf("write upload: %v", err)
	}

	handler, err := application.Handler()
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	doReq := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/backup/factory-reset", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "alece", Value: token})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Sem senha -> 400
	if rec := doReq(`{"password":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty password, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Senha incorreta -> 401 e preserva os dados
	if rec := doReq(`{"password":"Errada123!"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %d (%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(uploadFile); err != nil {
		t.Fatalf("upload should still exist after failed factory reset: %v", err)
	}

	// 3. Senha correta -> 200, zera banco e uploads, salva backup preventivo íntegro
	rec := doReq(`{"password":"SenhaForte123!"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid admin password, got %d (%s)", rec.Code, rec.Body.String())
	}

	if _, err := os.Stat(uploadFile); !os.IsNotExist(err) {
		t.Fatalf("expected uploads to be wiped after factory reset, err=%v", err)
	}
	var userCount int
	if err := application.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&userCount); err != nil || userCount != 0 {
		t.Fatalf("expected 0 users after factory reset, got %d (err=%v)", userCount, err)
	}
	var initCount int
	if err := application.db.QueryRowContext(ctx, "SELECT count(*) FROM installation_state").Scan(&initCount); err != nil || initCount != 0 {
		t.Fatalf("expected 0 installation_state rows after factory reset, got %d (err=%v)", initCount, err)
	}
	backups, err := ListAllBackups(application.BackupDir())
	if err != nil || len(backups) == 0 {
		t.Fatalf("expected preventive backup ZIP after factory reset, got %+v (err=%v)", backups, err)
	}
	if _, err := ValidateBackupZip(ctx, filepath.Join(application.BackupDir(), backups[0].Name)); err != nil {
		t.Fatalf("expected valid preventive backup ZIP, got err=%v", err)
	}
}
