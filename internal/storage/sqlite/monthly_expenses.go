package sqlite

import (
	"alece/internal/expenses"
	"alece/internal/identity"
	"context"
	"database/sql"
	"strings"
	"time"
)

func profileCurrentMonth(ctx context.Context, tx *sql.Tx, profileID string) string {
	var tz string
	if err := tx.QueryRowContext(ctx, `SELECT timezone FROM profiles WHERE id = ?`, profileID).Scan(&tz); err == nil && tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return time.Now().In(loc).Format("2006-01")
		}
	}
	return time.Now().Format("2006-01")
}

// Fill missing months up to the current month, never copying payments.
func (r *ExpensesRepository) SyncMonths(ctx context.Context, t, p string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, t, p, identity.View); err != nil {
		return err
	}
	curMonth := profileCurrentMonth(ctx, tx, p)
	_, err = tx.ExecContext(ctx, `WITH RECURSIVE months(source,m) AS (
 SELECT e.id,strftime('%Y-%m',e.competence||'-01','+1 month') FROM expenses e
 WHERE e.profile_id=?1 AND e.series IS NOT NULL AND e.series<>'' AND e.kind='predictable' AND e.stop_month IS NULL AND e.competence<?2
 AND NOT EXISTS(SELECT 1 FROM expenses f WHERE f.profile_id=e.profile_id AND f.series=e.series AND f.competence>e.competence)
 UNION ALL SELECT source,strftime('%Y-%m',m||'-01','+1 month') FROM months WHERE m<?2)
 INSERT OR IGNORE INTO expenses(profile_id,id,name,kind,amount_cents,expense_date,competence,currency,created_by,created_at,category,funding_id,frequency,installment,series)
 SELECT e.profile_id,lower(hex(randomblob(24))),e.name,e.kind,e.amount_cents,
 min(m||substr(e.expense_date,8),date(m||'-01','+1 month','-1 day')),m,e.currency,e.created_by,?3,e.category,e.funding_id,'Mensal',e.installment,e.series
 FROM months JOIN expenses e ON e.id=source AND e.profile_id=?1`, p, curMonth, financialNow())
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *ExpensesRepository) Change(ctx context.Context, t, p, id, m string, next *expenses.Expense) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	action := identity.Edit
	if next == nil {
		action = identity.Delete
	}
	if err = authorize(ctx, tx, t, p, action); err != nil {
		return err
	}
	var series, day, oldName, oldCategory, oldFrequency string
	err = tx.QueryRowContext(ctx, "SELECT coalesce(series,''),expense_date,name,category,frequency FROM expenses WHERE profile_id=? AND id=? AND competence=?", p, id, m).Scan(&series, &day, &oldName, &oldCategory, &oldFrequency)
	if err != nil {
		return err
	}
	invalid := expenses.ErrInvalidExpense
	var fromRecurrence bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM recurrence_occurrences WHERE profile_id=? AND expense_id=?)", p, id).Scan(&fromRecurrence); err != nil {
		return err
	}
	if fromRecurrence {
		return invalid
	}
	if series != "" && (next == nil || next.Kind == expenses.Unexpected) {
		// End the old version before the selected month. Settled rows remain intact.
		if _, err = tx.ExecContext(ctx, "UPDATE expenses SET stop_month=? WHERE profile_id=? AND series=?", m, p, series); err != nil {
			return err
		}
	}
	var paid bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM expense_payments WHERE profile_id=? AND expense_id=?)", p, id).Scan(&paid); err != nil {
		return err
	}
	if paid && next == nil {
		alreadySettled, err := settledExpenseAmount(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if alreadySettled > 0 {
			return invalid
		}
		if _, err = tx.ExecContext(ctx, "UPDATE expenses SET series=NULL, stop_month=competence WHERE profile_id=? AND id=?", p, id); err != nil {
			return err
		}
		if series != "" {
			if _, err = tx.ExecContext(ctx, `DELETE FROM expenses WHERE profile_id=? AND series=? AND competence>? AND NOT EXISTS(SELECT 1 FROM expense_payments pay WHERE pay.profile_id=expenses.profile_id AND pay.expense_id=expenses.id)`, p, series, m); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	if next == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM expenses WHERE profile_id=? AND (id=? OR (series=? AND series<>'' AND competence>=?)) AND NOT EXISTS(SELECT 1 FROM expense_payments pay WHERE pay.profile_id=expenses.profile_id AND pay.expense_id=expenses.id)`, p, id, series, m)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	e := *next
	e.ID = id
	e.ProfileID = p
	e.Name = strings.TrimSpace(e.Name)
	e.Description = strings.TrimSpace(e.Description)
	if d := strings.TrimSpace(next.Date); len(d) == 10 {
		e.Date = d
	} else {
		e.Date = day
	}
	e.Competence = m
	if e.Validate() != nil || len(e.Installment) > 16 || e.FundingID == "" {
		return invalid
	}
	if paid {
		alreadySettled, err := settledExpenseAmount(ctx, tx, p, id)
		if err != nil {
			return err
		}
		if e.Amount < alreadySettled {
			return invalid
		}
	}
	if e.Kind == expenses.Predictable {
		if e.Category != "Essential" && e.Category != "Strategic" && e.Category != "Optional" {
			return invalid
		}
		if strings.TrimSpace(e.Frequency) == "" {
			e.Frequency = "Mensal"
		} else {
			e.Frequency = strings.TrimSpace(e.Frequency)
		}
	} else {
		e.Category = ""
		e.Frequency = "Única"
	}
	var valid bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM financial_accounts f JOIN ledger_accounts a ON a.profile_id=f.profile_id AND a.id=f.account_id WHERE f.profile_id=? AND f.account_id=? AND a.archived_at IS NULL)`, p, e.FundingID).Scan(&valid); err != nil || !valid {
		return invalid
	}
	if e.Kind == expenses.Unexpected && series != "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM expenses WHERE profile_id=? AND series=? AND competence>? AND NOT EXISTS(SELECT 1 FROM expense_payments pay WHERE pay.profile_id=expenses.profile_id AND pay.expense_id=expenses.id)`, p, series, m)
		if err != nil {
			return err
		}
	}
	var newSeries any
	if e.Kind == expenses.Predictable && e.Frequency != "Única" {
		newSeries = id
		if series != "" {
			newSeries = series
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE expenses SET name=?,description=?,kind=?,amount_cents=?,expense_date=?,category=?,funding_id=?,frequency=?,installment=?,series=?,stop_month=NULL
 WHERE profile_id=? AND id=?`, e.Name, e.Description, e.Kind, e.Amount, e.Date, e.Category, e.FundingID, e.Frequency, e.Installment, newSeries, p, id)
	if err != nil {
		return err
	}
	if series != "" && e.Kind == expenses.Predictable && e.Frequency != "Única" {
		_, err = tx.ExecContext(ctx, `UPDATE expenses
 SET name=?,kind=?,category=?,funding_id=?,frequency=?,installment=?,series=?,
     amount_cents=CASE WHEN NOT EXISTS(SELECT 1 FROM expense_payments pay WHERE pay.profile_id=expenses.profile_id AND pay.expense_id=expenses.id) THEN ? ELSE amount_cents END
 WHERE profile_id=? AND series=? AND competence>?`, e.Name, e.Kind, e.Category, e.FundingID, e.Frequency, e.Installment, newSeries, e.Amount, p, series, m)
		if err != nil {
			return err
		}
	}
	if oldFrequency != "Única" && e.Kind == expenses.Predictable && e.Frequency != "Única" &&
		(!strings.EqualFold(strings.TrimSpace(oldName), e.Name) || oldCategory != e.Category) {
		// Keep one-off sub-entries attached to the renamed/recategorized parent expense.
		_, err = tx.ExecContext(ctx, `UPDATE expenses
 SET name=?,category=?
 WHERE profile_id=? AND competence>=? AND frequency='Única' AND kind='predictable'
   AND lower(trim(name))=lower(trim(?)) AND category=?`,
			e.Name, e.Category, p, m, oldName, oldCategory)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
