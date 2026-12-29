package app

import (
	"alece/internal/storage/sqlite"
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	backupFormatVersion = 1
	maxBackupFiles      = 10000
	maxBackupBytes      = 512 * 1024 * 1024 // 512 MiB
)

type BackupFileMeta struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type BackupManifest struct {
	FormatVersion int                       `json:"format_version"`
	App           string                    `json:"app"`
	CreatedAt     string                    `json:"created_at"`
	SchemaVersion int                       `json:"schema_version"`
	Files         map[string]BackupFileMeta `json:"files"`
}

func (a *App) Backup(ctx context.Context, dest string) error {
	if strings.EqualFold(filepath.Ext(dest), ".zip") {
		return a.BackupZip(ctx, dest)
	}
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".alece-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	snapshot := filepath.Join(dir, "backup.db")
	a.mu.RLock()
	_, err = a.db.ExecContext(ctx, "VACUUM INTO ?", snapshot)
	a.mu.RUnlock()
	if err != nil {
		return err
	}
	return Restore(ctx, snapshot, dest)
}

// BackupZip creates a complete, self-contained, integrity-verified ZIP backup
// containing a consistent SQLite snapshot (with sessions cleared), user uploads/avatars,
// optional config files, and a SHA-256 manifest.
func (a *App) BackupZip(ctx context.Context, destZip string) error {
	return a.writeZip(ctx, destZip, false)
}

func (a *App) writeZip(ctx context.Context, destZip string, replaceDaily bool) error {
	if err := os.MkdirAll(filepath.Dir(destZip), 0700); err != nil {
		return err
	}
	stageDir, err := os.MkdirTemp(filepath.Dir(destZip), ".alece-zip-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)

	a.syncAvatarBlobsFromDisk(ctx)

	snapshotPath := filepath.Join(stageDir, "alece.db")
	a.mu.RLock()
	_, err = a.db.ExecContext(ctx, "VACUUM INTO ?", snapshotPath)
	a.mu.RUnlock()
	if err != nil {
		return err
	}

	schemaVersion, err := validateAndScrubSnapshot(ctx, snapshotPath)
	if err != nil {
		return err
	}

	tmpZip := filepath.Join(stageDir, "archive.zip")
	out, err := os.OpenFile(tmpZip, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)

	manifest := BackupManifest{
		FormatVersion: backupFormatVersion,
		App:           "ALECE",
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		SchemaVersion: schemaVersion,
		Files:         map[string]BackupFileMeta{},
	}

	if err := addFileToZip(zw, snapshotPath, "alece.db", manifest.Files); err != nil {
		_ = zw.Close()
		_ = out.Close()
		return err
	}

	// Include uploads/ and config/ directories if present inside dataDir.
	if a.dataDir != "" {
		for _, sub := range []string{"uploads", "config"} {
			root := filepath.Join(a.dataDir, sub)
			if err := addDirToZip(zw, root, sub, manifest.Files); err != nil {
				_ = zw.Close()
				_ = out.Close()
				return err
			}
		}
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = zw.Close()
		_ = out.Close()
		return err
	}
	mw, err := zw.Create("manifest.json")
	if err != nil {
		_ = zw.Close()
		_ = out.Close()
		return err
	}
	if _, err := mw.Write(manifestBytes); err != nil {
		_ = zw.Close()
		_ = out.Close()
		return err
	}

	if err := zw.Close(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}

	// Verify the generated ZIP before moving into final destination.
	if _, err := ValidateBackupZip(ctx, tmpZip); err != nil {
		return fmt.Errorf("falha na validação do backup gerado: %w", err)
	}

	if !replaceDaily {
		return placeNewFile(tmpZip, destZip)
	}
	return os.Rename(tmpZip, destZip)
}

func placeNewFile(src, dst string) error {
	err := os.Link(src, dst)
	if err == nil || errors.Is(err, os.ErrExist) {
		return err
	}
	in, openErr := os.Open(src)
	if openErr != nil {
		return openErr
	}
	defer in.Close()
	out, createErr := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if createErr != nil {
		return createErr
	}
	if _, copyErr := io.Copy(out, in); copyErr != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr := out.Close(); closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}

func validateAndScrubSnapshot(ctx context.Context, dbPath string) (int, error) {
	db, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return 0, errors.New("backup inconsistente")
	}
	var fkCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&fkCount); err != nil || fkCount != 0 {
		return 0, errors.New("vínculos inválidos")
	}
	var initCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM installation_state").Scan(&initCount); err != nil || initCount != 1 {
		return 0, errors.New("instalação inválida")
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return 0, err
	}
	var schemaVersion int
	_ = db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM schema_migrations").Scan(&schemaVersion)
	_, _ = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	_, _ = db.ExecContext(ctx, "PRAGMA journal_mode=DELETE")
	return schemaVersion, db.Close()
}

