package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

var auditMu sync.Mutex

type AuditEntry struct {
	ID          int64  `json:"id"`
	OccurredAt  string `json:"occurred_at"`
	ActorID     string `json:"actor_id"`
	ActorName   string `json:"actor_name"`
	ActorRole   string `json:"actor_role"`
	Action      string `json:"action"`
	EntityType  string `json:"entity_type"`
	EntityID    string `json:"entity_id"`
	ProfileID   string `json:"profile_id"`
	Summary     string `json:"summary"`
	DetailsJSON string `json:"details_json"`
	Outcome     string `json:"outcome"`
	PrevHash    string `json:"prev_hash"`
	EntryHash   string `json:"entry_hash"`
}

type AuditActor struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AuditFilter struct {
	Month    string  `json:"month"`
	ActorID  string  `json:"actor_id"`
	Action   string  `json:"action"`
	Sort     string  `json:"sort"`
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
	IDs      []int64 `json:"ids"`
}

type AuditPage struct {
	Items      []AuditEntry `json:"items"`
	Total      int          `json:"total"`
	Page       int          `json:"page"`
	PageSize   int          `json:"page_size"`
	Actions    []string     `json:"actions"`
	Actors     []AuditActor `json:"actors"`
	ChainValid bool         `json:"chain_valid"`
}

type AuditRepository struct {
	db *sql.DB
}

func NewAuditRepository(db *sql.DB) *AuditRepository {
	return &AuditRepository{db: db}
}

