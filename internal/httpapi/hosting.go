package httpapi

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"

	"alece/internal/storage/sqlite"
	"alece/internal/updater"
)

func trustProxyHeaders(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ALECE_TRUST_PROXY")), "true") ||
		strings.TrimSpace(os.Getenv("ALECE_TRUST_PROXY")) == "1" {
		return true
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func extractClientIP(r *http.Request) string {
	if trustProxyHeaders(r) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				if ip := net.ParseIP(cand); ip != nil && !ip.IsLoopback() {
					return ip.String()
				}
			}
			first := strings.TrimSpace(parts[0])
			if ip := net.ParseIP(first); ip != nil {
				return ip.String()
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(xri); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func detectClientMeta(r *http.Request) (clientOS, clientApp string) {
	ua := strings.ToLower(r.Header.Get("User-Agent"))
	switch {
	case strings.Contains(ua, "windows"):
		clientOS = "Windows"
	case strings.Contains(ua, "android"):
		clientOS = "Android"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad") || strings.Contains(ua, "ios"):
		clientOS = "iOS"
	case strings.Contains(ua, "mac os x") || strings.Contains(ua, "macintosh"):
		clientOS = "macOS"
	case strings.Contains(ua, "linux") || strings.Contains(ua, "x11"):
		clientOS = "Linux"
	default:
		clientOS = "Desconhecido"
	}

	origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
	clientHeader := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Alece-Client")))
	if clientHeader == "desktop" || strings.Contains(origin, "wails.localhost") {
		clientApp = "App Desktop"
	} else {
		clientApp = "Navegador Web"
	}
	return clientOS, clientApp
}

func detectServerURLs(r *http.Request) []string {
	scheme := "http"
	if r.TLS != nil || (trustProxyHeaders(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")) {
		scheme = "https"
	}
	seen := map[string]struct{}{}
	var urls []string
	add := func(u string) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u == "" {
			return
		}
		if _, exists := seen[u]; !exists {
			seen[u] = struct{}{}
			urls = append(urls, u)
		}
	}

	hostHeader := strings.TrimSpace(r.Host)
	port := ""
	if hostHeader != "" {
		add(scheme + "://" + hostHeader)
		if _, p, err := net.SplitHostPort(hostHeader); err == nil {
			port = p
		}
	}

	// Adiciona IPs privados da rede local para facilitar cópia quando acessado por localhost.
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				ipNet, ok := addr.(*net.IPNet)
				if !ok || ipNet.IP == nil {
					continue
				}
				ip4 := ipNet.IP.To4()
				if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
					continue
				}
				if port != "" {
					add(scheme + "://" + ip4.String() + ":" + port)
				} else {
					add(scheme + "://" + ip4.String())
				}
			}
		}
	}
	return urls
}

func (a *api) hostingStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	mode := updater.DetectRuntimeMode()
	if mode != updater.ModeDockerNAS {
		http.Error(w, "Hospedagem disponível apenas no modo servidor/NAS.", http.StatusBadRequest)
		return
	}
	token := sessionToken(r)
	u := a.identityRepo()
	osName, appName := detectClientMeta(r)
	u.TouchSession(r.Context(), token, extractClientIP(r), osName, appName)

	sessions, err := u.ListClientSessions(r.Context(), token)
	if err != nil {
		http.Error(w, "Não foi possível carregar as conexões ativas.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"runtime_mode": mode,
		"server_urls":  detectServerURLs(r),
		"connections":  sessions,
	})
}

func (a *api) hostingBlockSession(w http.ResponseWriter, r *http.Request) {
	adminUser, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	if updater.DetectRuntimeMode() != updater.ModeDockerNAS {
		http.Error(w, "Hospedagem disponível apenas no modo servidor/NAS.", http.StatusBadRequest)
		return
	}
	var payload struct {
		SessionID string `json:"session_id"`
		Blocked   bool   `json:"blocked"`
	}
	body, err := readBody(w, r)
	if err != nil || json.Unmarshal(body, &payload) != nil {
		http.Error(w, "Dados inválidos.", http.StatusBadRequest)
		return
	}
	username, err := a.identityRepo().SetSessionBlocked(r.Context(), sessionToken(r), payload.SessionID, payload.Blocked)
	if err != nil {
		http.Error(w, "Não foi possível alterar o bloqueio desta conexão.", http.StatusUnprocessableEntity)
		return
	}
	action := "hosting.session_unblocked"
	summary := "Conexão desbloqueada: " + username
	if payload.Blocked {
		action = "hosting.session_blocked"
		summary = "Conexão bloqueada: " + username
	}
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    adminUser.ID,
		ActorName:  adminUser.DisplayName,
		ActorRole:  string(adminUser.Role),
		Action:     action,
		EntityType: "session",
		Summary:    summary,
		Outcome:    "success",
	}, map[string]any{"username": username, "blocked": payload.Blocked})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (a *api) hostingRemoveSession(w http.ResponseWriter, r *http.Request) {
	adminUser, ok := a.requireAdmin(w, r)
	if !ok {
		return
	}
	if updater.DetectRuntimeMode() != updater.ModeDockerNAS {
		http.Error(w, "Hospedagem disponível apenas no modo servidor/NAS.", http.StatusBadRequest)
		return
	}
	var payload struct {
		SessionID string `json:"session_id"`
	}
	body, err := readBody(w, r)
	if err != nil || json.Unmarshal(body, &payload) != nil {
		http.Error(w, "Dados inválidos.", http.StatusBadRequest)
		return
	}
	if err := a.identityRepo().RemoveClientSession(r.Context(), sessionToken(r), payload.SessionID); err != nil {
		http.Error(w, "Não foi possível remover esta conexão.", http.StatusUnprocessableEntity)
		return
	}
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    adminUser.ID,
		ActorName:  adminUser.DisplayName,
		ActorRole:  string(adminUser.Role),
		Action:     "hosting.session_removed",
		EntityType: "session",
		Summary:    "Registro de conexão removido",
		Outcome:    "success",
	}, nil)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}