func addFileToZip(zw *zip.Writer, diskPath, archivePath string, files map[string]BackupFileMeta) error {
	info, err := os.Lstat(diskPath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
		return nil
	}
	in, err := os.Open(diskPath)
	if err != nil {
		return err
	}
	defer in.Close()

	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	hdr.Name = path.Clean(archivePath)
	hdr.Method = zip.Deflate

	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), in)
	if err != nil {
		return err
	}
	files[hdr.Name] = BackupFileMeta{
		SHA256: hex.EncodeToString(h.Sum(nil)),
		Size:   n,
	}
	return nil
}

func addDirToZip(zw *zip.Writer, rootDir, prefix string, files map[string]BackupFileMeta) error {
	info, err := os.Stat(rootDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(rootDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(rootDir, p)
		if err != nil {
			return err
		}
		archivePath := path.Join(prefix, filepath.ToSlash(rel))
		return addFileToZip(zw, p, archivePath, files)
	})
}

func isSafeArchivePath(name string) bool {
	if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
		return false
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, ":") {
		return false
	}
	if cleaned == "manifest.json" || cleaned == "alece.db" {
		return true
	}
	return strings.HasPrefix(cleaned, "uploads/") || strings.HasPrefix(cleaned, "config/")
}

// ValidateBackupZip validates structure, paths (no zip-slip/symlinks), size limits,
// SHA-256 hashes, and SQLite integrity without mutating live data.
func ValidateBackupZip(ctx context.Context, zipPath string) (BackupManifest, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return BackupManifest{}, errors.New("arquivo de backup ZIP inválido")
	}
	defer zr.Close()

	if len(zr.File) == 0 || len(zr.File) > maxBackupFiles {
		return BackupManifest{}, errors.New("arquivo de backup fora dos limites permitidos")
	}

	stageDir, err := os.MkdirTemp("", ".alece-validate-")
	if err != nil {
		return BackupManifest{}, err
	}
	defer os.RemoveAll(stageDir)

	manifest, err := extractAndVerifyZip(ctx, zr.File, stageDir)
	return manifest, err
}

func extractAndVerifyZip(ctx context.Context, zfiles []*zip.File, stageDir string) (BackupManifest, error) {
	if len(zfiles) == 0 || len(zfiles) > maxBackupFiles {
		return BackupManifest{}, errors.New("quantidade de arquivos inválida")
	}
	var manifest BackupManifest
	var hasManifest bool
	var totalBytes int64
	actualHashes := map[string]BackupFileMeta{}

	for _, f := range zfiles {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return BackupManifest{}, errors.New("backup contém link simbólico não permitido")
		}
		if !isSafeArchivePath(f.Name) {
			return BackupManifest{}, errors.New("backup contém caminho inválido")
		}
		cleanName := path.Clean(f.Name)
		rc, err := f.Open()
		if err != nil {
			return BackupManifest{}, err
		}

		destPath := filepath.Join(stageDir, filepath.FromSlash(cleanName))
		if err := os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
			_ = rc.Close()
			return BackupManifest{}, err
		}
		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			_ = rc.Close()
			return BackupManifest{}, err
		}
		limited := io.LimitReader(rc, maxBackupBytes-totalBytes+1)
		h := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(out, h), limited)
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return BackupManifest{}, copyErr
		}
		if closeOutErr != nil {
			return BackupManifest{}, closeOutErr
		}
		totalBytes += n
		if totalBytes > maxBackupBytes {
			return BackupManifest{}, errors.New("backup excede o tamanho máximo suportado")
		}

		if cleanName == "manifest.json" {
			raw, err := os.ReadFile(destPath)
			if err != nil {
				return BackupManifest{}, err
			}
			if err := json.Unmarshal(raw, &manifest); err != nil {
				return BackupManifest{}, errors.New("manifesto de backup inválido")
			}
			hasManifest = true
		} else {
			actualHashes[cleanName] = BackupFileMeta{
				SHA256: hex.EncodeToString(h.Sum(nil)),
				Size:   n,
			}
		}
	}

	if !hasManifest {
		return BackupManifest{}, errors.New("manifesto ausente no arquivo de backup")
	}
	if manifest.FormatVersion != backupFormatVersion || !strings.EqualFold(strings.TrimSpace(manifest.App), "ALECE") {
		return BackupManifest{}, errors.New("versão ou origem do backup incompatível")
	}
	if _, ok := manifest.Files["alece.db"]; !ok {
		return BackupManifest{}, errors.New("banco de dados ausente no backup")
	}
	if len(manifest.Files) != len(actualHashes) {
		return BackupManifest{}, errors.New("integridade do pacote de backup comprometida")
	}
	for name, expected := range manifest.Files {
		got, ok := actualHashes[name]
		if !ok || got.SHA256 != expected.SHA256 || got.Size != expected.Size {
			return BackupManifest{}, fmt.Errorf("hash divergente no arquivo %s", name)
		}
	}

	if err := validateAndMigrateStagedDB(ctx, filepath.Join(stageDir, "alece.db")); err != nil {
		return BackupManifest{}, err
	}
	return manifest, nil
}

