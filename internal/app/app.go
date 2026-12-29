package app

import (
	"alece/internal/httpapi"
	"context"
	"database/sql"
	"net/http"
	"path/filepath"
	"strings"
	"sync"

	"alece/internal/storage/sqlite"
)

// App owns the resources shared by the application adapters.
type App struct {
	mu        sync.RWMutex
	backupMu  sync.Mutex
	db        *sql.DB
	dbPath    string
	dataDir   string
	backupDir string
	logDir    string
}

func resolveRootDir(databasePath string) string {
	dir := filepath.Dir(databasePath)
	if strings.EqualFold(filepath.Base(dir), "data") && dir != string(filepath.Separator)+"data" {
		return filepath.Dir(dir)
	}
	return dir
}

func Open(ctx context.Context, databasePath string) (*App, error) {
	db, err := sqlite.Open(ctx, databasePath)
	if err != nil {
		return nil, err
	}

	if err := sqlite.Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	rootDir := resolveRootDir(databasePath)
	return &App{
		db:        db,
		dbPath:    databasePath,
		dataDir:   rootDir,
		backupDir: filepath.Join(rootDir, "backups"),
		logDir:    filepath.Join(rootDir, "logs"),
	}, nil
}

func (a *App) DataDir() string {
	return a.dataDir
}

func (a *App) BackupDir() string {
	if strings.TrimSpace(a.backupDir) != "" {
		return a.backupDir
	}
	if strings.TrimSpace(a.dataDir) != "" {
		return filepath.Join(a.dataDir, "backups")
	}
	return ""
}

func (a *App) SetBackupDir(dir string) {
	if strings.TrimSpace(dir) != "" {
		a.backupDir = filepath.Clean(dir)
	}
}

func (a *App) LogDir() string {
	if strings.TrimSpace(a.logDir) != "" {
		return a.logDir
	}
	if strings.TrimSpace(a.dataDir) != "" {
		return filepath.Join(a.dataDir, "logs")
	}
	return ""
}

func (a *App) SetLogDir(dir string) {
	if strings.TrimSpace(dir) != "" {
		a.logDir = filepath.Clean(dir)
	}
}

// WaitBackups blocks until any in-progress backup or restore finishes.
func (a *App) WaitBackups() {
	a.backupMu.Lock()
	a.backupMu.Unlock()
}

// WaitBackupsTimeout waits up to timeout for any in-progress backup or restore to finish.
// Returns true if completed before timeout.
func (a *App) WaitBackupsTimeout(ctx context.Context) bool {
	done := make(chan struct{})
	go func() {
		a.backupMu.Lock()
		a.backupMu.Unlock()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

func (a *App) Health(ctx context.Context) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.db == nil {
		return sql.ErrConnDone
	}
	return a.db.PingContext(ctx)
}

func (a *App) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.db.Close()
}

func (a *App) Handler() (http.Handler, error) {
	return a.HandlerWithHooks(nil, nil)
}

func (a *App) HandlerWithHooks(onActivity, onBye func()) (http.Handler, error) {
	return httpapi.ServeWithOptions(a.db, a, httpapi.Options{
		DataDir:    a.dataDir,
		BackupDir:  a.BackupDir(),
		OnActivity: onActivity,
		OnBye:      onBye,
		GetDB: func() *sql.DB {
			a.mu.RLock()
			defer a.mu.RUnlock()
			return a.db
		},
		CreateBackupZip: func(ctx context.Context, dest string) error {
			a.backupMu.Lock()
			defer a.backupMu.Unlock()
			return a.BackupZip(ctx, dest)
		},
		RestoreBackupZip: func(ctx context.Context, source string) (string, error) {
			a.backupMu.Lock()
			defer a.backupMu.Unlock()
			return a.RestoreZip(ctx, source)
		},
		FactoryReset: func(ctx context.Context) (string, error) {
			a.backupMu.Lock()
			defer a.backupMu.Unlock()
			return a.FactoryReset(ctx)
		},
		ListAutoBackups: func() ([]httpapi.AutoBackupItem, error) {
			list, err := ListAllBackups(a.BackupDir())
			if err != nil {
				return nil, err
			}
			out := make([]httpapi.AutoBackupItem, 0, len(list))
			for _, item := range list {
				out = append(out, httpapi.AutoBackupItem{
					Name:       item.Name,
					Date:       item.Date,
					SizeBytes:  item.SizeBytes,
					ModifiedAt: item.ModifiedAt,
				})
			}
			return out, nil
		},
		PruneBackups: func() error {
			return PruneDailyBackups(a.BackupDir(), 3)
		},
		PreFlightCheck: func(ctx context.Context) any {
			return a.PreFlightCheck(ctx)
		},
	})
}
