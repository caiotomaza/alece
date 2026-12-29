package app

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	dailyBackupPattern   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}\.(zip|db)$`)
	isoDateInName        = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	compactDateInName    = regexp.MustCompile(`(?:^|[^0-9])(20\d{2})(\d{2})(\d{2})(?:[^0-9]|$)`)
)

type AutoBackupInfo struct {
	Name       string `json:"name"`
	Date       string `json:"date"`
	SizeBytes  int64  `json:"size_bytes"`
	ModifiedAt string `json:"modified_at"`
}

func backupDayKey(name string, modTime time.Time) string {
	if match := isoDateInName.FindString(name); match != "" {
		return match
	}
	if sub := compactDateInName.FindStringSubmatch(name); len(sub) == 4 {
		return sub[1] + "-" + sub[2] + "-" + sub[3]
	}
	return modTime.In(time.Local).Format("2006-01-02")
}

// AutoBackup saves a complete validated ZIP snapshot for the current day and enforces
// the unified retention policy (only the most recent backup per day, across the keepDays most recent days).
func (a *App) AutoBackup(ctx context.Context, backupDir string, keepDays int, now time.Time) (string, error) {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	a.mu.RLock()
	var initialized int
	err := a.db.QueryRowContext(ctx, "SELECT count(*) FROM installation_state").Scan(&initialized)
	a.mu.RUnlock()
	if err != nil {
		return "", err
	}
	if initialized != 1 {
		return "", nil
	}
	if keepDays <= 0 {
		keepDays = 3
	}
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", err
	}
	target := filepath.Join(backupDir, now.Format("2006-01-02")+".zip")
	if err := a.writeZip(ctx, target, true); err != nil {
		return "", err
	}
	if err := PruneDailyBackups(backupDir, keepDays); err != nil {
		return target, err
	}
	return target, nil
}

// PruneDailyBackups enforces the unified backup retention rule across all .zip and .db files
// in backupDir (automatic, manual, pre-update, pre-repair, preventive):
//   - For each day, keep ONLY the single most recent backup file (latest ModTime).
//   - Keep ONLY the keepDays (default 3) most recent days, deleting all older files.
func PruneDailyBackups(backupDir string, keepDays int) error {
	if keepDays <= 0 {
		keepDays = 3
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	type backupFile struct {
		name    string
		day     string
		modTime time.Time
	}

	byDay := make(map[string][]backupFile)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".zip") && !strings.HasSuffix(name, ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		day := backupDayKey(name, info.ModTime())
		byDay[day] = append(byDay[day], backupFile{
			name:    name,
			day:     day,
			modTime: info.ModTime(),
		})
	}

	days := make([]string, 0, len(byDay))
	for day := range byDay {
		days = append(days, day)
	}
	// Sort newest day first (YYYY-MM-DD lexical order matches chronological order).
	sort.Slice(days, func(i, j int) bool {
		return days[i] > days[j]
	})

	for idx, day := range days {
		files := byDay[day]
		sort.Slice(files, func(i, j int) bool {
			if !files[i].modTime.Equal(files[j].modTime) {
				return files[i].modTime.After(files[j].modTime)
			}
			return files[i].name > files[j].name
		})
		startDelete := 1
		if idx >= keepDays {
			// Entire day is older than the keepDays retention window.
			startDelete = 0
		}
		for _, f := range files[startDelete:] {
			if err := os.Remove(filepath.Join(backupDir, f.name)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// ListAutoBackups returns available automatic daily backups sorted newest-first.
func ListAutoBackups(backupDir string) ([]AutoBackupInfo, error) {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []AutoBackupInfo{}, nil
		}
		return nil, err
	}
	items := []AutoBackupInfo{}
	for _, entry := range entries {
		if entry.IsDir() || !dailyBackupPattern.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		name := entry.Name()
		date := strings.TrimSuffix(strings.TrimSuffix(name, ".zip"), ".db")
		items = append(items, AutoBackupInfo{
			Name:       name,
			Date:       date,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Name > items[j].Name
	})
	return items, nil
}

// ListAllBackups returns all .zip and legacy .db backups in backupDir sorted newest-first
// (daily automatic, manual, and preventive backups).
func ListAllBackups(backupDir string) ([]AutoBackupInfo, error) {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []AutoBackupInfo{}, nil
		}
		return nil, err
	}
	items := []AutoBackupInfo{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".zip") && !strings.HasSuffix(name, ".db") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		date := backupDayKey(name, info.ModTime())
		items = append(items, AutoBackupInfo{
			Name:       name,
			Date:       date,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].ModifiedAt != items[j].ModifiedAt {
			return items[i].ModifiedAt > items[j].ModifiedAt
		}
		return items[i].Name > items[j].Name
	})
	return items, nil
}
