package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
	"alece/internal/storage/sqlite"
)

func setupHTTPAPIFixture(t *testing.T) (http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "httpapi.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	idRepo, err := sqlite.NewIdentityRepository(db)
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
	tok, err := idRepo.Login(ctx, "admin", "SenhaForte123!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	h, err := ServeWithOptions(db, fakeHealth{}, Options{DataDir: dir})
	if err != nil {
		t.Fatalf("ServeWithOptions: %v", err)
	}
	return h, tok
}

// HTTP-P0-1 & WEB-P0-3: Cross-origin localhost requests must NEVER authenticate via cookies
// (prevents cross-port CSRF), while Bearer auth works and exposes X-Alece-Runtime-Mode.
func TestCrossPortCookieStrippedAndBearerAllowed(t *testing.T) {
	handler, tok := setupHTTPAPIFixture(t)

	// 1. Cross-port localhost request with ambient cookie -> Cookie must be stripped -> 401.
	reqCookie := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19761/api/backup/auto", nil)
	reqCookie.Header.Set("Origin", "http://127.0.0.1:3000")
	reqCookie.AddCookie(&http.Cookie{Name: "alece", Value: tok})
	recCookie := httptest.NewRecorder()
	handler.ServeHTTP(recCookie, reqCookie)
	if recCookie.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for cross-port cookie CSRF attempt, got %d", recCookie.Code)
	}

	// 2. Cross-origin Wails desktop request with Authorization: Bearer -> 200 and exposes X-Alece-Runtime-Mode.
	reqBearer := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:19761/api/backup/auto", nil)
	reqBearer.Header.Set("Origin", "http://wails.localhost")
	reqBearer.Header.Set("Authorization", "Bearer "+tok)
	recBearer := httptest.NewRecorder()
	handler.ServeHTTP(recBearer, reqBearer)
	if recBearer.Code != http.StatusOK {
		t.Fatalf("expected 200 for desktop Bearer request, got %d (%s)", recBearer.Code, recBearer.Body.String())
	}
	expose := recBearer.Header().Get("Access-Control-Expose-Headers")
	if !strings.Contains(expose, "X-Alece-Runtime-Mode") {
		t.Fatalf("expected X-Alece-Runtime-Mode in Access-Control-Expose-Headers, got %q", expose)
	}

	// 3. Same-origin localhost request with cookie -> allowed (200).
	reqSame := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19761/api/backup/auto", nil)
	reqSame.Header.Set("Origin", "http://127.0.0.1:19761")
	reqSame.AddCookie(&http.Cookie{Name: "alece", Value: tok})
	recSame := httptest.NewRecorder()
	handler.ServeHTTP(recSame, reqSame)
	if recSame.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin cookie request, got %d", recSame.Code)
	}
}

// HTTP-P1-2: recoverMiddleware catches panics and returns 500 without crashing.
func TestRecoverMiddleware(t *testing.T) {
	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})
	h := recoverMiddleware(panicking)
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 after panic, got %d", rec.Code)
	}
}

// Minimal valid PNG header (IHDR only) declaring arbitrary width/height to test dimension bomb guard.
func minimalPNGHeader(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], width)
	binary.BigEndian.PutUint32(ihdr[4:8], height)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type RGB
	var lenBytes [4]byte
	binary.BigEndian.PutUint32(lenBytes[:], uint32(len(ihdr)))
	buf.Write(lenBytes[:])
	buf.WriteString("IHDR")
	buf.Write(ihdr)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte("IHDR"))
	_, _ = crc.Write(ihdr)
	var crcBytes [4]byte
	binary.BigEndian.PutUint32(crcBytes[:], crc.Sum32())
	buf.Write(crcBytes[:])
	return buf.Bytes()
}

