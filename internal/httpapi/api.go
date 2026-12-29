package httpapi

import (
	"alece/internal/accounts"
	"alece/internal/cards"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/imports"
	"alece/internal/income"
	"alece/internal/ledger"
	"alece/internal/storage/sqlite"
	"alece/internal/updater"
	"alece/web"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type input struct {
	IDs                                                                                    []string
	Admin                                                                                  bool
	Remember                                                                               *bool
	Entry                                                                                  sqlite.PortfolioEntry
	Group                                                                                  []sqlite.PaymentItem
	AppPassword                                                                            string
	Evidence                                                                               sqlite.Evidence
	Plan                                                                                   sqlite.Plan
	Audit                                                                                  sqlite.AuditFilter
	Profile, ID, Month, Date, Key, Identifier, Password, Email, Code, Confirmation, UserID string
	Permissions                                                                            identity.Permissions
	Registration                                                                           identity.Registration
	ProfileData                                                                            accounts.ProfileInput
	Account                                                                                accounts.AccountInput
	Update                                                                                 accounts.AccountUpdate
	Income                                                                                 income.Receipt
	IncomeSchedule                                                                         sqlite.IncomeScheduleInput
	Transfer                                                                               accounts.Transfer
	Expense                                                                                expenses.Expense
	ExpenseEntry                                                                           expenseEntryInput
	Payment                                                                                expenses.PaymentRequest
	Card                                                                                   cards.Card
	Purchase                                                                               cards.Purchase
	InvoicePayment                                                                         cards.PaymentRequest
	Recurrence                                                                             expenses.Recurrence
}

type expenseEntryInput struct {
	ExpenseName string       `json:"expense_name"`
	Category    string       `json:"category"`
	Description string       `json:"description"`
	AccountID   string       `json:"account_id"`
	Amount      ledger.Cents `json:"amount_cents"`
	Date        string       `json:"date"`
	Competence  string       `json:"competence"`
	Key         string       `json:"idempotency_key"`
}

type api struct {
	mail        *mailer
	runner      *imports.Runner
	db          *sql.DB
	opts        Options
	idMu        sync.RWMutex
	idDB        *sql.DB
	idRepo      *sqlite.IdentityRepository
	maintenance sync.RWMutex
}

func Serve(db *sql.DB, health HealthChecker) (http.Handler, error) {
	return ServeWithOptions(db, health, Options{})
}

func ServeWithOptions(db *sql.DB, health HealthChecker, opts Options) (http.Handler, error) {
	idRepo, err := sqlite.NewIdentityRepository(db)
	if err != nil {
		return nil, err
	}
	a := &api{
		mail:   &mailer{send: gmail},
		runner: importer(),
		db:     db,
		opts:   opts,
		idDB:   db,
		idRepo: idRepo,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/preview", a.preview)
	mux.HandleFunc("POST /api/import/analyze", a.analyzeImport)
	mux.HandleFunc("POST /api/import/apply", a.applyImport)
	mux.HandleFunc("GET /api/import/analyses", a.listImportAnalyses)
	mux.HandleFunc("GET /api/import/analyses/get", a.getImportAnalysis)
	mux.HandleFunc("POST /api/import/analyses/save", a.saveImportAnalysis)
	mux.HandleFunc("POST /api/import/analyses/delete", a.deleteImportAnalysis)
	mux.HandleFunc("POST /api/avatar", a.uploadAvatar)
	mux.HandleFunc("DELETE /api/avatar", a.deleteAvatar)
	mux.HandleFunc("GET /api/avatar/{id}", a.serveAvatar)
	mux.HandleFunc("GET /api/backup/download", a.downloadBackup)
	mux.HandleFunc("POST /api/backup/run", a.createManualBackup)
	mux.HandleFunc("POST /api/backup/open-location", a.openBackupLocation)
	mux.HandleFunc("GET /api/backup/auto", a.listAutoBackups)
	mux.HandleFunc("GET /api/backup/auto/{name}", a.downloadAutoBackup)
	mux.HandleFunc("POST /api/backup/restore", a.restoreBackup)
	mux.HandleFunc("POST /api/backup/factory-reset", a.factoryReset)
	mux.HandleFunc("POST /api/audit/export", a.exportAuditLog)
	mux.HandleFunc("GET /api/update/status", a.updateStatus)
	mux.HandleFunc("POST /api/update/settings", a.updateSettings)
	mux.HandleFunc("POST /api/update/check", a.updateCheck)
	mux.HandleFunc("GET /api/hosting/status", a.hostingStatus)
	mux.HandleFunc("POST /api/hosting/session/block", a.hostingBlockSession)
	mux.HandleFunc("POST /api/hosting/session/remove", a.hostingRemoveSession)
	mux.HandleFunc("POST /api/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/bye", func(w http.ResponseWriter, r *http.Request) {
		if a.opts.OnBye != nil {
			a.opts.OnBye()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /healthz", New(health))
	mux.Handle("GET /", web.Handler())
	mux.HandleFunc("POST /api/{action}", a.handle)
	core := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.opts.OnActivity != nil && r.URL.Path != "/healthz" && r.URL.Path != "/api/bye" {
			a.opts.OnActivity()
		}
		w.Header().Set("X-Alece", "local")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' http: https:; img-src 'self' data: blob: http: https:; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'; style-src 'self' 'unsafe-inline'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		// /healthz permanece sempre responsivo; POST /api/backup/restore e POST /api/backup/factory-reset
		// adquirem a.maintenance.Lock() somente após autenticar/validar a operação.
		isMaintenanceWrite := r.Method == http.MethodPost &&
			(r.URL.Path == "/api/backup/restore" || r.URL.Path == "/api/backup/factory-reset")
		if r.URL.Path != "/healthz" && !isMaintenanceWrite {
			a.maintenance.RLock()
			defer a.maintenance.RUnlock()
		}
		mux.ServeHTTP(w, r)
	})
	csrfProtected := http.NewCrossOriginProtection().Handler(core)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if isCrossOriginDesktopRequest(origin, r.Host) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Alece-Client")
			w.Header().Set("Access-Control-Expose-Headers", "X-Alece, Content-Disposition, X-Alece-Runtime-Mode")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			// Cross-origin desktop requests must authenticate solely via Authorization: Bearer,
			// never via ambient browser cookies (prevents cross-port localhost CSRF).
			if r.Header.Get("Cookie") != "" {
				r = r.Clone(r.Context())
				r.Header.Del("Cookie")
			}
			core.ServeHTTP(w, r)
			return
		}
		csrfProtected.ServeHTTP(w, r)
	})
	return recoverMiddleware(inner), nil
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("httpapi.panic_recovered", "method", r.Method, "path", r.URL.Path, "panic", rec)
				http.Error(w, "Erro interno inesperado.", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	v := strings.TrimSpace(os.Getenv("ALECE_COOKIE_SECURE"))
	return strings.EqualFold(v, "true") || v == "1"
}

func isDesktopClientOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "wails":
	default:
		return false
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Path != "" && u.Path != "/" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "wails.localhost" || host == "localhost" || host == "127.0.0.1"
}