func validateAndMigrateStagedDB(ctx context.Context, stagedDB string) error {
	db, err := sqlite.Open(ctx, stagedDB)
	if err != nil {
		return errors.New("banco de dados do backup inválido")
	}
	defer db.Close()

	var integrity string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return errors.New("backup inconsistente")
	}
	var fkCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&fkCount); err != nil || fkCount != 0 {
		return errors.New("vínculos inválidos no backup")
	}
	var initCount int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM installation_state").Scan(&initCount); err != nil || initCount != 1 {
		return errors.New("instalação inválida no backup")
	}
	if err := sqlite.Migrate(ctx, db); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	_, _ = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	_, _ = db.ExecContext(ctx, "PRAGMA journal_mode=DELETE")
	if err := db.Close(); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		_ = os.Remove(stagedDB + suffix)
	}
	return nil
}

func isSQLiteFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var hdr [16]byte
	n, err := io.ReadFull(f, hdr[:])
	return err == nil && n == 16 && string(hdr[:]) == "SQLite format 3\x00"
}

func renameWithRetry(rename func(string, string) error, from, to string) error {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		if err := rename(from, to); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(time.Duration(attempt+1) * 80 * time.Millisecond)
	}
	return lastErr
}

// RestoreZip safely replaces the active database and uploads/config from a validated ZIP backup,
// creating a preventive backup beforehand and rolling back automatically if any step fails.
func (a *App) RestoreZip(ctx context.Context, sourceZip string) (string, error) {
	return a.restoreZip(ctx, sourceZip, func(from, to string) error {
		return renameWithRetry(os.Rename, from, to)
	})
}

