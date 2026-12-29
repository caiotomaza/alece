package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"alece/internal/storage/sqlite"
	"alece/internal/updater"
)

func (a *api) rootDir() string {
	if a.opts.DataDir == "" {
		return ""
	}
	return a.opts.DataDir
}

func (a *api) buildUpdateStatus(r *http.Request) updater.Status {
	st := updater.BuildStatus(a.rootDir())
	if a.opts.PreFlightCheck != nil {
		if pf, ok := a.opts.PreFlightCheck(r.Context()).(updater.PreFlightSummary); ok {
			st.PreFlight = &pf
		}
	}
	return st
}

func (a *api) updateStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.buildUpdateStatus(r))
}

func (a *api) updateSettings(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	var payload struct {
		AutoUpdate bool `json:"auto_update"`
	}
	body, err := readBody(w, r)
	if err != nil || json.Unmarshal(body, &payload) != nil {
		http.Error(w, "Configuração inválida.", http.StatusBadRequest)
		return
	}
	if err := updater.SetAutoUpdate(a.rootDir(), payload.AutoUpdate); err != nil {
		http.Error(w, "Não foi possível salvar a configuração de atualização.", http.StatusInternalServerError)
		return
	}
	msg := "Consulta automática desativada"
	if payload.AutoUpdate {
		msg = "Consulta automática ativada"
	}
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "update.settings_changed",
		EntityType: "update",
		Summary:    msg,
		Outcome:    "success",
	}, nil)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(a.buildUpdateStatus(r))
}

func (a *api) updateCheck(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	st, err := updater.CheckLatestRelease(r.Context(), a.rootDir())
	if err != nil {
		slog.Warn("updater.check.failed", "error", err)
		publicMsg := "Não foi possível consultar atualizações no GitHub no momento."
		if errors.Is(err, updater.ErrNoPublishedRelease) {
			publicMsg = "Nenhuma release publicada encontrada no GitHub."
		}
		a.recordAudit(r.Context(), sqlite.AuditEntry{
			ActorID:    user.ID,
			ActorName:  user.DisplayName,
			ActorRole:  string(user.Role),
			Action:     "update.checked",
			EntityType: "update",
			Summary:    "Falha ao verificar atualização",
			Outcome:    "failure",
		}, nil)
		http.Error(w, publicMsg, http.StatusBadGateway)
		return
	}
	summary := "Nenhuma nova versão disponível"
	if st.UpdateAvailable {
		summary = "Nova versão encontrada: " + st.LatestVersion
	}
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    user.ID,
		ActorName:  user.DisplayName,
		ActorRole:  string(user.Role),
		Action:     "update.checked",
		EntityType: "update",
		Summary:    summary,
		Outcome:    "success",
	}, nil)
	if a.opts.PreFlightCheck != nil {
		if pf, ok := a.opts.PreFlightCheck(r.Context()).(updater.PreFlightSummary); ok {
			st.PreFlight = &pf
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(st)
}
