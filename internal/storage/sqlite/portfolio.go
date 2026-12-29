package sqlite

import (
	"context"
	"encoding/json"

	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/investments"
)

type PortfolioEntry = investments.Entry

func (r *FinanceRepository) Portfolio(ctx context.Context, token, profile, month string, entry *PortfolioEntry) ([]PortfolioEntry, error) {
	invalid := expenses.ErrInvalidExpense
	if !expenses.ValidCompetence(month) {
		return nil, invalid
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	right := identity.View
	if entry != nil {
		right = identity.Edit
	}
	if err = authorize(ctx, tx, token, profile, right); err != nil {
		return nil, err
	}
	if entry != nil {
		e := *entry
		if !e.Normalize() {
			return nil, invalid
		}
		if e.Kind == "reserve" {
			_, err = tx.ExecContext(ctx, saveTerms, profile, month, e.Months)
			if err != nil {
				return nil, err
			}
			return nil, tx.Commit()
		}
		if e.Kind != "goal" {
			if err := movementDate(ctx, tx, profile, e.Date); err != nil {
				return nil, err
			}
		}
		if e.Kind == "goal" && e.Focused {
			_, err = tx.ExecContext(
				ctx,
				`UPDATE portfolio_entries
				 SET document = json_set(document, '$.Focused', json('false'))
				 WHERE profile_id = ?
				   AND id != ?
				   AND json_extract(document, '$.Kind') = 'goal'
				   AND json_extract(document, '$.Category') = ?
				   AND json_extract(document, '$.Focused') = 1`,
				profile, e.ID, e.Category,
			)
			if err != nil {
				return nil, err
			}
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		query := "INSERT INTO portfolio_entries(profile_id,id,document) VALUES(?,?,?)"
		query += " ON CONFLICT(profile_id,id) DO UPDATE SET document=excluded.document WHERE json_extract(portfolio_entries.document,'$.Kind')=json_extract(excluded.document,'$.Kind')"
		result, err := tx.ExecContext(ctx, query, profile, e.ID, string(raw))
		if err != nil {
			return nil, err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return nil, invalid
		}
		return nil, tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, "SELECT document FROM portfolio_entries WHERE profile_id=? ORDER BY rowid", profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []PortfolioEntry{}
	for rows.Next() {
		var raw string
		var item PortfolioEntry
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const saveTerms = "INSERT INTO reserve_terms(profile_id,competence,months) VALUES(?,?,?) ON CONFLICT(profile_id,competence) DO UPDATE SET months=excluded.months"

func (r *FinanceRepository) RemoveEntries(ctx context.Context, t, p string, ids []string) error {
	if len(ids) == 0 {
		return expenses.ErrInvalidExpense
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.Delete); err != nil {
		return err
	}
	for _, id := range ids {
		if len(id) != 36 {
			return expenses.ErrInvalidExpense
		}
		var kind string
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(json_extract(document, '$.Kind'), '') FROM portfolio_entries WHERE profile_id=? AND id=?", p, id).Scan(&kind); err != nil {
			return expenses.ErrInvalidExpense
		}
		if kind == "reserve" {
			return identity.ErrForbidden
		}
		result, err := tx.ExecContext(ctx, "DELETE FROM portfolio_entries WHERE profile_id=? AND id=?", p, id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return expenses.ErrInvalidExpense
		}
	}
	return tx.Commit()
}