func computeAuditHash(prevHash string, e AuditEntry) string {
	payload := strings.Join([]string{
		prevHash,
		e.OccurredAt,
		e.ActorID,
		e.ActorName,
		e.ActorRole,
		e.Action,
		e.EntityType,
		e.EntityID,
		e.ProfileID,
		e.Summary,
		e.DetailsJSON,
		e.Outcome,
	}, "|")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func sanitizeAuditDetails(details map[string]any) string {
	if len(details) == 0 {
		return "{}"
	}
	clean := make(map[string]any, len(details))
	for k, v := range details {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "password") ||
			strings.Contains(lower, "secret") ||
			strings.Contains(lower, "token") ||
			strings.Contains(lower, "code") ||
			strings.Contains(lower, "hash") {
			continue
		}
		clean[k] = v
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func (r *AuditRepository) Record(ctx context.Context, e AuditEntry, details map[string]any) error {
	if r == nil || r.db == nil {
		return nil
	}
	e.Action = strings.TrimSpace(e.Action)
	if e.Action == "" {
		return fmt.Errorf("audit action is required")
	}
	if e.Outcome != "failure" {
		e.Outcome = "success"
	}
	if e.OccurredAt == "" {
		e.OccurredAt = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if e.DetailsJSON == "" {
		e.DetailsJSON = sanitizeAuditDetails(details)
	}

	auditMu.Lock()
	defer auditMu.Unlock()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	prevHash := "GENESIS"
	var last string
	err = tx.QueryRowContext(ctx, `SELECT entry_hash FROM audit_logs ORDER BY id DESC LIMIT 1`).Scan(&last)
	if err == nil && last != "" {
		prevHash = last
	} else if err != nil && err != sql.ErrNoRows {
		return err
	}

	e.PrevHash = prevHash
	e.EntryHash = computeAuditHash(prevHash, e)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_logs(
			occurred_at, actor_id, actor_name, actor_role,
			action, entity_type, entity_id, profile_id,
			summary, details_json, outcome, prev_hash, entry_hash
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		e.OccurredAt, e.ActorID, e.ActorName, e.ActorRole,
		e.Action, e.EntityType, e.EntityID, e.ProfileID,
		e.Summary, e.DetailsJSON, e.Outcome, e.PrevHash, e.EntryHash,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *AuditRepository) VerifyChain(ctx context.Context) (bool, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	return r.verifyChainTx(ctx, tx)
}

func (r *AuditRepository) verifyChainTx(ctx context.Context, tx *sql.Tx) (bool, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, occurred_at, actor_id, actor_name, actor_role,
		       action, entity_type, entity_id, profile_id,
		       summary, details_json, outcome, prev_hash, entry_hash
		FROM audit_logs
		ORDER BY id ASC
	`)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	expectedPrev := "GENESIS"
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(
			&e.ID, &e.OccurredAt, &e.ActorID, &e.ActorName, &e.ActorRole,
			&e.Action, &e.EntityType, &e.EntityID, &e.ProfileID,
			&e.Summary, &e.DetailsJSON, &e.Outcome, &e.PrevHash, &e.EntryHash,
		); err != nil {
			return false, err
		}
		if e.PrevHash != expectedPrev {
			return false, nil
		}
		if computeAuditHash(expectedPrev, e) != e.EntryHash {
			return false, nil
		}
		expectedPrev = e.EntryHash
	}
	return true, rows.Err()
}

func buildAuditWhere(f AuditFilter) (string, []any) {
	var clauses []string
	var args []any

	if len(f.IDs) > 0 {
		placeholders := make([]string, len(f.IDs))
		for i, id := range f.IDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "id IN ("+strings.Join(placeholders, ",")+")")
	}
	if m := strings.TrimSpace(f.Month); len(m) == 7 {
		if start, err := time.Parse("2006-01", m); err == nil {
			nextMonth := start.AddDate(0, 1, 0).Format("2006-01") + "-01"
			clauses = append(clauses, "occurred_at >= ? AND occurred_at < ?")
			args = append(args, m+"-01", nextMonth)
		} else {
			clauses = append(clauses, "substr(occurred_at, 1, 7) = ?")
			args = append(args, m)
		}
	}
	if actor := strings.TrimSpace(f.ActorID); actor != "" {
		clauses = append(clauses, "actor_id = ?")
		args = append(args, actor)
	}
	if act := strings.TrimSpace(f.Action); act != "" {
		clauses = append(clauses, "action = ?")
		args = append(args, act)
	}

	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (r *AuditRepository) List(ctx context.Context, f AuditFilter) (AuditPage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 200 {
		f.PageSize = 50
	}
	order := "DESC"
	if strings.EqualFold(f.Sort, "asc") {
		order = "ASC"
	}

	where, args := buildAuditWhere(f)

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return AuditPage{}, err
	}
	defer tx.Rollback()

	var total int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_logs"+where, args...).Scan(&total); err != nil {
		return AuditPage{}, err
	}

	offset := (f.Page - 1) * f.PageSize
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`
		SELECT id, occurred_at, actor_id, actor_name, actor_role,
		       action, entity_type, entity_id, profile_id,
		       summary, details_json, outcome, prev_hash, entry_hash
		FROM audit_logs%s
		ORDER BY occurred_at %s, id %s
		LIMIT ? OFFSET ?
	`, where, order, order), queryArgs...)
	if err != nil {
		return AuditPage{}, err
	}

	items := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(
			&e.ID, &e.OccurredAt, &e.ActorID, &e.ActorName, &e.ActorRole,
			&e.Action, &e.EntityType, &e.EntityID, &e.ProfileID,
			&e.Summary, &e.DetailsJSON, &e.Outcome, &e.PrevHash, &e.EntryHash,
		); err != nil {
			rows.Close()
			return AuditPage{}, err
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return AuditPage{}, err
	}
	rows.Close()

	actions := []string{}
	actionRows, err := tx.QueryContext(ctx, `SELECT DISTINCT action FROM audit_logs ORDER BY action ASC`)
	if err != nil {
		return AuditPage{}, err
	}
	for actionRows.Next() {
		var a string
		if err := actionRows.Scan(&a); err != nil {
			actionRows.Close()
			return AuditPage{}, err
		}
		actions = append(actions, a)
	}
	if err := actionRows.Err(); err != nil {
		actionRows.Close()
		return AuditPage{}, err
	}
	actionRows.Close()

	actors := []AuditActor{}
	actorRows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT actor_id, actor_name
		FROM audit_logs
		WHERE actor_id <> ''
		ORDER BY actor_name ASC
	`)
	if err != nil {
		return AuditPage{}, err
	}
	for actorRows.Next() {
		var a AuditActor
		if err := actorRows.Scan(&a.ID, &a.Name); err != nil {
			actorRows.Close()
			return AuditPage{}, err
		}
		actors = append(actors, a)
	}
	if err := actorRows.Err(); err != nil {
		actorRows.Close()
		return AuditPage{}, err
	}
	actorRows.Close()

	valid, _ := r.verifyChainTx(ctx, tx)

	return AuditPage{
		Items:      items,
		Total:      total,
		Page:       f.Page,
		PageSize:   f.PageSize,
		Actions:    actions,
		Actors:     actors,
		ChainValid: valid,
	}, nil
}

func (r *AuditRepository) ExportLog(ctx context.Context, f AuditFilter) (string, error) {
	order := "DESC"
	if strings.EqualFold(f.Sort, "asc") {
		order = "ASC"
	}
	where, args := buildAuditWhere(f)
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT id, occurred_at, actor_id, actor_name, actor_role,
		       action, entity_type, entity_id, profile_id,
		       summary, details_json, outcome, prev_hash, entry_hash
		FROM audit_logs%s
		ORDER BY occurred_at %s, id %s
	`, where, order, order), args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var b strings.Builder
	b.WriteString("# ALECE Audit Log Export (UTF-8)\n")
	b.WriteString("# GeneratedAt: " + time.Now().UTC().Format(time.RFC3339) + "\n")
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(
			&e.ID, &e.OccurredAt, &e.ActorID, &e.ActorName, &e.ActorRole,
			&e.Action, &e.EntityType, &e.EntityID, &e.ProfileID,
			&e.Summary, &e.DetailsJSON, &e.Outcome, &e.PrevHash, &e.EntryHash,
		); err != nil {
			return "", err
		}
		actor := e.ActorName
		if actor == "" {
			actor = "sistema"
		}
		if e.ActorRole != "" {
			actor = fmt.Sprintf("%s (%s)", actor, e.ActorRole)
		}
		line := fmt.Sprintf("[%s] id=%d outcome=%s actor=%q action=%s entity=%s:%s profile=%s summary=%q hash=%s\n",
			e.OccurredAt, e.ID, e.Outcome, actor, e.Action, e.EntityType, e.EntityID, e.ProfileID, e.Summary, e.EntryHash)
		b.WriteString(line)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return b.String(), nil
}