func isCrossOriginDesktopRequest(origin, reqHost string) bool {
	if !isDesktopClientOrigin(origin) {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if reqHost != "" && strings.EqualFold(u.Host, strings.TrimSpace(reqHost)) {
		return false
	}
	return true
}

func (a *api) currentDB() *sql.DB {
	if a.opts.GetDB != nil {
		if db := a.opts.GetDB(); db != nil {
			return db
		}
	}
	return a.db
}

func (a *api) identityRepo() *sqlite.IdentityRepository {
	db := a.currentDB()
	a.idMu.RLock()
	if a.idRepo != nil && a.idDB == db {
		repo := a.idRepo
		a.idMu.RUnlock()
		return repo
	}
	a.idMu.RUnlock()

	a.idMu.Lock()
	defer a.idMu.Unlock()
	if a.idRepo != nil && a.idDB == db {
		return a.idRepo
	}
	if repo, err := sqlite.NewIdentityRepository(db); err == nil {
		a.idDB = db
		a.idRepo = repo
	}
	return a.idRepo
}

func (a *api) recordAudit(ctx context.Context, entry sqlite.AuditEntry, details map[string]any) {
	_ = sqlite.NewAuditRepository(a.currentDB()).Record(ctx, entry, details)
}

func sessionToken(r *http.Request) string {
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if tok := strings.TrimSpace(auth[7:]); tok != "" {
			return tok
		}
	}
	if c, e := r.Cookie("alece"); e == nil {
		return c.Value
	}
	return ""
}

