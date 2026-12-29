package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"alece/internal/identity"
)

// ClientSession represents a client connection/session visible in Server Hosting settings.
type ClientSession struct {
	SessionID   string `json:"session_id"`
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	IPAddress   string `json:"ip_address"`
	ClientOS    string `json:"client_os"`
	ClientApp   string `json:"client_app"`
	CreatedAt   int64  `json:"created_at"`
	LastSeenAt  int64  `json:"last_seen_at"`
	BlockedAt   *int64 `json:"blocked_at,omitempty"`
	Status      string `json:"status"` // "connected" | "offline" | "blocked"
	IsCurrent   bool   `json:"is_current"`
}

const sessionOnlineWindowSeconds = 300 // 5 minutos

// TouchSession updates client IP, OS, app type and last_seen_at for an active session.
// Writes are throttled to at most once every 30 seconds unless metadata changed.
func (r *IdentityRepository) TouchSession(
	ctx context.Context,
	token, ipAddress, clientOS, clientApp string,
) {
	if len(token) != 43 {
		return
	}
	now := time.Now().UTC().Unix()
	hash := identity.TokenHash(token)
	_, _ = r.db.ExecContext(ctx, `
		UPDATE sessions
		SET ip_address = CASE WHEN ? <> '' THEN ? ELSE ip_address END,
		    client_os  = CASE WHEN ? <> '' THEN ? ELSE client_os END,
		    client_app = CASE WHEN ? <> '' THEN ? ELSE client_app END,
		    last_seen_at = ?
		WHERE token_hash = ?
		  AND blocked_at IS NULL
		  AND (
		      last_seen_at < ?
		      OR (ip_address <> ? AND ? <> '')
		      OR (client_os <> ? AND ? <> '')
		      OR (client_app <> ? AND ? <> '')
		  )
	`,
		ipAddress, ipAddress,
		clientOS, clientOS,
		clientApp, clientApp,
		now,
		hash,
		now-30,
		ipAddress, ipAddress,
		clientOS, clientOS,
		clientApp, clientApp,
	)
}

// ListClientSessions returns all non-expired sessions (including blocked ones) for Hosting management.
func (r *IdentityRepository) ListClientSessions(
	ctx context.Context,
	currentToken string,
) ([]ClientSession, error) {
	now := time.Now().UTC().Unix()
	currentHash := ""
	if len(currentToken) == 43 {
		currentHash = identity.TokenHash(currentToken)
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT s.token_hash, s.user_id, u.display_name, u.username, u.role,
		       COALESCE(s.ip_address, ''), COALESCE(s.client_os, ''), COALESCE(s.client_app, ''),
		       s.created_at, COALESCE(s.last_seen_at, s.created_at), s.blocked_at, u.disabled_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.expires_at > ?
		ORDER BY
		    CASE WHEN s.token_hash = ? THEN 0 ELSE 1 END,
		    COALESCE(s.last_seen_at, s.created_at) DESC
	`, now, currentHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []ClientSession{}
	for rows.Next() {
		var (
			hash       string
			item       ClientSession
			blockedAt  sql.NullInt64
			disabledAt sql.NullString
		)
		if err := rows.Scan(
			&hash,
			&item.UserID,
			&item.DisplayName,
			&item.Username,
			&item.Role,
			&item.IPAddress,
			&item.ClientOS,
			&item.ClientApp,
			&item.CreatedAt,
			&item.LastSeenAt,
			&blockedAt,
			&disabledAt,
		); err != nil {
			return nil, err
		}
		item.SessionID = hash
		item.IsCurrent = currentHash != "" && hash == currentHash
		if blockedAt.Valid {
			v := blockedAt.Int64
			item.BlockedAt = &v
		}
		if item.IPAddress == "" {
			item.IPAddress = "—"
		}
		if item.ClientOS == "" {
			item.ClientOS = "Desconhecido"
		}
		if item.ClientApp == "" {
			item.ClientApp = "Navegador Web"
		}
		switch {
		case blockedAt.Valid || (disabledAt.Valid && strings.TrimSpace(disabledAt.String) != ""):
			item.Status = "blocked"
		case now-item.LastSeenAt <= sessionOnlineWindowSeconds:
			item.Status = "connected"
		default:
			item.Status = "offline"
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// SetSessionBlocked blocks or unblocks a specific client session (never allowing self-block).
func (r *IdentityRepository) SetSessionBlocked(
	ctx context.Context,
	currentToken, sessionHash string,
	blocked bool,
) (string, error) {
	sessionHash = strings.TrimSpace(sessionHash)
	if len(sessionHash) != 64 {
		return "", identity.ErrInvalidInput
	}
	if len(currentToken) == 43 && identity.TokenHash(currentToken) == sessionHash {
		return "", identity.ErrForbidden
	}

	var username string
	err := r.db.QueryRowContext(ctx, `
		SELECT u.username
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, sessionHash).Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", identity.ErrInvalidInput
	}
	if err != nil {
		return "", err
	}

	if blocked {
		now := time.Now().UTC().Unix()
		_, err = r.db.ExecContext(ctx, `UPDATE sessions SET blocked_at = ? WHERE token_hash = ?`, now, sessionHash)
	} else {
		_, err = r.db.ExecContext(ctx, `UPDATE sessions SET blocked_at = NULL WHERE token_hash = ?`, sessionHash)
	}
	return username, err
}

// RemoveClientSession deletes a session entry (never allowing deletion of the current admin session).
func (r *IdentityRepository) RemoveClientSession(
	ctx context.Context,
	currentToken, sessionHash string,
) error {
	sessionHash = strings.TrimSpace(sessionHash)
	if len(sessionHash) != 64 {
		return identity.ErrInvalidInput
	}
	if len(currentToken) == 43 && identity.TokenHash(currentToken) == sessionHash {
		return identity.ErrForbidden
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, sessionHash)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return identity.ErrInvalidInput
	}
	return nil
}
