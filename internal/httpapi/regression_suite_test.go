package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/storage/sqlite"
)

func TestMalformedInputsAndPayloadLimits(t *testing.T) {
	handler, tok := setupHTTPAPIFixture(t)

	// 1. Malformed JSON -> 400
	reqBadJSON := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/profiles", strings.NewReader("{bad json"))
	reqBadJSON.Header.Set("Content-Type", "application/json")
	reqBadJSON.Header.Set("Authorization", "Bearer "+tok)
	recBadJSON := httptest.NewRecorder()
	handler.ServeHTTP(recBadJSON, reqBadJSON)
	if recBadJSON.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON expected 400, got %d (%s)", recBadJSON.Code, recBadJSON.Body.String())
	}

	// 2. Non-JSON Content-Type -> 400
	reqBadCT := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/profiles", strings.NewReader("{}"))
	reqBadCT.Header.Set("Content-Type", "text/plain")
	reqBadCT.Header.Set("Authorization", "Bearer "+tok)
	recBadCT := httptest.NewRecorder()
	handler.ServeHTTP(recBadCT, reqBadCT)
	if recBadCT.Code != http.StatusBadRequest {
		t.Fatalf("text/plain Content-Type expected 400, got %d", recBadCT.Code)
	}

	// 3. Unknown API action -> 422 (rejected by action dispatcher)
	reqUnknown := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/nonexistentAction", strings.NewReader("{}"))
	reqUnknown.Header.Set("Content-Type", "application/json")
	reqUnknown.Header.Set("Authorization", "Bearer "+tok)
	recUnknown := httptest.NewRecorder()
	handler.ServeHTTP(recUnknown, reqUnknown)
	if recUnknown.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown action expected 422, got %d", recUnknown.Code)
	}

	// 4. Non-image bytes uploaded as avatar -> 415 Unsupported Media Type
	reqBadAvatar := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/avatar", strings.NewReader("not-an-image-payload"))
	reqBadAvatar.Header.Set("Content-Type", "application/octet-stream")
	reqBadAvatar.Header.Set("Authorization", "Bearer "+tok)
	recBadAvatar := httptest.NewRecorder()
	handler.ServeHTTP(recBadAvatar, reqBadAvatar)
	if recBadAvatar.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("invalid avatar expected 415, got %d", recBadAvatar.Code)
	}

	// 5. Oversized avatar (> 5 MiB) rejected cleanly (413 or 400)
	oversized := bytes.Repeat([]byte("A"), 6*1024*1024)
	reqHugeAvatar := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19761/api/avatar", bytes.NewReader(oversized))
	reqHugeAvatar.Header.Set("Content-Type", "application/octet-stream")
	reqHugeAvatar.Header.Set("Authorization", "Bearer "+tok)
	recHugeAvatar := httptest.NewRecorder()
	handler.ServeHTTP(recHugeAvatar, reqHugeAvatar)
	if recHugeAvatar.Code != http.StatusRequestEntityTooLarge && recHugeAvatar.Code != http.StatusBadRequest {
		t.Fatalf("oversized avatar expected 413 or 400, got %d", recHugeAvatar.Code)
	}
}

