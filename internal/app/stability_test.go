package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
	"alece/internal/storage/sqlite"
)

func apiPost(t *testing.T, handler http.Handler, cookie *http.Cookie, action string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal %s: %v", action, err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/"+action, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestStabilityPermanentRememberSession(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "alece.db")
	application, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open app: %v", err)
	}
	defer application.Close()

	handler, err := application.Handler()
	if err != nil {
		t.Fatalf("handler: %v", err)
	}

	reg := map[string]any{
		"registration": map[string]any{
			"DisplayName": "Admin Exemplo",
			"Username":    "admin.exemplo",
			"Email":       "admin@exemplo.test",
			"Password":    "SenhaForte!1234",
		},
	}
	if rec := apiPost(t, handler, nil, "bootstrap", reg); rec.Code != http.StatusOK {
		t.Fatalf("bootstrap failed: %d %s", rec.Code, rec.Body.String())
	}

	// Login with remember=true must issue a long-lived persistent cookie (no 30-day cap).
	rec := apiPost(t, handler, nil, "login", map[string]any{
		"identifier": "admin.exemplo",
		"password":   "SenhaForte!1234",
		"remember":   true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	var sessionCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "alece" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" {
		t.Fatal("expected alece session cookie")
	}
	if sessionCookie.MaxAge < 31536000 {
		t.Fatalf("expected permanent session cookie MaxAge >= 1 year, got %d", sessionCookie.MaxAge)
	}

	// Status call must keep renewing the persistent cookie and authenticate the user.
	statusRec := apiPost(t, handler, sessionCookie, "status", map[string]any{})
	if statusRec.Code != http.StatusOK {
		t.Fatalf("status failed: %d %s", statusRec.Code, statusRec.Body.String())
	}
	var renewed bool
	for _, c := range statusRec.Result().Cookies() {
		if c.Name == "alece" && c.MaxAge >= 31536000 {
			renewed = true
		}
	}
	if !renewed {
		t.Fatal("expected status endpoint to renew persistent cookie")
	}

	// Logout must immediately revoke the session.
	if out := apiPost(t, handler, sessionCookie, "logout", map[string]any{}); out.Code != http.StatusOK {
		t.Fatalf("logout failed: %d %s", out.Code, out.Body.String())
	}
	if unauth := apiPost(t, handler, sessionCookie, "profiles", map[string]any{}); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", unauth.Code)
	}
}

func TestStabilityConcurrentReadsAndWrites(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "alece.db")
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
		Password:    "SenhaForte!1234",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	token, err := idRepo.LoginRemember(ctx, "admin", "SenhaForte!1234", true)
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	accRepo := sqlite.NewAccountsRepository(application.db)
	prof, err := accRepo.CreateProfile(ctx, token, accounts.ProfileInput{
		Name:     "Principal",
		Timezone: "America/Fortaleza",
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	bal := ledger.Cents(500000)
	acc, err := accRepo.CreateAccount(ctx, token, prof.ID, accounts.AccountInput{
		Name:           "Itaú",
		Kind:           accounts.Bank,
		Owner:          "Admin",
		Institution:    "Itaú",
		Currency:       "BRL",
		OpeningBalance: &bal,
		ReferenceDate:  "2026-12-01",
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	expRepo := sqlite.NewExpensesRepository(application.db)
	for i := 1; i <= 25; i++ {
		if _, err := expRepo.CreateExpense(ctx, token, prof.ID, expenses.Expense{
			Name:       fmt.Sprintf("Despesa %02d", i),
			Kind:       expenses.Predictable,
			Category:   "Essential",
			Amount:     ledger.Cents(1000 * i),
			Date:       "2026-12-05",
			Competence: "2026-12",
			Currency:   "BRL",
			FundingID:  acc.ID,
			Frequency:  fmt.Sprintf("%d/mês", (i%28)+1),
		}); err != nil {
			t.Fatalf("create expense %d: %v", i, err)
		}
	}

	handler, err := application.Handler()
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	cookie := &http.Cookie{Name: "alece", Value: token}
	endpoints := []string{
		"rights", "periods", "accounts", "balances",
		"expenses", "expenseTrend", "portfolio", "summary",
		"plan", "history", "matches", "cards",
	}

	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, len(endpoints)*3)
	for round := 0; round < 3; round++ {
		for _, ep := range endpoints {
			wg.Add(1)
			go func(action string) {
				defer wg.Done()
				rec := apiPost(t, handler, cookie, action, map[string]any{
					"profile": prof.ID,
					"month":   "2026-12",
					"date":    "2026-12-22",
				})
				if rec.Code != http.StatusOK {
					errs <- fmt.Errorf("%s returned %d: %s", action, rec.Code, rec.Body.String())
				}
			}(ep)
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("concurrent parallel load too slow: %v", elapsed)
	}
}

func TestStabilityAutoBackupRetentionAndRestore(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "data", "alece.db")
	backupDir := filepath.Join(tmp, "backups")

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
		DisplayName: "Admin Exemplo",
		Username:    "admin.exemplo",
		Email:       "admin@exemplo.test",
		Password:    "SenhaForte!1234",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	// Simulate 5 distinct days of automatic backups; only the 3 most recent must remain.
	var latest string
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	for d := 0; d < 5; d++ {
		path, err := application.AutoBackup(ctx, backupDir, 3, base.AddDate(0, 0, d))
		if err != nil {
			t.Fatalf("auto backup day %d: %v", d, err)
		}
		latest = path
	}

	list, err := ListAutoBackups(backupDir)
	if err != nil {
		t.Fatalf("list auto backups: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected exactly 3 auto backups retained, got %d (%+v)", len(list), list)
	}
	if list[0].Date != "2026-12-22" || list[2].Date != "2026-12-20" {
		t.Fatalf("unexpected retention window: %+v", list)
	}

	// Restore the latest ZIP snapshot into a clean directory and verify integrity.
	restoredPath := filepath.Join(t.TempDir(), "data", "alece.db")
	if err := Restore(ctx, latest, restoredPath); err != nil {
		t.Fatalf("restore latest auto backup: %v", err)
	}
	reopened, err := Open(ctx, restoredPath)
	if err != nil {
		t.Fatalf("reopen restored db: %v", err)
	}
	defer reopened.Close()
	if err := reopened.Health(ctx); err != nil {
		t.Fatalf("restored db unhealthy: %v", err)
	}
}
