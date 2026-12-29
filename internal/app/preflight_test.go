package app

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestPreFlightCheckHealthyInstallation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dbPath := filepath.Join(root, "data", "alece.db")

	application, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer application.Close()

	handler, err := application.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	rec := apiPost(t, handler, nil, "bootstrap", map[string]any{
		"registration": map[string]any{
			"DisplayName": "Admin Teste",
			"Username":    "admin",
			"Email":       "admin@example.com",
			"Password":    "SenhaForte!2026",
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap status = %d, body = %s", rec.Code, rec.Body.String())
	}

	if _, err := application.AutoBackup(ctx, filepath.Join(root, "backups"), 3, time.Now()); err != nil {
		t.Fatalf("AutoBackup: %v", err)
	}

	report := application.PreFlightCheck(ctx)
	if !report.OK {
		t.Fatalf("expected healthy pre-flight check, got issues: %v", report.Issues)
	}
	if report.DBIntegrity != "ok" {
		t.Errorf("DBIntegrity = %q, want ok", report.DBIntegrity)
	}
	if !report.StorageWritable {
		t.Error("expected StorageWritable = true")
	}
	if report.BackupCount != 1 {
		t.Errorf("BackupCount = %d, want 1", report.BackupCount)
	}
}