// HTTP-P1-6: uploadAvatar must reject PNG headers declaring >4096px dimensions before full decode.
func TestUploadAvatarRejectsHugeDimensions(t *testing.T) {
	handler, tok := setupHTTPAPIFixture(t)
	bomb := minimalPNGHeader(30000, 30000)
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/avatar", bytes.NewReader(bomb))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for huge PNG dimensions, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// Etapa 2: Oversized JSON request body (> 64 KiB) returns 413 Request Entity Too Large
// with a friendly Portuguese message instead of a generic 400.
func TestOversizedJSONBodyReturns413(t *testing.T) {
	handler, tok := setupHTTPAPIFixture(t)
	huge := `{"profileData":{"name":"` + strings.Repeat("a", 70*1024) + `"}}`
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/profile", strings.NewReader(huge))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized JSON body, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// Etapa 2: Domain denial/conflict errors map to specific HTTP status codes and clear PT-BR copy.
func TestClassifyAPIErrorDomainDenials(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
		wantSub  string
	}{
		{"last admin", sqlite.ErrLastAdmin, http.StatusConflict, "último administrador"},
		{"last profile", accounts.ErrLastProfile, http.StatusConflict, "último perfil"},
		{"already paid", expenses.ErrAlreadyPaid, http.StatusConflict, "quitada"},
		{"insufficient balance", expenses.ErrInsufficientBalance, http.StatusUnprocessableEntity, "saldo insuficiente"},
		{"unknown balance", expenses.ErrUnknownBalance, http.StatusUnprocessableEntity, "saldo conhecido"},
		{"overflow", ledger.ErrOverflow, http.StatusUnprocessableEntity, "limite numérico"},
		{"forbidden", identity.ErrForbidden, http.StatusForbidden, "sem permissão"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, msg := classifyAPIError(tc.err)
			if code != tc.wantCode {
				t.Fatalf("got HTTP %d, want %d (%q)", code, tc.wantCode, msg)
			}
			if !strings.Contains(strings.ToLower(msg), tc.wantSub) {
				t.Fatalf("message %q does not contain %q", msg, tc.wantSub)
			}
		})
	}
}

// Etapa 6: PWA manifest, service worker, icons, CSP and strict no-store on /api/*.
func TestPWAHeadersAndStaticAssets(t *testing.T) {
	handler, tok := setupHTTPAPIFixture(t)

	// 1. Manifest served with canonical MIME type and PWA-compatible CSP.
	reqManifest := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19761/manifest.webmanifest", nil)
	recManifest := httptest.NewRecorder()
	handler.ServeHTTP(recManifest, reqManifest)
	if recManifest.Code != http.StatusOK {
		t.Fatalf("manifest expected 200, got %d", recManifest.Code)
	}
	if ct := recManifest.Header().Get("Content-Type"); !strings.Contains(ct, "application/manifest+json") {
		t.Fatalf("manifest Content-Type = %q, want application/manifest+json", ct)
	}
	csp := recManifest.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "manifest-src 'self'") || !strings.Contains(csp, "worker-src 'self'") {
		t.Fatalf("CSP missing explicit PWA directives: %q", csp)
	}
	if !strings.Contains(recManifest.Body.String(), `"display": "standalone"`) {
		t.Fatalf("manifest missing standalone display: %s", recManifest.Body.String())
	}

	// 2. Service Worker served with JS MIME, no-cache and root scope header.
	reqSW := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19761/sw.js", nil)
	recSW := httptest.NewRecorder()
	handler.ServeHTTP(recSW, reqSW)
	if recSW.Code != http.StatusOK {
		t.Fatalf("sw.js expected 200, got %d", recSW.Code)
	}
	if ct := recSW.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("sw.js Content-Type = %q, want javascript", ct)
	}
	if swAllowed := recSW.Header().Get("Service-Worker-Allowed"); swAllowed != "/" {
		t.Fatalf("Service-Worker-Allowed = %q, want /", swAllowed)
	}
	if cc := recSW.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("sw.js Cache-Control = %q, want no-cache", cc)
	}
	if !strings.Contains(recSW.Body.String(), `pathname.startsWith("/api/")`) {
		t.Fatalf("sw.js must explicitly exclude /api/ paths")
	}

	// 3. All official PNG icons embedded and served as image/png.
	for _, iconPath := range []string{
		"/icons/icon-192.png",
		"/icons/icon-512.png",
		"/icons/icon-maskable-192.png",
		"/icons/icon-maskable-512.png",
		"/icons/apple-touch-icon.png",
	} {
		reqIcon := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19761"+iconPath, nil)
		recIcon := httptest.NewRecorder()
		handler.ServeHTTP(recIcon, reqIcon)
		if recIcon.Code != http.StatusOK {
			t.Fatalf("%s expected 200, got %d", iconPath, recIcon.Code)
		}
		if ct := recIcon.Header().Get("Content-Type"); !strings.Contains(ct, "image/png") {
			t.Fatalf("%s Content-Type = %q, want image/png", iconPath, ct)
		}
	}

	// 4. Financial/authenticated API endpoints MUST remain strictly Cache-Control: no-store.
	reqAPI := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19761/api/backup/auto", nil)
	reqAPI.Header.Set("Authorization", "Bearer "+tok)
	recAPI := httptest.NewRecorder()
	handler.ServeHTTP(recAPI, reqAPI)
	if recAPI.Code != http.StatusOK {
		t.Fatalf("/api/backup/auto expected 200, got %d", recAPI.Code)
	}
	if cc := recAPI.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("/api/backup/auto Cache-Control = %q, want no-store", cc)
	}
}