func (a *App) restoreZip(ctx context.Context, sourceZip string, rename func(string, string) error) (string, error) {
	if a.dataDir == "" || a.dbPath == "" {
		return "", errors.New("diretório de dados não configurado")
	}
	tempRoot := filepath.Join(a.dataDir, "temp")
	if err := os.MkdirAll(tempRoot, 0700); err != nil {
		return "", err
	}
	stageDir, err := os.MkdirTemp(tempRoot, "restore-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stageDir)

	if isSQLiteFile(sourceZip) {
		// Legacy single-file SQLite (.db) backup support.
		stagedDB := filepath.Join(stageDir, "alece.db")
		in, err := os.Open(sourceZip)
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(stagedDB, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			_ = in.Close()
			return "", err
		}
		n, copyErr := io.Copy(out, io.LimitReader(in, maxBackupBytes+1))
		closeErr := out.Close()
		_ = in.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if n > maxBackupBytes {
			return "", errors.New("arquivo de backup excede o limite de tamanho permitido")
		}
		if err := validateAndMigrateStagedDB(ctx, stagedDB); err != nil {
			return "", err
		}
	} else {
		zr, err := zip.OpenReader(sourceZip)
		if err != nil {
			return "", fmt.Errorf("arquivo de backup inválido (use .zip ou .db gerado pelo ALECE): %w", err)
		}
		defer zr.Close()

		if len(zr.File) == 0 || len(zr.File) > maxBackupFiles {
			return "", errors.New("arquivo de backup fora dos limites permitidos")
		}
		if _, err := extractAndVerifyZip(ctx, zr.File, stageDir); err != nil {
			return "", err
		}
	}

	// Create preventive backup of current state before replacing anything.
	backupDir := a.BackupDir()
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", err
	}
	preventivePath := filepath.Join(backupDir, "preventive-"+time.Now().Format("20060102-150405.000000000")+".zip")
	if err := a.BackupZip(ctx, preventivePath); err != nil {
		return "", fmt.Errorf("falha ao criar backup preventivo: %w", err)
	}

	rollbackDir, err := os.MkdirTemp(tempRoot, "restore-prev-")
	if err != nil {
		return preventivePath, err
	}
	// Desfazer apenas movimentos concluídos, em ordem inversa. Se a
	// recuperação falhar, preservar os originais para recuperação manual.
	a.mu.Lock()
	defer a.mu.Unlock()
	_, _ = a.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err := a.db.Close(); err != nil {
		return preventivePath, err
	}
	type move struct{ from, to string }
	var moves []move
	transfer := func(from, to string) error {
		if err := rename(from, to); err != nil {
			return err
		}
		moves = append(moves, move{from, to})
		return nil
	}
	rollback := func(cause error) (string, error) {
		for i := len(moves) - 1; i >= 0; i-- {
			m := moves[i]
			if err := rename(m.to, m.from); err != nil {
				return preventivePath, errors.Join(cause, fmt.Errorf("recuperação manual necessária em %s: %w", rollbackDir, err))
			}
		}
		if _, err := os.Stat(a.dbPath); err != nil {
			return preventivePath, errors.Join(cause, err)
		}
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		db, err := sqlite.Open(recovery, a.dbPath)
		if err != nil {
			return preventivePath, errors.Join(cause, err)
		}
		a.db = db
		_ = os.Remove(rollbackDir)
		return preventivePath, cause
	}
	for _, name := range []string{"alece.db", "alece.db-wal", "alece.db-shm", "alece.db-journal", "uploads", "config"} {
		target := filepath.Join(a.dataDir, name)
		if strings.HasPrefix(name, "alece.db") {
			target = a.dbPath + strings.TrimPrefix(name, "alece.db")
		}
		if _, err := os.Lstat(target); os.IsNotExist(err) && name != "alece.db" {
			continue
		} else if err != nil {
			return rollback(err)
		}
		if err := transfer(target, filepath.Join(rollbackDir, name)); err != nil {
			return rollback(err)
		}
	}
	for _, name := range []string{"uploads", "config", "alece.db"} {
		from := filepath.Join(stageDir, name)
		target := filepath.Join(a.dataDir, name)
		if name == "alece.db" {
			target = a.dbPath
		}
		if _, err := os.Lstat(from); os.IsNotExist(err) && name != "alece.db" {
			continue
		} else if err != nil {
			return rollback(err)
		}
		if err := transfer(from, target); err != nil {
			return rollback(err)
		}
	}
	// O snapshot já foi migrado e verificado por extractAndVerifyZip.
	reopened, err := sqlite.Open(ctx, a.dbPath)
	if err != nil {
		return rollback(err)
	}
	a.db = reopened
	a.materializeAvatarBlobsToDisk(ctx)
	_ = os.RemoveAll(rollbackDir)
	_ = PruneDailyBackups(backupDir, 3)
	return preventivePath, nil
}

// FactoryReset safely resets the active database, uploads, and config back to a clean
// factory-default installation (ready for initial administrator setup), creating a
// preventive backup ZIP beforehand and rolling back automatically if any step fails.
func (a *App) FactoryReset(ctx context.Context) (string, error) {
	return a.factoryReset(ctx, func(from, to string) error {
		return renameWithRetry(os.Rename, from, to)
	})
}

