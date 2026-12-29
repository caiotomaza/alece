package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"alece/internal/identity"
)

type ImportAnalysisSummary struct {
	ID           string   `json:"id"`
	Seq          int      `json:"seq"`
	Status       string   `json:"status"`
	FileCount    int      `json:"file_count"`
	ItemCount    int      `json:"item_count"`
	AppliedCount int      `json:"applied_count"`
	MonthsLabel  string   `json:"months_label"`
	FileNames    []string `json:"file_names"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

type ImportAnalysisRecord struct {
	ID                 string          `json:"id"`
	Seq                int             `json:"seq"`
	Status             string          `json:"status"`
	FilesJSON          json.RawMessage `json:"files"`
	ItemsJSON          json.RawMessage `json:"items"`
	SelectedMonthsJSON json.RawMessage `json:"selected_months"`
	SummaryJSON        json.RawMessage `json:"summary"`
	CreatedAt          string          `json:"created_at"`
	UpdatedAt          string          `json:"updated_at"`
}

func newAnalysisID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "anl_" + hex.EncodeToString(b[:])
}

func summarizeAnalysisPayload(filesRaw, itemsRaw, summaryRaw []byte) (int, int, int, string, []string) {
	var files []struct {
		FileName string `json:"file_name"`
	}
	_ = json.Unmarshal(filesRaw, &files)
	fileNames := make([]string, 0, len(files))
	for _, f := range files {
		if n := strings.TrimSpace(f.FileName); n != "" {
			fileNames = append(fileNames, n)
		}
	}

	var items []struct {
		Month string `json:"month"`
	}
	_ = json.Unmarshal(itemsRaw, &items)
	monthSet := map[string]bool{}
	for _, it := range items {
		if len(it.Month) == 7 {
			monthSet[it.Month] = true
		}
	}
	months := make([]string, 0, len(monthSet))
	for m := range monthSet {
		months = append(months, m)
	}
	sort.Strings(months)
	fmtMonth := func(m string) string {
		if len(m) < 7 {
			return m
		}
		return m[5:7] + "/" + m[:4]
	}
	monthsLabel := ""
	if len(months) == 1 {
		monthsLabel = fmtMonth(months[0])
	} else if len(months) > 1 {
		monthsLabel = fmtMonth(months[0]) + " a " + fmtMonth(months[len(months)-1])
	}

	var sum struct {
		Applied int `json:"applied"`
	}
	_ = json.Unmarshal(summaryRaw, &sum)

	return len(files), len(items), sum.Applied, monthsLabel, fileNames
}

func (r *FinanceRepository) SaveImportAnalysis(
	ctx context.Context,
	token, profileID string,
	rec ImportAnalysisRecord,
) (ImportAnalysisSummary, error) {
	var empty ImportAnalysisSummary
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if err := authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}

	now := time.Now().Format(time.RFC3339)
	status := strings.TrimSpace(rec.Status)
	if status != "applied" {
		status = "draft"
	}
	filesStr := "[]"
	if len(rec.FilesJSON) > 0 {
		filesStr = string(rec.FilesJSON)
	}
	itemsStr := "[]"
	if len(rec.ItemsJSON) > 0 {
		itemsStr = string(rec.ItemsJSON)
	}
	monthsStr := "[]"
	if len(rec.SelectedMonthsJSON) > 0 {
		monthsStr = string(rec.SelectedMonthsJSON)
	}
	summaryStr := "{}"
	if len(rec.SummaryJSON) > 0 {
		summaryStr = string(rec.SummaryJSON)
	}

	id := strings.TrimSpace(rec.ID)
	var seq int
	var createdAt string

	if id != "" {
		err := tx.QueryRowContext(
			ctx,
			`SELECT seq, created_at FROM import_analyses WHERE id = ? AND profile_id = ?`,
			id, profileID,
		).Scan(&seq, &createdAt)
		if err == nil {
			if _, err := tx.ExecContext(
				ctx,
				`UPDATE import_analyses
				 SET status = ?, files_json = ?, items_json = ?, selected_months_json = ?, summary_json = ?, updated_at = ?
				 WHERE id = ? AND profile_id = ?`,
				status, filesStr, itemsStr, monthsStr, summaryStr, now, id, profileID,
			); err != nil {
				return empty, err
			}
		} else if errors.Is(err, sql.ErrNoRows) {
			id = ""
		} else {
			return empty, err
		}
	}

	if id == "" {
		id = newAnalysisID()
		createdAt = now
		_ = tx.QueryRowContext(
			ctx,
			`SELECT COALESCE(MAX(seq), 0) + 1 FROM import_analyses WHERE profile_id = ?`,
			profileID,
		).Scan(&seq)
		if seq <= 0 {
			seq = 1
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO import_analyses (id, profile_id, seq, status, files_json, items_json, selected_months_json, summary_json, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, profileID, seq, status, filesStr, itemsStr, monthsStr, summaryStr, createdAt, now,
		); err != nil {
			return empty, err
		}
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	fc, ic, ac, ml, fns := summarizeAnalysisPayload([]byte(filesStr), []byte(itemsStr), []byte(summaryStr))
	return ImportAnalysisSummary{
		ID:           id,
		Seq:          seq,
		Status:       status,
		FileCount:    fc,
		ItemCount:    ic,
		AppliedCount: ac,
		MonthsLabel:  ml,
		FileNames:    fns,
		CreatedAt:    createdAt,
		UpdatedAt:    now,
	}, nil
}

func (r *FinanceRepository) ListImportAnalyses(
	ctx context.Context,
	token, profileID string,
) ([]ImportAnalysisSummary, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := authorize(ctx, tx, token, profileID, identity.View); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, seq, status, files_json, items_json, summary_json, created_at, updated_at
		 FROM import_analyses
		 WHERE profile_id = ?
		 ORDER BY updated_at DESC, seq DESC`,
		profileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ImportAnalysisSummary, 0)
	for rows.Next() {
		var id, status, filesStr, itemsStr, summaryStr, createdAt, updatedAt string
		var seq int
		if err := rows.Scan(&id, &seq, &status, &filesStr, &itemsStr, &summaryStr, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		fc, ic, ac, ml, fns := summarizeAnalysisPayload([]byte(filesStr), []byte(itemsStr), []byte(summaryStr))
		out = append(out, ImportAnalysisSummary{
			ID:           id,
			Seq:          seq,
			Status:       status,
			FileCount:    fc,
			ItemCount:    ic,
			AppliedCount: ac,
			MonthsLabel:  ml,
			FileNames:    fns,
			CreatedAt:    createdAt,
			UpdatedAt:    updatedAt,
		})
	}
	return out, rows.Err()
}