func (a *api) handle(w http.ResponseWriter, r *http.Request) {
	media, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var q input
	body, err := readBody(w, r)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "Os dados enviados excedem o limite máximo permitido.", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Não foi possível ler os dados enviados.", http.StatusBadRequest)
		return
	}
	if parseErr != nil || media != "application/json" || json.Unmarshal(body, &q) != nil {
		http.Error(w, "Dados inválidos. Confira os campos enviados.", http.StatusBadRequest)
		return
	}
	token := sessionToken(r)
	result, err := a.run(w, r, token, q)
	if err != nil {
		code, msg := classifyAPIError(err)
		http.Error(w, msg, code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func classifyAPIError(err error) (int, string) {
	switch {
	case errors.Is(err, identity.ErrRateLimited):
		return http.StatusTooManyRequests, "Muitas tentativas. Aguarde 15 minutos."
	case errors.Is(err, identity.ErrInvalidRecovery):
		return http.StatusUnauthorized, "E-mail ou código inválido."
	case errors.Is(err, identity.ErrInvalidCredentials):
		return http.StatusUnauthorized, "Confira suas credenciais ou entre novamente."
	case errors.Is(err, sqlite.ErrLastAdmin):
		return http.StatusConflict, "Não é possível remover ou rebaixar o último administrador ativo da instalação."
	case errors.Is(err, identity.ErrForbidden):
		return http.StatusForbidden, "Sem permissão para esta operação."
	case errors.Is(err, identity.ErrInitialized):
		return http.StatusConflict, "O administrador inicial já foi configurado nesta instalação."
	case errors.Is(err, sqlite.ErrIdempotencyConflict):
		return http.StatusConflict, "Esta operação já foi registrada com dados diferentes. Atualize a tela antes de tentar novamente."
	case errors.Is(err, sqlite.ErrReversalConflict), errors.Is(err, sqlite.ErrCardReversalConflict):
		return http.StatusConflict, "Este estorno já foi registrado ou não pode ser aplicado neste lançamento."
	case errors.Is(err, expenses.ErrAlreadyPaid):
		return http.StatusConflict, "Esta despesa já está quitada."
	case errors.Is(err, accounts.ErrLastProfile):
		return http.StatusConflict, "Não é possível arquivar o último perfil ativo da instalação."
	case errors.Is(err, expenses.ErrInsufficientBalance), errors.Is(err, cards.ErrInsufficientBalance), errors.Is(err, sqlite.ErrInsufficientFunds):
		return http.StatusUnprocessableEntity, "Saldo insuficiente na conta selecionada."
	case errors.Is(err, expenses.ErrUnknownBalance), errors.Is(err, sqlite.ErrUnknownFunds):
		return http.StatusUnprocessableEntity, "A conta selecionada não tem saldo conhecido."
	case errors.Is(err, expenses.ErrAccountUnavailable), errors.Is(err, accounts.ErrUnavailable), errors.Is(err, sqlite.ErrAccountUnavailable), errors.Is(err, sqlite.ErrProfileUnavailable):
		return http.StatusUnprocessableEntity, "A conta ou perfil selecionado está arquivado ou indisponível."
	case errors.Is(err, sqlite.ErrMovementDate):
		return http.StatusUnprocessableEntity, "A data informada não é válida para o histórico desta conta."
	case errors.Is(err, sqlite.ErrRecurrenceHistory):
		return http.StatusConflict, "Não é possível alterar competências já liquidadas desta recorrência."
	case errors.Is(err, ledger.ErrOverflow):
		return http.StatusUnprocessableEntity, "O valor informado excede o limite numérico suportado."
	default:
		return http.StatusUnprocessableEntity, "Não foi possível concluir. Confira os campos, as datas e os valores."
	}
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
}

func (a *api) run(w http.ResponseWriter, r *http.Request, t string, q input) (any, error) {
	ctx := r.Context()
	op := r.PathValue("action")
	db := a.currentDB()
	u := a.identityRepo()
	cookie := &http.Cookie{Name: "alece", Path: "/", HttpOnly: true, Secure: isSecureRequest(r), SameSite: http.SameSiteStrictMode}
	switch op {
	case "status":
		var initialized bool
		err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM installation_state)").Scan(&initialized)
		if err != nil {
			return nil, err
		}
		user, _ := u.Authenticate(ctx, t)
		if user.ID != "" {
			osName, appName := detectClientMeta(r)
			u.TouchSession(ctx, t, extractClientIP(r), osName, appName)
		}
		if user.ID != "" && u.IsPersistentSession(ctx, t) {
			cookie.Value = t
			cookie.MaxAge = 315360000
			cookie.Expires = time.Now().UTC().AddDate(10, 0, 0)
			http.SetCookie(w, cookie)
		}
		return map[string]any{
			"initialized":  initialized,
			"user":         user,
			"runtime_mode": updater.DetectRuntimeMode(),
			"version":      updater.CurrentVersion,
		}, nil
	case "bootstrap":
		created, err := u.Bootstrap(ctx, q.Registration)
		if err == nil {
			a.recordAudit(ctx, sqlite.AuditEntry{
				ActorID:    created.ID,
				ActorName:  created.DisplayName,
				ActorRole:  string(created.Role),
				Action:     "auth.bootstrap",
				EntityType: "user",
				EntityID:   created.ID,
				Summary:    "Administrador inicial criado",
				Outcome:    "success",
			}, nil)
		}
		return created, err
	case "login":
		remember := q.Remember == nil || *q.Remember
		token, err := u.LoginRemember(ctx, q.Identifier, q.Password, remember)
		if err != nil {
			a.recordAudit(ctx, sqlite.AuditEntry{
				Action:     "auth.login_failed",
				EntityType: "session",
				Summary:    "Tentativa de login recusada",
				Outcome:    "failure",
			}, map[string]any{"identifier": q.Identifier})
			return nil, err
		}
		osName, appName := detectClientMeta(r)
		u.TouchSession(ctx, token, extractClientIP(r), osName, appName)
		if loggedUser, authErr := u.Authenticate(ctx, token); authErr == nil {
			a.recordAudit(ctx, sqlite.AuditEntry{
				ActorID:    loggedUser.ID,
				ActorName:  loggedUser.DisplayName,
				ActorRole:  string(loggedUser.Role),
				Action:     "auth.login",
				EntityType: "session",
				EntityID:   loggedUser.ID,
				Summary:    "Sessão iniciada",
				Outcome:    "success",
			}, nil)
		}
		cookie.Value = token
		if remember {
			cookie.MaxAge = 315360000
			cookie.Expires = time.Now().UTC().AddDate(10, 0, 0)
		}
		http.SetCookie(w, cookie)
		return map[string]any{"ok": true, "token": token}, nil
	case "recover":
		err := u.RecoverPassword(ctx, q.Email, q.Code, q.Password, q.Confirmation)
		outcome := "success"
		summary := "Senha recuperada com código de recuperação"
		if err != nil {
			outcome = "failure"
			summary = "Falha na recuperação de senha"
		}
		a.recordAudit(ctx, sqlite.AuditEntry{
			Action:     "auth.password_recovered",
			EntityType: "user",
			Summary:    summary,
			Outcome:    outcome,
		}, map[string]any{"email": q.Email})
		return true, err
	case "logout":
		if loggedUser, authErr := u.Authenticate(ctx, t); authErr == nil {
			a.recordAudit(ctx, sqlite.AuditEntry{
				ActorID:    loggedUser.ID,
				ActorName:  loggedUser.DisplayName,
				ActorRole:  string(loggedUser.Role),
				Action:     "auth.logout",
				EntityType: "session",
				EntityID:   loggedUser.ID,
				Summary:    "Sessão encerrada",
				Outcome:    "success",
			}, nil)
		}
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
		return true, u.Logout(ctx, t)
	}

	user, err := u.Authenticate(ctx, t)
	if err != nil {
		return nil, identity.ErrInvalidCredentials
	}
	osName, appName := detectClientMeta(r)
	u.TouchSession(ctx, t, extractClientIP(r), osName, appName)
	audit := func(action, entityType, entityID, profileID, summary string, details map[string]any) {
		a.recordAudit(ctx, sqlite.AuditEntry{
			ActorID:    user.ID,
			ActorName:  user.DisplayName,
			ActorRole:  string(user.Role),
			Action:     action,
			EntityType: entityType,
			EntityID:   entityID,
			ProfileID:  profileID,
			Summary:    summary,
			Outcome:    "success",
		}, details)
	}

	p, id, m := q.Profile, q.ID, q.Month
	acc := sqlite.NewAccountsRepository(db)
	mov := sqlite.NewMovementsRepository(db)
	exp := sqlite.NewExpensesRepository(db)
	card := sqlite.NewCardsRepository(db)
	rec := sqlite.NewRecurrencesRepository(db)

	switch op {
	case "auditLogs":
		if user.Role != identity.Admin {
			return nil, identity.ErrForbidden
		}
		return sqlite.NewAuditRepository(db).List(ctx, q.Audit)
	case "mailStatus", "mailTest", "mailConfigure":
		if user.Role != identity.Admin {
			return nil, identity.ErrForbidden
		}
		if op == "mailStatus" {
			return a.mail.status(), nil
		}
		if op == "mailTest" {
			res, err := a.mail.test(ctx, user.Email)
			audit("mail.tested", "mail", "", "", "Teste de envio de e-mail executado", nil)
			return res, err
		}
		if err := u.ConfirmPassword(ctx, t, q.Password); err != nil {
			return nil, err
		}
		if err := a.mail.configure(q.Email, q.AppPassword); err != nil {
			return nil, err
		}
		summary := "Envio de e-mail configurado"
		if q.Email == "" {
			summary = "Envio de e-mail desativado"
		}
		audit("mail.configured", "mail", "", "", summary, map[string]any{"sender": q.Email})
		return true, nil
	case "updateExpense":
		if err := exp.Change(ctx, t, p, id, m, &q.Expense); err != nil {
			return nil, err
		}
		audit("expense.updated", "expense", id, p, "Despesa atualizada", map[string]any{"month": m})
		return true, nil
	case "deleteExpense":
		if err := exp.Change(ctx, t, p, id, m, nil); err != nil {
			return nil, err
		}
		audit("expense.deleted", "expense", id, p, "Despesa excluída", map[string]any{"month": m})
		return true, nil
	case "deletePortfolio":
		if err := sqlite.NewFinanceRepository(db).RemoveEntries(ctx, t, p, q.IDs); err != nil {
			return nil, err
		}
		audit("portfolio.deleted", "portfolio", "", p, "Registros de investimento/objetivo excluídos", map[string]any{"count": len(q.IDs)})
		return true, nil
	case "periods":
		if err := exp.SyncMonths(ctx, t, p); err != nil {
			return nil, err
		}
		return sqlite.NewFinanceRepository(db).Periods(ctx, t, p)
	case "statement":
		return acc.Statement(ctx, t, p, id, m)
	case "lastIncome":
		return sqlite.NewFinanceRepository(db).LastIncome(ctx, t, p)
	case "rights":
		return identity.Permissions{View: u.Authorize(ctx, t, p, identity.View) == nil, Edit: u.Authorize(ctx, t, p, identity.Edit) == nil, Delete: u.Authorize(ctx, t, p, identity.Delete) == nil}, nil
	case "plan":
		return sqlite.NewFinanceRepository(db).Plan(ctx, t, p, m, nil)
	case "savePlan":
		res, err := sqlite.NewFinanceRepository(db).Plan(ctx, t, p, m, &q.Plan)
		if err == nil {
			audit("plan.updated", "plan", m, p, "Planejamento mensal atualizado", map[string]any{"month": m})
		}
		return res, err
	case "self":
		if q.Registration.Password != q.Confirmation {
			return nil, identity.ErrInvalidInput
		}
		if err := u.UpdateSelf(ctx, t, q.Password, q.Registration, q.Confirmation != ""); err != nil {
			return nil, err
		}
		audit("user.self_updated", "user", user.ID, "", "Dados da própria conta atualizados", nil)
		return true, nil
	case "selfProfile":
		updated, err := u.UpdateSelfProfile(ctx, t, q.Registration)
		if err != nil {
			return nil, err
		}
		audit("user.profile_updated", "user", updated.ID, "", "Dados pessoais atualizados", map[string]any{"username": updated.Username})
		return updated, nil
	case "selfPassword":
		if err := u.UpdateSelfPassword(ctx, t, q.Password, q.Registration.Password, q.Confirmation); err != nil {
			return nil, err
		}
		audit("user.password_changed", "user", user.ID, "", "Senha da própria conta alterada", nil)
		cookie.MaxAge = -1
		http.SetCookie(w, cookie)
		return true, nil
	case "codes":
		res, err := u.IssueRecoveryCodes(ctx, t, q.Password)
		if err == nil {
			audit("user.recovery_codes_generated", "user", user.ID, "", "Novos códigos de recuperação gerados", nil)
		}
		return res, err
	case "recovery":
		return u.RecoveryStatus(ctx, t)
	case "user":
		role := identity.Common
		if q.Admin {
			role = identity.Admin
		}
		created, err := u.CreateUser(ctx, t, q.Registration, role)
		if err == nil {
			audit("user.created", "user", created.ID, "", "Conta de usuário criada: "+created.DisplayName, map[string]any{"username": created.Username, "role": string(created.Role)})
		}
		return created, err
	case "updateUser":
		role := identity.Common
		if q.Admin {
			role = identity.Admin
		}
		updated, err := u.AdminUpdateUser(ctx, t, q.UserID, q.Registration, role)
		if err == nil {
			audit("user.updated", "user", updated.ID, "", "Conta de usuário atualizada: "+updated.DisplayName, map[string]any{"username": updated.Username, "role": string(updated.Role)})
		}
		return updated, err
	case "disableUser":
		disabled, err := u.AdminDisableUser(ctx, t, q.UserID)
		if err == nil {
			audit("user.disabled", "user", disabled.ID, "", "Conta de usuário desativada: "+disabled.DisplayName, map[string]any{"username": disabled.Username})
		}
		return true, err
	case "users":
		if user.Role != identity.Admin {
			return nil, identity.ErrForbidden
		}
		rows, e := db.QueryContext(ctx, `
			SELECT u.id, u.display_name, u.username, u.email, u.role,
			       COALESCE(u.avatar_path, ''), COALESCE(u.avatar_updated_at, ''),
			       COALESCE(pp.can_view, 0), COALESCE(pp.can_edit, 0), COALESCE(pp.can_delete, 0)
			FROM users u
			LEFT JOIN profile_permissions pp ON pp.user_id = u.id AND pp.profile_id = ?
			WHERE u.disabled_at IS NULL
			ORDER BY u.display_name
		`, p)
		if e != nil {
			return nil, e
		}
		defer rows.Close()
		type member struct {
			identity.User
			identity.Permissions
		}
		list := []member{}
		for rows.Next() {
			var v member
			if e := rows.Scan(
				&v.ID, &v.DisplayName, &v.Username, &v.Email, &v.Role,
				&v.AvatarPath, &v.AvatarUpdatedAt,
				&v.View, &v.Edit, &v.Delete,
			); e != nil {
				return nil, e
			}
			list = append(list, v)
		}
		return list, rows.Err()
	case "permissions":
		if err := u.SetPermissions(ctx, t, q.UserID, p, q.Permissions); err != nil {
			return nil, err
		}
		level := "revoked"
		if q.Permissions.Edit {
			level = "edit"
		} else if q.Permissions.View {
			level = "view"
		}
		audit("profile.permissions_updated", "permission", q.UserID, p, "Permissão de acesso ao perfil atualizada ("+level+")", map[string]any{"level": level})
		return true, nil
	case "profiles":
		return acc.ListProfiles(ctx, t, false)
	case "profile":
		created, err := acc.CreateProfile(ctx, t, q.ProfileData)
		if err == nil {
			audit("profile.created", "profile", created.ID, created.ID, "Perfil financeiro criado: "+created.Name, nil)
		}
		return created, err
	case "rename":
		if err := acc.UpdateProfile(ctx, t, p, q.ProfileData); err != nil {
			return nil, err
		}
		audit("profile.renamed", "profile", p, p, "Perfil financeiro renomeado: "+q.ProfileData.Name, nil)
		return true, nil
	case "archiveProfile":
		if err := acc.ArchiveProfile(ctx, t, p); err != nil {
			return nil, err
		}
		audit("profile.archived", "profile", p, p, "Perfil financeiro arquivado", nil)
		return true, nil
	case "accounts":
		return acc.ListAccounts(ctx, t, p, false)
	case "account":
		created, err := acc.CreateAccount(ctx, t, p, q.Account)
		if err == nil {
			audit("account.created", "account", created.ID, p, "Conta financeira criada", nil)
		}
		return created, err
	case "editAccount":
		if err := acc.UpdateAccount(ctx, t, p, id, q.Update); err != nil {
			return nil, err
		}
		audit("account.updated", "account", id, p, "Conta financeira atualizada", nil)
		return true, nil
	case "archiveAccount":
		if err := acc.ArchiveAccount(ctx, t, p, id); err != nil {
			return nil, err
		}
		audit("account.archived", "account", id, p, "Conta financeira arquivada", nil)
		return true, nil
	case "balances":
		return acc.Balances(ctx, t, p, q.Date)
	case "income":
		res, err := mov.RecordIncome(ctx, t, p, q.Income)
		if err == nil {
			audit("movement.income_recorded", "movement", "", p, "Renda registrada", nil)
		}
		return res, err
	case "incomeSchedules":
		return sqlite.NewIncomeScheduleRepository(db).List(ctx, t, p)
	case "incomeSchedule":
		res, err := sqlite.NewIncomeScheduleRepository(db).Create(ctx, t, p, q.IncomeSchedule)
		if err == nil {
			audit("income.schedule_created", "income_schedule", res.ID, p, "Renda agendada criada", map[string]any{"start_date": res.StartDate, "rule": res.Rule})
		}
		return res, err
	case "deleteIncomeSchedule":
		if err := sqlite.NewIncomeScheduleRepository(db).Delete(ctx, t, p, id); err != nil {
			return nil, err
		}
		audit("income.schedule_deleted", "income_schedule", id, p, "Renda agendada desativada", nil)
		return true, nil
	case "pendingIncomes":
		return sqlite.NewIncomeScheduleRepository(db).Pending(ctx, t, p, q.Date)
	case "confirmIncome":
		res, err := sqlite.NewIncomeScheduleRepository(db).Confirm(ctx, t, p, id, m, q.Income)
		if err == nil {
			audit("income.schedule_confirmed", "income_schedule", id, p, "Renda agendada confirmada", map[string]any{"competence": m})
		}
		return res, err
	case "skipIncome":
		if err := sqlite.NewIncomeScheduleRepository(db).Skip(ctx, t, p, id, m); err != nil {
			return nil, err
		}
		audit("income.schedule_skipped", "income_schedule", id, p, "Renda agendada pulada", map[string]any{"competence": m})
		return true, nil
	case "transfer":
		res, err := mov.Transfer(ctx, t, p, q.Transfer)
		if err == nil {
			audit("movement.transfer_recorded", "movement", "", p, "Transferência registrada", nil)
		}
		return res, err
	case "reverse":
		res, err := mov.ReverseMovement(ctx, t, p, id, q.Key, q.Date)
		if err == nil {
			audit("movement.reversed", "movement", id, p, "Movimentação estornada", nil)
		}
		return res, err
	case "evidence":
		return mov.Evidence(ctx, t, p, m)
	case "match", "unlink":
		if err := mov.Match(ctx, t, p, q.Evidence, op == "unlink"); err != nil {
			return nil, err
		}
		audit("movement."+op, "evidence", "", p, "Conciliação de evidência atualizada", nil)
		return true, nil
	case "history":
		return mov.History(ctx, t, p, m)
	case "importedMovements":
		return sqlite.NewFinanceRepository(db).ImportedMovements(ctx, t, p, m)
	case "summary":
		return sqlite.NewFinanceRepository(db).MonthlySummary(ctx, t, p, m)
	case "portfolio":
		return sqlite.NewFinanceRepository(db).Portfolio(ctx, t, p, m, nil)
	case "savePortfolio":
		res, err := sqlite.NewFinanceRepository(db).Portfolio(ctx, t, p, m, &q.Entry)
		if err == nil {
			audit("portfolio.saved", "portfolio", q.Entry.ID, p, "Registro de investimento/objetivo salvo", map[string]any{"kind": q.Entry.Kind})
		}
		return res, err
	case "expenseTrend":
		return exp.Trend(ctx, t, p, m)
	case "expenses":
		return exp.MonthlySummary(ctx, t, p, m)
	case "expense":
		res, err := exp.CreateExpense(ctx, t, p, q.Expense)
		if err == nil {
			audit("expense.created", "expense", "", p, "Despesa criada", nil)
		}
		return res, err
	case "expenseEntry":
		e := q.ExpenseEntry
		desc := strings.TrimSpace(e.Description)
		accID := strings.TrimSpace(e.AccountID)
		date := strings.TrimSpace(e.Date)
		if desc == "" || accID == "" || e.Amount <= 0 || len(date) < 10 {
			return nil, identity.ErrInvalidInput
		}
		comp := strings.TrimSpace(e.Competence)
		if len(comp) != 7 {
			comp = date[:7]
		}
		expName := strings.TrimSpace(e.ExpenseName)
		isUnexpected := expName == "" || expName == "__unexpected__" || strings.EqualFold(expName, "Imprevisíveis") || e.Category == "Unexpected"
		kind := expenses.Unexpected
		cat := ""
		nameForExp := desc
		if !isUnexpected {
			kind = expenses.Predictable
			nameForExp = expName
			switch strings.TrimSpace(e.Category) {
			case "Essential", "Strategic", "Optional":
				cat = strings.TrimSpace(e.Category)
			default:
				cat = "Essential"
			}
		}
		created, err := exp.CreateExpense(ctx, t, p, expenses.Expense{
			Name:        nameForExp,
			Description: desc,
			Kind:        kind,
			Category:    cat,
			FundingID:   accID,
			Amount:      e.Amount,
			Date:        date,
			Competence:  comp,
			Currency:    "BRL",
			Frequency:   "Única",
			OneOff:      true,
		})
		if err != nil {
			return nil, err
		}
		audit("expense.entry_created", "expense", created.ID, p, "Lançamento manual planejado registrado", map[string]any{"expense": nameForExp, "unexpected": isUnexpected})
		return created, nil
	case "group":
		res, err := exp.SettleGroup(ctx, t, p, q.Group)
		if err == nil {
			audit("expense.group_paid", "expense", "", p, "Pagamento em lote de despesas registrado", map[string]any{"count": len(q.Group)})
		}
		return res, err
	case "pay":
		res, err := exp.Settle(ctx, t, p, id, q.Payment)
		if err == nil {
			audit("expense.paid", "expense", id, p, "Pagamento de despesa registrado", nil)
		}
		return res, err
	case "cards":
		return card.ListCards(ctx, t, p, false)
	case "card":
		res, err := card.CreateCard(ctx, t, p, q.Card)
		if err == nil {
			audit("card.created", "card", "", p, "Cartão criado", nil)
		}
		return res, err
	case "purchase":
		res, err := card.CreatePurchase(ctx, t, p, id, q.Key, q.Purchase)
		if err == nil {
			audit("card.purchase_created", "card", id, p, "Compra no cartão registrada", nil)
		}
		return res, err
	case "invoices":
		return card.ListInvoices(ctx, t, p, id)
	case "invoice":
		return card.InvoicePosition(ctx, t, p, id)
	case "payInvoice":
		res, err := card.PayInvoice(ctx, t, p, id, q.InvoicePayment)
		if err == nil {
			audit("card.invoice_paid", "card", id, p, "Fatura de cartão paga", nil)
		}
		return res, err
	case "recurrences":
		return rec.List(ctx, t, p)
	case "recurrence":
		res, err := rec.Create(ctx, t, p, q.Recurrence)
		if err == nil {
			audit("recurrence.created", "recurrence", "", p, "Recorrência criada", nil)
		}
		return res, err
	case "revise":
		if err := rec.Revise(ctx, t, p, id, q.Recurrence); err != nil {
			return nil, err
		}
		audit("recurrence.revised", "recurrence", id, p, "Recorrência revisada", nil)
		return true, nil
	case "end":
		if err := rec.End(ctx, t, p, id, m); err != nil {
			return nil, err
		}
		audit("recurrence.ended", "recurrence", id, p, "Recorrência encerrada", map[string]any{"month": m})
		return true, nil
	case "generate":
		return rec.Generate(ctx, t, p, m)
	case "matches":
		return rec.Matches(ctx, t, p, m)
	case "link":
		if err := rec.LinkCardPurchase(ctx, t, p, id, m, q.Purchase.ID); err != nil {
			return nil, err
		}
		audit("recurrence.linked", "recurrence", id, p, "Compra vinculada à recorrência", nil)
		return true, nil
	}
	return nil, identity.ErrInvalidInput
}
