package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"alece/internal/storage/sqlite"
)

func (a *api) listImportAnalyses(w http.ResponseWriter, r *http.Request) {
	token := sessionToken(r)
	if token == "" {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	if _, err := a.identityRepo().Authenticate(r.Context(), token); err != nil {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	profileID := strings.TrimSpace(r.URL.Query().Get("profile"))
	if profileID == "" {
		http.Error(w, "Perfil obrigatório.", 400)
		return
	}
	finRepo := sqlite.NewFinanceRepository(a.currentDB())
	list, err := finRepo.ListImportAnalyses(r.Context(), token, profileID)
	if err != nil {
		http.Error(w, "Não foi possível carregar as análises.", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

func (a *api) getImportAnalysis(w http.ResponseWriter, r *http.Request) {
	token := sessionToken(r)
	if token == "" {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	if _, err := a.identityRepo().Authenticate(r.Context(), token); err != nil {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	profileID := strings.TrimSpace(r.URL.Query().Get("profile"))
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if profileID == "" || id == "" {
		http.Error(w, "Parâmetros obrigatórios ausentes.", 400)
		return
	}
	finRepo := sqlite.NewFinanceRepository(a.currentDB())
	rec, err := finRepo.GetImportAnalysis(r.Context(), token, profileID, id)
	if err != nil {
		http.Error(w, "Análise não encontrada.", 404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rec)
}

func (a *api) saveImportAnalysis(w http.ResponseWriter, r *http.Request) {
	token := sessionToken(r)
	if token == "" {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	if _, err := a.identityRepo().Authenticate(r.Context(), token); err != nil {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	var payload struct {
		Profile        string          `json:"profile"`
		ID             string          `json:"id"`
		Status         string          `json:"status"`
		Files          json.RawMessage `json:"files"`
		Items          json.RawMessage `json:"items"`
		SelectedMonths json.RawMessage `json:"selected_months"`
		Summary        json.RawMessage `json:"summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Requisição inválida.", 400)
		return
	}
	profileID := strings.TrimSpace(payload.Profile)
	if profileID == "" {
		http.Error(w, "Perfil obrigatório.", 400)
		return
	}
	finRepo := sqlite.NewFinanceRepository(a.currentDB())
	saved, err := finRepo.SaveImportAnalysis(r.Context(), token, profileID, sqlite.ImportAnalysisRecord{
		ID:                 payload.ID,
		Status:             payload.Status,
		FilesJSON:          payload.Files,
		ItemsJSON:          payload.Items,
		SelectedMonthsJSON: payload.SelectedMonths,
		SummaryJSON:        payload.Summary,
	})
	if err != nil {
		http.Error(w, "Não foi possível salvar a análise.", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(saved)
}

func (a *api) deleteImportAnalysis(w http.ResponseWriter, r *http.Request) {
	token := sessionToken(r)
	if token == "" {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	if _, err := a.identityRepo().Authenticate(r.Context(), token); err != nil {
		http.Error(w, "Sessão necessária.", 401)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var payload struct {
		Profile string `json:"profile"`
		ID      string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Requisição inválida.", 400)
		return
	}
	if strings.TrimSpace(payload.Profile) == "" || strings.TrimSpace(payload.ID) == "" {
		http.Error(w, "Parâmetros obrigatórios ausentes.", 400)
		return
	}
	finRepo := sqlite.NewFinanceRepository(a.currentDB())
	if err := finRepo.DeleteImportAnalysis(r.Context(), token, payload.Profile, payload.ID); err != nil {
		http.Error(w, "Não foi possível excluir a análise.", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}