func (a *App) factoryReset(ctx context.Context, rename func(string, string) error) (string, error) {
	if a.dataDir == "" || a.dbPath == "" {
		return "", errors.New("diretório de dados não configurado")
	}
	tempRoot := filepath.Join(a.dataDir, "temp")
	if err := os.MkdirAll(tempRoot, 0700); err != nil {
		return "", err
	}
	stageDir, err := os.MkdirTemp(tempRoot, "factory-reset-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stageDir)

	// Prepare a brand-new migrated empty SQLite database in staging.
	freshDBPath := filepath.Join(stageDir, "alece.db")
	freshDB, err := sqlite.Open(ctx, freshDBPath)
	if err != nil {
		return "", err
	}
	if err := sqlite.Migrate(ctx, freshDB); err != nil {
		_ = freshDB.Close()
		return "", err
	}
	_, _ = freshDB.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	_, _ = freshDB.ExecContext(ctx, "PRAGMA journal_mode=DELETE")
	if err := freshDB.Close(); err != nil {
		return "", err
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		_ = os.Remove(freshDBPath + suffix)
	}

	// Create preventive backup of current state before wiping anything.
	backupDir := a.BackupDir()
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", err
	}
	preventivePath := filepath.Join(backupDir, "preventive-factory-reset-"+time.Now().Format("20060102-150405.000000000")+".zip")
	if err := a.BackupZip(ctx, preventivePath); err != nil {
		return "", fmt.Errorf("falha ao criar backup preventivo: %w", err)
	}

	rollbackDir, err := os.MkdirTemp(tempRoot, "factory-reset-prev-")
	if err != nil {
		return preventivePath, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	_, _ = a.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	if err := a.db.Close(); err != nil {
		return preventivePath, err
	}
	type move struct{ from, to string }
	var moves []move
	transfer := func(from, to string) error {
		if err := rename(from, to); err != nil {
			return err
		}
		moves = append(moves, move{from, to})
		return nil
	}
	rollback := func(cause error) (string, error) {
		for i := len(moves) - 1; i >= 0; i-- {
			m := moves[i]
			if err := rename(m.to, m.from); err != nil {
				return preventivePath, errors.Join(cause, fmt.Errorf("recuperação manual necessária em %s: %w", rollbackDir, err))
			}
		}
		if _, err := os.Stat(a.dbPath); err != nil {
			return preventivePath, errors.Join(cause, err)
		}
		recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		db, err := sqlite.Open(recovery, a.dbPath)
		if err != nil {
			return preventivePath, errors.Join(cause, err)
		}
		a.db = db
		_ = os.Remove(rollbackDir)
		return preventivePath, cause
	}

	for _, name := range []string{"alece.db", "alece.db-wal", "alece.db-shm", "alece.db-journal", "uploads", "config"} {
		target := filepath.Join(a.dataDir, name)
		if strings.HasPrefix(name, "alece.db") {
			target = a.dbPath + strings.TrimPrefix(name, "alece.db")
		}
		if _, err := os.Lstat(target); os.IsNotExist(err) && name != "alece.db" {
			continue
		} else if err != nil {
			return rollback(err)
		}
		if err := transfer(target, filepath.Join(rollbackDir, name)); err != nil {
			return rollback(err)
		}
	}
	if err := transfer(freshDBPath, a.dbPath); err != nil {
		return rollback(err)
	}

	reopened, err := sqlite.Open(ctx, a.dbPath)
	if err != nil {
		return rollback(err)
	}
	a.db = reopened
	_ = os.RemoveAll(rollbackDir)
	_ = PruneDailyBackups(backupDir, 3)
	return preventivePath, nil
}

func (a *App) syncAvatarBlobsFromDisk(ctx context.Context) {
	if a.dataDir == "" {
		return
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	db := a.db
	if db == nil {
		return
	}
	rows, err := db.QueryContext(ctx, `
		SELECT id, avatar_path
		FROM users
		WHERE COALESCE(avatar_path, '') != '' AND avatar_data IS NULL
	`)
	if err != nil {
		return
	}
	type pending struct{ id, path string }
	var list []pending
	for rows.Next() {
		var p pending
		if rows.Scan(&p.id, &p.path) == nil {
			list = append(list, p)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return
	}
	_ = rows.Close()
	avatarsDir := filepath.Join(a.dataDir, "uploads", "avatars")
	for _, item := range list {
		clean := filepath.Base(item.path)
		if clean == "" || clean == "." || clean == ".." {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(avatarsDir, clean))
		if err != nil || len(raw) == 0 {
			continue
		}
		_, _ = db.ExecContext(ctx, `UPDATE users SET avatar_data = ? WHERE id = ?`, raw, item.id)
	}
}

func (a *App) materializeAvatarBlobsToDisk(ctx context.Context) {
	if a.dataDir == "" || a.db == nil {
		return
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT avatar_path, avatar_data
		FROM users
		WHERE COALESCE(avatar_path, '') != '' AND avatar_data IS NOT NULL
	`)
	if err != nil {
		return
	}
	defer rows.Close()
	avatarsDir := filepath.Join(a.dataDir, "uploads", "avatars")
	_ = os.MkdirAll(avatarsDir, 0700)
	for rows.Next() {
		var name string
		var raw []byte
		if rows.Scan(&name, &raw) != nil || len(raw) == 0 {
			continue
		}
		clean := filepath.Base(name)
		if clean == "" || clean == "." || clean == ".." {
			continue
		}
		dest := filepath.Join(avatarsDir, clean)
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			_ = os.WriteFile(dest, raw, 0600)
		}
	}
	_ = rows.Err()
}

// RestoreZipToDir extracts and validates a full ZIP backup into an empty target data directory
// (used by CLI --restore and initial Windows installer restore).
func RestoreZipToDir(ctx context.Context, sourceZip, targetDataDir string) error {
	zr, err := zip.OpenReader(sourceZip)
	if err != nil {
		return errors.New("arquivo de backup ZIP inválido")
	}
	defer zr.Close()

	if err := os.MkdirAll(targetDataDir, 0700); err != nil {
		return err
	}
	destDB := filepath.Join(targetDataDir, "alece.db")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(destDB + suffix); !os.IsNotExist(err) {
			return errors.New("use um destino vazio")
		}
	}

	stageDir, err := os.MkdirTemp(targetDataDir, ".alece-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)

	if _, err := extractAndVerifyZip(ctx, zr.File, stageDir); err != nil {
		return err
	}
	root := resolveRootDir(destDB)
	// As pastas pré-criadas pelo instalador podem estar vazias.
	var subs []string
	for _, sub := range []string{"uploads", "config"} {
		if _, err := os.Stat(filepath.Join(stageDir, sub)); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		target := filepath.Join(root, sub)
		if err := filepath.WalkDir(target, func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !d.IsDir() {
				return errors.New("o destino contém arquivos auxiliares")
			}
			return nil
		}); err != nil && !os.IsNotExist(err) {
			return err
		}
		subs = append(subs, sub)
	}
	var created []string
	undo := func(err error) error {
		for i := len(created) - 1; i >= 0; i-- {
			err = errors.Join(err, os.Remove(created[i]))
		}
		return err
	}
	for _, sub := range subs {
		src := filepath.Join(stageDir, sub)
		err := filepath.WalkDir(src, func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(stageDir, p)
			if e != nil {
				return e
			}
			dest := filepath.Join(root, rel)
			if d.IsDir() {
				e = os.Mkdir(dest, 0700)
				if os.IsExist(e) {
					return nil
				}
			} else {
				e = placeNewFile(p, dest)
			}
			if e == nil {
				created = append(created, dest)
			}
			return e
		})
		if err != nil {
			return undo(err)
		}
	}
	if err := placeNewFile(filepath.Join(stageDir, "alece.db"), destDB); err != nil {
		return undo(err)
	}
	return nil
}

// Restore valida uma cópia privada (.db ou .zip) e nunca substitui um banco existente.
func Restore(ctx context.Context, source, dest string) error {
	if strings.EqualFold(filepath.Ext(source), ".zip") {
		return RestoreZipToDir(ctx, source, filepath.Dir(dest))
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".alece-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "checked.db")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	var integrity string
	var count int
	if err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		return errors.New("backup inconsistente")
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&count); err != nil || count != 0 {
		return errors.New("vínculos inválidos")
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM installation_state").Scan(&count); err != nil || count != 1 {
		return errors.New("instalação inválida")
	}
	if err = sqlite.Migrate(ctx, db); err != nil {
		return err
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return err
	}
	if _, err = db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return err
	}
	var jm string
	if err = db.QueryRowContext(ctx, "PRAGMA journal_mode=DELETE").Scan(&jm); err != nil {
		return err
	}
	if err = db.Close(); err != nil {
		return err
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if _, err = os.Lstat(dest + suffix); !os.IsNotExist(err) {
			return errors.New("use um destino vazio")
		}
	}
	return placeNewFile(path, dest)
}
