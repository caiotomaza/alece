package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"alece/internal/identity"
	"alece/internal/storage/sqlite"
	"alece/internal/updater"
)

type AutoBackupItem struct {
	Name       string `json:"name"`
	Date       string `json:"date"`
	SizeBytes  int64  `json:"size_bytes"`
	ModifiedAt string `json:"modified_at"`
}

type Options struct {
	DataDir          string
	BackupDir        string
	OnActivity       func()
	OnBye            func()
	GetDB            func() *sql.DB
	CreateBackupZip  func(ctx context.Context, dest string) error
	RestoreBackupZip func(ctx context.Context, source string) (string, error)
	FactoryReset     func(ctx context.Context) (string, error)
	ListAutoBackups  func() ([]AutoBackupItem, error)
	PruneBackups     func() error
	PreFlightCheck   func(ctx context.Context) any
}

func (a *api) backupDir() string {
	if strings.TrimSpace(a.opts.BackupDir) != "" {
		return filepath.Clean(a.opts.BackupDir)
	}
	if strings.TrimSpace(a.opts.DataDir) != "" {
		return filepath.Join(a.opts.DataDir, "backups")
	}
	return ""
}

var safeAutoBackupName = regexp.MustCompile(`^[A-Za-z0-9._-]+\.(zip|db)$`)
var dateInBackupName = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

func (a *api) requireAdmin(w http.ResponseWriter, r *http.Request) (identity.User, bool) {
	u := a.identityRepo()
	user, err := u.Authenticate(r.Context(), sessionToken(r))
	if err != nil {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return identity.User{}, false
	}
	if user.Role != identity.Admin {
		http.Error(w, "Sem permissão para esta operação.", http.StatusForbidden)
		return identity.User{}, false
	}
	return user, true
}

func (a *api) downloadBackup(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Minute))
	if a.opts.CreateBackupZip == nil {
		http.Error(w, "Backup indisponível neste modo de execução.", http.StatusServiceUnavailable)
		return
	}
	tmpDir, err := os.MkdirTemp("", ".alece-dl-")
	if err != nil {
		http.Error(w, "Falha ao preparar backup.", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)

	filename := "alece-backup-" + time.Now().Format("2006-01-02-150405") + ".zip"
	dest := filepath.Join(tmpDir, filename)
	if err := a.opts.CreateBackupZip(r.Context(), dest); err != nil {
		a.recordAudit(r.Context(), sqlite.AuditEntry{
			ActorID:    user.ID,
			ActorName:  user.DisplayName,
			ActorRole:  string(user.Role),
			Action:     "backup.downloaded",
			EntityType: "backup",
			Summary:    "Falha ao gerar backup manual",
			Outcome:    "failure",
		}, nil)
		http.Error(w, "Não foi possível gerar o backup. Confira espaço e permissões.", http.StatusInternalServerError)
		return
	}

	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "backup.downloaded",
		EntityType: "backup",
		EntityID:   filename,
		Summary:    "Backup completo baixado manualmente",
		Outcome:    "success",
	}, nil)

	f, err := os.Open(dest)
	if err != nil {
		http.Error(w, "Falha ao ler arquivo de backup.", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = io.Copy(w, f)
}

func (a *api) createManualBackup(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	backupDir := a.backupDir()
	if a.opts.CreateBackupZip == nil || backupDir == "" {
		http.Error(w, "Backup indisponível neste modo de execução.", http.StatusServiceUnavailable)
		return
	}
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		http.Error(w, "Não foi possível preparar a pasta de backups.", http.StatusInternalServerError)
		return
	}
	now := time.Now()
	filename := "alece-backup-" + now.Format("2006-01-02-150405") + ".zip"
	dest := filepath.Join(backupDir, filename)
	if err := a.opts.CreateBackupZip(r.Context(), dest); err != nil {
		a.recordAudit(r.Context(), sqlite.AuditEntry{
			ActorID:    user.ID,
			ActorName:  user.DisplayName,
			ActorRole:  string(user.Role),
			Action:     "backup.created",
			EntityType: "backup",
			Summary:    "Falha ao gerar backup manual",
			Outcome:    "failure",
		}, nil)
		http.Error(w, "Não foi possível gerar o backup. Confira espaço e permissões.", http.StatusInternalServerError)
		return
	}
	if a.opts.PruneBackups != nil {
		_ = a.opts.PruneBackups()
	}
	info, err := os.Stat(dest)
	var size int64
	modAt := now.UTC().Format(time.RFC3339)
	if err == nil {
		size = info.Size()
		modAt = info.ModTime().UTC().Format(time.RFC3339)
	}
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "backup.created",
		EntityType: "backup",
		EntityID:   filename,
		Summary:    "Backup completo salvo manualmente: " + filename,
		Outcome:    "success",
	}, nil)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(AutoBackupItem{
		Name:       filename,
		Date:       now.Format("2006-01-02"),
		SizeBytes:  size,
		ModifiedAt: modAt,
	})
}

