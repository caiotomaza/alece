package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"alece/internal/updater"
)

// PreFlightCheck runs a lightweight, non-intrusive health verification of the
// SQLite database, writable storage layout, and backup availability.
// It is designed to run silently on startup and prior to updates.
func (a *App) PreFlightCheck(ctx context.Context) updater.PreFlightSummary {
	summary := updater.PreFlightSummary{
		OK:              true,
		DBIntegrity:     "ok",
		StorageWritable: true,
		CheckedAt:       time.Now().UTC().Format(time.RFC3339),
	}

	a.mu.RLock()
	if a.db == nil {
		a.mu.RUnlock()
		summary.OK = false
		summary.DBIntegrity = "indisponível"
		summary.Issues = append(summary.Issues, "conexão com o banco não inicializada")
	} else {
		var result string
		err := a.db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result)
		a.mu.RUnlock()
		if err != nil {
			summary.OK = false
			summary.DBIntegrity = "erro"
			summary.Issues = append(summary.Issues, "falha ao verificar integridade do SQLite")
		} else if !strings.EqualFold(strings.TrimSpace(result), "ok") {
			summary.OK = false
			summary.DBIntegrity = result
			summary.Issues = append(summary.Issues, "integridade do banco reportou: "+result)
		}
	}

	if a.dataDir != "" {
		checks := []struct {
			label string
			dir   string
		}{
			{label: "data", dir: filepath.Join(a.dataDir, "data")},
			{label: "config", dir: filepath.Join(a.dataDir, "config")},
			{label: "backups", dir: a.BackupDir()},
			{label: "logs", dir: a.LogDir()},
		}
		for _, item := range checks {
			if item.dir == "" {
				continue
			}
			if err := os.MkdirAll(item.dir, 0700); err != nil {
				summary.OK = false
				summary.StorageWritable = false
				summary.Issues = append(summary.Issues, "pasta sem permissão de escrita: "+item.label)
				continue
			}
			f, err := os.CreateTemp(item.dir, ".alece-preflight-*")
			if err != nil {
				summary.OK = false
				summary.StorageWritable = false
				summary.Issues = append(summary.Issues, "sem permissão de gravação em: "+item.label)
				continue
			}
			name := f.Name()
			_ = f.Close()
			_ = os.Remove(name)
		}

		if list, err := ListAllBackups(a.BackupDir()); err == nil {
			summary.BackupCount = len(list)
		}
	}

	return summary
}