func TestAuthorizationBoundariesAndBlockedNASSession(t *testing.T) {
	t.Setenv("ALECE_MODE", "docker-nas")

	ctx := context.Background()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "authz.db"))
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
	adminTok, err := idRepo.Login(ctx, "admin", "SenhaForte123!")
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}

	accRepo := sqlite.NewAccountsRepository(db)
	profAlfa, err := accRepo.CreateProfile(ctx, adminTok, accounts.ProfileInput{
		Name:     "Perfil Alfa",
		Timezone: "America/Sao_Paulo",
	})
	if err != nil {
		t.Fatalf("create profAlfa: %v", err)
	}
	profBeta, err := accRepo.CreateProfile(ctx, adminTok, accounts.ProfileInput{
		Name:     "Perfil Beta",
		Timezone: "America/Sao_Paulo",
	})
	if err != nil {
		t.Fatalf("create profBeta: %v", err)
	}

	member, err := idRepo.CreateUser(ctx, adminTok, identity.Registration{
		DisplayName: "Leitor Comum",
		Username:    "leitor",
		Email:       "leitor@example.com",
		Password:    "SenhaLeitor123!",
	}, identity.Common)
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	if err := idRepo.SetPermissions(ctx, adminTok, member.ID, profAlfa.ID, identity.Permissions{View: true}); err != nil {
		t.Fatalf("set permissions: %v", err)
	}
	memberTok, err := idRepo.Login(ctx, "leitor", "SenhaLeitor123!")
	if err != nil {
		t.Fatalf("member login: %v", err)
	}

	handler, err := ServeWithOptions(db, fakeHealth{}, Options{DataDir: dir})
	if err != nil {
		t.Fatalf("ServeWithOptions: %v", err)
	}

	call := func(method, path, tok string, payload any) *httptest.ResponseRecorder {
		var bodyReader *bytes.Reader
		if payload != nil {
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			bodyReader = bytes.NewReader(raw)
		} else {
			bodyReader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:19761"+path, bodyReader)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Common user cannot access admin endpoints.
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/backup/auto", nil},
		{http.MethodGet, "/api/hosting/status", nil},
		{http.MethodPost, "/api/users", map[string]any{}},
		{http.MethodPost, "/api/profile", map[string]any{"profileData": map[string]any{"name": "Invasor", "timezone": "America/Sao_Paulo"}}},
	} {
		rec := call(tc.method, tc.path, memberTok, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("common user on %s %s expected 403, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// 2. View-only member can read Perfil Alfa, but cannot mutate Perfil Alfa.
	if rec := call(http.MethodPost, "/api/accounts", memberTok, map[string]any{"profile": profAlfa.ID}); rec.Code != http.StatusOK {
		t.Fatalf("member viewing allowed profile expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/api/expense", memberTok, map[string]any{
		"profile": profAlfa.ID,
		"expense": map[string]any{
			"name":         "Tentativa",
			"kind":         "unexpected",
			"currency":     "BRL",
			"amount_cents": "1000",
			"date":         "2026-05-10",
			"competence":   "2026-05",
		},
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("view-only member creating expense expected 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 3. Member cannot read foreign profile (Perfil Beta).
	for _, action := range []string{"/api/accounts", "/api/summary"} {
		rec := call(http.MethodPost, action, memberTok, map[string]any{
			"profile": profBeta.ID,
			"month":   "2026-05",
			"date":    "2026-05-10",
		})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("member reading foreign profile on %s expected 403, got %d (%s)", action, rec.Code, rec.Body.String())
		}
	}

	// 4. Admin lists NAS connections and blocks member's session.
	statusRec := call(http.MethodGet, "/api/hosting/status", adminTok, nil)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("admin hosting status expected 200, got %d (%s)", statusRec.Code, statusRec.Body.String())
	}
	var hostResp struct {
		Connections []struct {
			SessionID string `json:"session_id"`
			Username  string `json:"username"`
			IsCurrent bool   `json:"is_current"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &hostResp); err != nil {
		t.Fatalf("decode hosting status: %v", err)
	}
	var memberSessionID string
	for _, c := range hostResp.Connections {
		if c.Username == "leitor" {
			memberSessionID = c.SessionID
		}
	}
	if memberSessionID == "" {
		t.Fatalf("expected member session in hosting status, got %+v", hostResp.Connections)
	}

	blockRec := call(http.MethodPost, "/api/hosting/session/block", adminTok, map[string]any{
		"session_id": memberSessionID,
		"blocked":    true,
	})
	if blockRec.Code != http.StatusOK {
		t.Fatalf("block session expected 200, got %d (%s)", blockRec.Code, blockRec.Body.String())
	}

	// Blocked member session must immediately fail authentication (401).
	blockedRec := call(http.MethodPost, "/api/accounts", memberTok, map[string]any{"profile": profAlfa.ID})
	if blockedRec.Code != http.StatusUnauthorized {
		t.Fatalf("blocked session expected 401, got %d (%s)", blockedRec.Code, blockedRec.Body.String())
	}

	// Admin session stays active (200).
	adminStillOK := call(http.MethodPost, "/api/accounts", adminTok, map[string]any{"profile": profAlfa.ID})
	if adminStillOK.Code != http.StatusOK {
		t.Fatalf("admin session after blocking member expected 200, got %d", adminStillOK.Code)
	}
}
