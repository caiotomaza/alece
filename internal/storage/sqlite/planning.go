package sqlite

import (
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/planning"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type Plan = planning.Plan
type Source = planning.Source

func (r *FinanceRepository) Plan(ctx context.Context, token, p, m string, next *Plan) (Plan, error) {
	var plan Plan
	if !expenses.ValidCompetence(m) {
		return plan, expenses.ErrInvalidExpense
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return plan, err
	}
	defer tx.Rollback()
	action := identity.View
	if next != nil {
		action = identity.Edit
	}
	if err = authorize(ctx, tx, token, p, action); err != nil {
		return plan, err
	}
	var doc string
	err = tx.QueryRowContext(ctx, "SELECT document FROM monthly_plans WHERE profile_id=? AND competence=? ORDER BY revision DESC LIMIT 1", p, m).Scan(&doc)
	if err == nil {
		if err = json.Unmarshal([]byte(doc), &plan); err != nil {
			return plan, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return plan, err
	}
	if next == nil {
		err = tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT months FROM reserve_terms WHERE profile_id=? AND competence<=? ORDER BY competence DESC LIMIT 1),9)", p, m).Scan(&plan.Months)
		if err != nil {
			return plan, err
		}
		return plan, nil
	}
	invalid := expenses.ErrInvalidExpense
	if next.Revision != plan.Revision {
		return plan, invalid
	}
	if err := next.Validate(); err != nil {
		return plan, err
	}
	seen := map[string]bool{}
	for _, account := range []string{next.ReserveAccount, next.AssetsAccount, next.DevelopmentAccount, next.ConsumptionAccount} {
		if account == "" {
			continue
		}
		if seen[account] {
			return plan, invalid
		}
		seen[account] = true
		var ok bool
		err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM financial_accounts WHERE profile_id=? AND account_id=?)", p, account).Scan(&ok)
		if err != nil || !ok {
			return plan, invalid
		}
	}
	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return plan, err
	}
	next.Revision++
	raw, err := json.Marshal(next)
	if err != nil {
		return plan, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO monthly_plans(profile_id,competence,revision,author_id,document) VALUES(?,?,?,?,?)", p, m, next.Revision, actor.ID, string(raw))
	if err != nil {
		return plan, err
	}
	if _, err = tx.ExecContext(ctx, saveTerms, p, m, next.Months); err != nil {
		return plan, err
	}
	return *next, tx.Commit()
}