func (a *api) openBackupLocation(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	if updater.DetectRuntimeMode() == updater.ModeDockerNAS {
		http.Error(w, "Abrir pasta não está disponível em modo NAS/Docker.", http.StatusBadRequest)
		return
	}
	backupDir := a.backupDir()
	if backupDir == "" {
		http.Error(w, "Pasta de backups indisponível.", http.StatusServiceUnavailable)
		return
	}
	var payload struct {
		Name string `json:"name"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	_ = json.NewDecoder(r.Body).Decode(&payload)
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		http.Error(w, "Não foi possível acessar a pasta de backups.", http.StatusInternalServerError)
		return
	}
	target := backupDir
	selectFile := false
	if payload.Name != "" {
		clean := filepath.Base(payload.Name)
		if !safeAutoBackupName.MatchString(clean) || strings.Contains(clean, "..") {
			http.Error(w, "Nome de arquivo inválido.", http.StatusBadRequest)
			return
		}
		candidate := filepath.Join(backupDir, clean)
		if _, err := os.Stat(candidate); err == nil {
			target = candidate
			selectFile = true
		}
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		absTarget = target
	}
	if err := openFileManager(absTarget, selectFile); err != nil {
		http.Error(w, "Não foi possível abrir o gerenciador de arquivos.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"path": absTarget})
}

func (a *api) listAutoBackups(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	w.Header().Set("X-Alece-Runtime-Mode", string(updater.DetectRuntimeMode()))
	if backupDir := a.backupDir(); backupDir != "" {
		entries, err := os.ReadDir(backupDir)
		if err != nil {
			if os.IsNotExist(err) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("[]"))
				return
			}
			http.Error(w, "Não foi possível listar o registro de backups.", http.StatusInternalServerError)
			return
		}
		items := []AutoBackupItem{}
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
			date := dateInBackupName.FindString(name)
			if date == "" {
				date = info.ModTime().Format("2006-01-02")
			}
			items = append(items, AutoBackupItem{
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
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
		return
	}
	if a.opts.ListAutoBackups == nil {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
		return
	}
	items, err := a.opts.ListAutoBackups()
	if err != nil {
		http.Error(w, "Não foi possível listar o registro de backups.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func (a *api) downloadAutoBackup(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	backupDir := a.backupDir()
	if !safeAutoBackupName.MatchString(name) || strings.Contains(name, "..") || backupDir == "" {
		http.NotFound(w, r)
		return
	}
	fullPath := filepath.Join(backupDir, filepath.Base(name))
	f, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "backup.auto_downloaded",
		EntityType: "backup",
		EntityID:   name,
		Summary:    "Backup baixado: " + name,
		Outcome:    "success",
	}, nil)

	if strings.HasSuffix(name, ".zip") {
		w.Header().Set("Content-Type", "application/zip")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	_, _ = io.Copy(w, f)
}

func (a *api) restoreBackup(w http.ResponseWriter, r *http.Request) {
	a.maintenance.RLock()
	user, ok := a.requireAdmin(w, r)
	a.maintenance.RUnlock()
	if !ok {
		return
	}
	if a.opts.RestoreBackupZip == nil {
		http.Error(w, "Restauração indisponível neste modo de execução.", http.StatusServiceUnavailable)
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(10 * time.Minute))
	_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Minute))

	const maxUpload = 512 << 20 // 512 MiB
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+4096)

	tmpDir, err := os.MkdirTemp("", ".alece-upload-")
	if err != nil {
		http.Error(w, "Falha ao preparar área temporária.", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)
	uploadedZip := filepath.Join(tmpDir, "restore.zip")

	var src io.Reader
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "Não foi possível ler o arquivo enviado.", http.StatusBadRequest)
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "Selecione um arquivo de backup (.zip).", http.StatusBadRequest)
			return
		}
		defer file.Close()
		src = file
	} else {
		src = r.Body
	}

	out, err := os.OpenFile(uploadedZip, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		http.Error(w, "Falha ao gravar arquivo temporário.", http.StatusInternalServerError)
		return
	}
	written, err := io.Copy(out, src)
	if err != nil {
		_ = out.Close()
		http.Error(w, "Falha ao receber o arquivo de backup.", http.StatusBadRequest)
		return
	}
	if err := out.Close(); err != nil {
		http.Error(w, "Falha ao finalizar o arquivo temporário.", http.StatusInternalServerError)
		return
	}
	if written == 0 {
		slog.Error("backup.restore.empty", "actor", user.DisplayName, "content_type", r.Header.Get("Content-Type"))
		http.Error(w, "O arquivo de backup recebido está vazio (0 bytes).", http.StatusBadRequest)
		return
	}

	// Adquire exclusividade apenas para a janela de backup preventivo + troca atômica do banco.
	a.maintenance.Lock()
	defer a.maintenance.Unlock()
	// Revalida que a sessão administrativa continua válida imediatamente antes de substituir a base.
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}

	preventivePath, err := a.opts.RestoreBackupZip(r.Context(), uploadedZip)
	if err != nil {
		head := make([]byte, 16)
		if hf, hErr := os.Open(uploadedZip); hErr == nil {
			n, _ := hf.Read(head)
			head = head[:n]
			_ = hf.Close()
		}
		slog.Error("backup.restore.failed", "error", err, "actor", user.DisplayName, "content_type", r.Header.Get("Content-Type"), "bytes", written, "head_hex", fmt.Sprintf("%x", head))
		a.recordAudit(r.Context(), sqlite.AuditEntry{
			ActorID:    user.ID,
			ActorName:  user.DisplayName,
			ActorRole:  string(user.Role),
			Action:     "backup.restored",
			EntityType: "backup",
			Summary:    "Falha ao restaurar backup",
			Outcome:    "failure",
		}, nil)
		http.Error(w, "Restauração recusada. Verifique se o arquivo é um backup íntegro (.zip ou .db) gerado pelo ALECE.", http.StatusUnprocessableEntity)
		return
	}

	// Record audit in the newly restored database and clear session cookie (all sessions invalidated).
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "backup.restored",
		EntityType: "backup",
		EntityID:   filepath.Base(preventivePath),
		Summary:    "Backup completo restaurado com sucesso",
		Outcome:    "success",
	}, map[string]any{"preventive_backup": filepath.Base(preventivePath)})

	http.SetCookie(w, &http.Cookie{
		Name:     "alece",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"restored":          true,
		"preventive_backup": filepath.Base(preventivePath),
	})
}

func (a *api) factoryReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	body, err := readBody(w, r)
	if err != nil {
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "Requisição inválida.", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Password) == "" {
		http.Error(w, "Informe a senha do usuário administrador.", http.StatusBadRequest)
		return
	}

	a.maintenance.RLock()
	user, ok := a.requireAdmin(w, r)
	var verifyErr error
	if ok {
		idRepo, repoErr := sqlite.NewIdentityRepository(a.currentDB())
		if repoErr != nil {
			verifyErr = repoErr
		} else {
			_, verifyErr = idRepo.VerifyAdminPassword(r.Context(), sessionToken(r), req.Password)
		}
	}
	a.maintenance.RUnlock()
	if !ok {
		return
	}
	if verifyErr != nil {
		switch {
		case errors.Is(verifyErr, identity.ErrInvalidCredentials):
			http.Error(w, "Senha do administrador incorreta.", http.StatusUnauthorized)
		case errors.Is(verifyErr, identity.ErrRateLimited):
			http.Error(w, "Muitas tentativas incorretas. Aguarde alguns minutos e tente novamente.", http.StatusTooManyRequests)
		case errors.Is(verifyErr, identity.ErrForbidden):
			http.Error(w, "Apenas administradores podem restaurar o modo de fábrica.", http.StatusForbidden)
		default:
			http.Error(w, "Não foi possível validar a senha do administrador.", http.StatusInternalServerError)
		}
		return
	}
	if a.opts.FactoryReset == nil {
		http.Error(w, "Restauração para o modo de fábrica indisponível neste modo de execução.", http.StatusServiceUnavailable)
		return
	}

	a.maintenance.Lock()
	defer a.maintenance.Unlock()
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}

	preventivePath, err := a.opts.FactoryReset(r.Context())
	if err != nil {
		slog.Error("backup.factory_reset.failed", "error", err, "actor", user.DisplayName)
		a.recordAudit(r.Context(), sqlite.AuditEntry{
			ActorID:    user.ID,
			ActorName:  user.DisplayName,
			ActorRole:  string(user.Role),
			Action:     "backup.factory_reset",
			EntityType: "backup",
			Summary:    "Falha ao restaurar para o modo de fábrica",
			Outcome:    "failure",
		}, nil)
		http.Error(w, "Não foi possível restaurar o ALECE para o modo de fábrica.", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "alece",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecureRequest(r),
		SameSite: http.SameSiteStrictMode,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"reset":             true,
		"preventive_backup": filepath.Base(preventivePath),
	})
}

func (a *api) exportAuditLog(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	var filter sqlite.AuditFilter
	body, err := readBody(w, r)
	if err != nil || (len(body) > 0 && json.Unmarshal(body, &filter) != nil) {
		http.Error(w, "Filtros inválidos.", http.StatusBadRequest)
		return
	}

	repo := sqlite.NewAuditRepository(a.currentDB())
	content, err := repo.ExportLog(r.Context(), filter)
	if err != nil {
		http.Error(w, "Não foi possível exportar os logs.", http.StatusInternalServerError)
		return
	}

	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "audit.exported",
		EntityType: "audit",
		Summary:    "Logs de auditoria exportados em .log",
		Outcome:    "success",
	}, map[string]any{
		"month":     filter.Month,
		"actor_id":  filter.ActorID,
		"action":    filter.Action,
		"ids_count": len(filter.IDs),
	})

	filename := "alece-auditoria-" + time.Now().Format("2006-01-02") + ".log"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = io.WriteString(w, content)
}