func (r *FinanceRepository) GetImportAnalysis(
	ctx context.Context,
	token, profileID, id string,
) (ImportAnalysisRecord, error) {
	var rec ImportAnalysisRecord
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return rec, err
	}
	defer tx.Rollback()
	if err := authorize(ctx, tx, token, profileID, identity.View); err != nil {
		return rec, err
	}

	var filesStr, itemsStr, monthsStr, summaryStr string
	err = tx.QueryRowContext(
		ctx,
		`SELECT id, seq, status, files_json, items_json, selected_months_json, summary_json, created_at, updated_at
		 FROM import_analyses
		 WHERE id = ? AND profile_id = ?`,
		strings.TrimSpace(id), profileID,
	).Scan(&rec.ID, &rec.Seq, &rec.Status, &filesStr, &itemsStr, &monthsStr, &summaryStr, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return rec, err
	}
	rec.FilesJSON = json.RawMessage(filesStr)
	rec.ItemsJSON = json.RawMessage(itemsStr)
	rec.SelectedMonthsJSON = json.RawMessage(monthsStr)
	rec.SummaryJSON = json.RawMessage(summaryStr)
	return rec, nil
}

func (r *FinanceRepository) DeleteImportAnalysis(
	ctx context.Context,
	token, profileID, id string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := authorize(ctx, tx, token, profileID, identity.Delete); err != nil {
		return err
	}
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM import_analyses WHERE id = ? AND profile_id = ?`,
		strings.TrimSpace(id), profileID,
	); err != nil {
		return err
	}
	return tx.Commit()
}
