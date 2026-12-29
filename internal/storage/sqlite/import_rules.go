package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"alece/internal/identity"
	"alece/internal/imports"
	"alece/internal/investments"
	"alece/internal/ledger"
)

func (r *FinanceRepository) ImportContext(
	ctx context.Context,
	token, profileID string,
) (imports.AnalyzeContext, map[string]bool, error) {
	var out imports.AnalyzeContext
	imported := map[string]bool{}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, nil, err
	}
	defer tx.Rollback()

	if err = authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return out, nil, err
	}

	_ = tx.QueryRowContext(
		ctx,
		`SELECT name FROM profiles WHERE id = ?`,
		profileID,
	).Scan(&out.HolderName)
	var userDisplayName string
	if tx.QueryRowContext(
		ctx,
		`SELECT coalesce(u.display_name, '')
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ?`,
		identity.TokenHash(token),
	).Scan(&userDisplayName) == nil {
		if len(strings.TrimSpace(userDisplayName)) > len(strings.TrimSpace(out.HolderName)) {
			out.HolderName = strings.TrimSpace(userDisplayName)
		}
	}

	// Accounts ordered by most historical activity first, then highest current balance.
	todayStr := time.Now().Format("2006-01-02")
	if rows, err := tx.QueryContext(
		ctx,
		`SELECT f.account_id, a.name, coalesce(f.institution, ''),
		        (SELECT count(*) FROM ledger_postings p
		         JOIN ledger_events e ON e.profile_id = p.profile_id AND e.id = p.event_id
		         WHERE p.profile_id = f.profile_id AND p.account_id = f.account_id
		           AND e.sealed = 1 AND (f.opening_event_id IS NULL OR e.id != f.opening_event_id))
		        +
		        (SELECT count(*) FROM expenses ex
		         WHERE ex.profile_id = f.profile_id AND ex.funding_id = f.account_id) AS mov_count
		 FROM financial_accounts f
		 JOIN ledger_accounts a ON a.profile_id = f.profile_id AND a.id = f.account_id
		 WHERE f.profile_id = ? AND a.archived_at IS NULL
		 ORDER BY a.name`,
		profileID,
	); err != nil {
		return out, imported, err
	} else {
		for rows.Next() {
			var acc imports.ContextAccount
			if err := rows.Scan(&acc.ID, &acc.Name, &acc.Institution, &acc.MovementCount); err != nil {
				rows.Close()
				return out, imported, err
			}
			out.Accounts = append(out.Accounts, acc)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, imported, err
		}
		rows.Close()
		for i := range out.Accounts {
			if bal, bErr := financialBalanceTx(ctx, tx, profileID, out.Accounts[i].ID, todayStr); bErr == nil && bal.Amount != nil {
				out.Accounts[i].BalanceCents = int64(*bal.Amount)
			}
		}
		// Sort: most movements DESC, then highest current balance DESC, then name ASC.
		for i := 0; i < len(out.Accounts); i++ {
			for j := i + 1; j < len(out.Accounts); j++ {
				a, b := out.Accounts[i], out.Accounts[j]
				swap := false
				if b.MovementCount != a.MovementCount {
					swap = b.MovementCount > a.MovementCount
				} else if b.BalanceCents != a.BalanceCents {
					swap = b.BalanceCents > a.BalanceCents
				} else {
					swap = strings.ToLower(b.Name) < strings.ToLower(a.Name)
				}
				if swap {
					out.Accounts[i], out.Accounts[j] = b, a
				}
			}
		}
	}

	// Distinct expenses (latest per normalized name)
	if rows, err := tx.QueryContext(
		ctx,
		`SELECT id, name, coalesce(category, ''), kind, amount_cents
		 FROM expenses
		 WHERE profile_id = ?
		   AND NOT (coalesce(series, '') = '' AND stop_month IS NOT NULL)
		 ORDER BY competence DESC, created_at DESC`,
		profileID,
	); err != nil {
		return out, imported, err
	} else {
		seen := map[string]bool{}
		for rows.Next() {
			var e imports.ContextExpense
			if err := rows.Scan(&e.ID, &e.Name, &e.Category, &e.Kind, &e.AmountCents); err != nil {
				rows.Close()
				return out, imported, err
			}
			key := strings.ToLower(strings.TrimSpace(e.Name))
			if key != "" && !seen[key] {
				seen[key] = true
				out.Expenses = append(out.Expenses, e)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, imported, err
		}
		rows.Close()
	}

	// Income schedules
	if rows, err := tx.QueryContext(
		ctx,
		`SELECT id, source, amount_cents
		 FROM income_schedules
		 WHERE profile_id = ? AND active = 1
		 ORDER BY source`,
		profileID,
	); err != nil {
		return out, imported, err
	} else {
		for rows.Next() {
			var inc imports.ContextIncome
			if err := rows.Scan(&inc.ID, &inc.Name, &inc.AmountCents); err != nil {
				rows.Close()
				return out, imported, err
			}
			out.Incomes = append(out.Incomes, inc)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, imported, err
		}
		rows.Close()
	}

	// Investments holdings
	if rows, err := tx.QueryContext(
		ctx,
		`SELECT document FROM portfolio_entries WHERE profile_id = ? ORDER BY rowid DESC`,
		profileID,
	); err != nil {
		return out, imported, err
	} else {
		seen := map[string]bool{}
		for rows.Next() {
			var raw string
			var entry investments.Entry
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return out, imported, err
			}
			if json.Unmarshal([]byte(raw), &entry) == nil {
				if entry.Kind == "goal" || entry.Kind == "reserve" {
					continue
				}
				key := strings.ToLower(strings.TrimSpace(entry.Name + "|" + entry.Institution))
				if !seen[key] {
					seen[key] = true
					out.Investments = append(out.Investments, imports.ContextInvestment{
						Name:        entry.Name,
						Institution: entry.Institution,
						Category:    entry.Category,
					})
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, imported, err
		}
		rows.Close()
	}

	// Learned rules
	if rows, err := tx.QueryContext(
		ctx,
		`SELECT pattern, target_type, target_name, category, account_id
		 FROM import_rules
		 WHERE profile_id = ?
		 ORDER BY hits DESC, updated_at DESC`,
		profileID,
	); err != nil {
		return out, imported, err
	} else {
		for rows.Next() {
			var rule imports.LearnedRule
			if err := rows.Scan(&rule.Pattern, &rule.TargetType, &rule.TargetName, &rule.Category, &rule.AccountID); err != nil {
				rows.Close()
				return out, imported, err
			}
			out.LearnedRules = append(out.LearnedRules, rule)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, imported, err
		}
		rows.Close()
	}

	// Already imported evidence IDs
	if rows, err := tx.QueryContext(
		ctx,
		`SELECT evidence_id FROM imported_entries WHERE profile_id = ?`,
		profileID,
	); err != nil {
		return out, imported, err
	} else {
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return out, imported, err
			}
			imported[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, imported, err
		}
		rows.Close()
	}

	return out, imported, nil
}

func (r *FinanceRepository) SaveImportRule(
	ctx context.Context,
	token, profileID string,
	rule imports.LearnedRule,
) error {
	pat := strings.TrimSpace(strings.ToLower(rule.Pattern))
	if pat == "" || strings.TrimSpace(rule.TargetType) == "" {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return err
	}
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO import_rules(profile_id, pattern, target_type, target_name, category, account_id, hits, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, 1, ?)
		 ON CONFLICT(profile_id, pattern) DO UPDATE SET
		   target_type = excluded.target_type,
		   target_name = excluded.target_name,
		   category = excluded.category,
		   account_id = excluded.account_id,
		   hits = import_rules.hits + 1,
		   updated_at = excluded.updated_at`,
		profileID,
		pat,
		strings.TrimSpace(rule.TargetType),
		strings.TrimSpace(rule.TargetName),
		strings.TrimSpace(rule.Category),
		strings.TrimSpace(rule.AccountID),
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *FinanceRepository) MarkImportedEntry(
	ctx context.Context,
	token, profileID string,
	evidenceID, fileHash, fileName, effectiveDate, description, paymentMethod string,
	amountCents int64,
	targetType, targetName string,
) error {
	if strings.TrimSpace(evidenceID) == "" {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return err
	}
	_, err = tx.ExecContext(
		ctx,
		`INSERT OR REPLACE INTO imported_entries(
			profile_id, evidence_id, file_hash, file_name, effective_date,
			description, payment_method, amount_cents, target_type, target_name, applied_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		profileID,
		evidenceID,
		fileHash,
		strings.TrimSpace(fileName),
		effectiveDate,
		strings.TrimSpace(description),
		strings.TrimSpace(paymentMethod),
		amountCents,
		targetType,
		targetName,
		time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *FinanceRepository) ImportedMovements(
	ctx context.Context,
	token, profileID, competence string,
) ([]imports.ImportedMovement, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.View); err != nil {
		return nil, err
	}
	query := `SELECT evidence_id, effective_date,
	                 CASE WHEN trim(description) != '' THEN description ELSE target_name END,
	                 payment_method, file_name, amount_cents, target_type, target_name
	          FROM imported_entries
	          WHERE profile_id = ?`
	args := []any{profileID}
	if len(competence) == 7 {
		query += ` AND substr(effective_date, 1, 7) = ?`
		args = append(args, competence)
	}
	query += ` ORDER BY effective_date DESC, applied_at DESC, rowid DESC`

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []imports.ImportedMovement{}
	for rows.Next() {
		var m imports.ImportedMovement
		var amt int64
		if err := rows.Scan(
			&m.ID, &m.Date, &m.Name, &m.PaymentMethod, &m.Source, &amt, &m.TargetType, &m.TargetName,
		); err != nil {
			return nil, err
		}
		m.AmountCents = fmtInt64(amt)
		out = append(out, m)
	}
	return out, rows.Err()
}

func fmtInt64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	var u uint64
	if neg {
		u = uint64(-(v + 1)) + 1
	} else {
		u = uint64(v)
	}
	var buf [24]byte
	i := len(buf)
	for u > 0 {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

var importRulesDiacritics = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c",
)

func normalizeExpenseNameSQL(s string) string {
	return strings.Join(strings.Fields(importRulesDiacritics.Replace(strings.ToLower(strings.TrimSpace(s)))), " ")
}

// FindUnpaidExpenseByName finds an expense with remaining unpaid balance in the given competence
// matching targetName (case/accent-insensitive), preferring predictable/recurring expenses first
// so multiple partial payments (e.g. fuel fill-ups) settle cumulatively into the same budget row.
func (r *FinanceRepository) FindUnpaidExpenseByName(
	ctx context.Context,
	token, profileID, competence, targetName string,
) (string, int64, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.View); err != nil {
		return "", 0, err
	}
	want := normalizeExpenseNameSQL(targetName)
	if want == "" {
		return "", 0, nil
	}
	rows, err := tx.QueryContext(
		ctx,
		`SELECT e.id, e.name, e.amount_cents,
		        COALESCE((
		          SELECT SUM(p.amount_cents)
		          FROM expense_payments p
		          JOIN ledger_events le
		            ON le.profile_id = p.profile_id AND le.id = p.event_id
		          WHERE p.profile_id = e.profile_id
		            AND p.expense_id = e.id
		            AND le.sealed = 1
		            AND NOT EXISTS (
		              SELECT 1 FROM ledger_events rev
		              WHERE rev.profile_id = le.profile_id
		                AND rev.reversal_of = le.id
		                AND rev.sealed = 1
		            )
		        ), 0) AS paid_cents
		 FROM expenses e
		 WHERE e.profile_id = ?
		   AND e.competence = ?
		   AND NOT (coalesce(e.series, '') = '' AND e.stop_month IS NOT NULL)
		 ORDER BY CASE WHEN e.kind = 'predictable' THEN 0 ELSE 1 END, e.id`,
		profileID, competence,
	)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		var amt, paid int64
		if err := rows.Scan(&id, &name, &amt, &paid); err != nil {
			return "", 0, err
		}
		remaining := amt - paid
		if remaining > 0 && normalizeExpenseNameSQL(name) == want {
			return id, remaining, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", 0, err
	}
	return "", 0, nil
}

// ApplyExpenseOffset reduces the net out-of-pocket amount of an existing expense
// (matching targetName in the given competence, or most recent competence as fallback)
// when a third-party reimbursement ('cost_offset') is applied against a pre-registered expense.
// Preserves amount_cents >= max(1, alreadySettled) and never mutates immutable expense_payments.
func (r *FinanceRepository) ApplyExpenseOffset(
	ctx context.Context,
	token, profileID, competence, targetName string,
	offsetCents int64,
) error {
	if offsetCents <= 0 {
		return nil
	}
	want := normalizeExpenseNameSQL(targetName)
	if want == "" {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return err
	}
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, name, competence, amount_cents
		 FROM expenses
		 WHERE profile_id = ?
		   AND NOT (coalesce(series, '') = '' AND stop_month IS NOT NULL)
		 ORDER BY CASE WHEN competence = ? THEN 0 ELSE 1 END, competence DESC, id`,
		profileID, competence,
	)
	if err != nil {
		return err
	}
	var expID string
	var currentAmt int64
	for rows.Next() {
		var id, name, comp string
		var amt int64
		if err := rows.Scan(&id, &name, &comp, &amt); err != nil {
			rows.Close()
			return err
		}
		if amt > 0 && normalizeExpenseNameSQL(name) == want {
			expID = id
			currentAmt = amt
			break
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if expID == "" {
		return nil
	}
	alreadySettled, err := settledExpenseAmount(ctx, tx, profileID, expID)
	if err != nil {
		return err
	}
	minAmt := int64(1)
	if int64(alreadySettled) > minAmt {
		minAmt = int64(alreadySettled)
	}
	newAmt := currentAmt - offsetCents
	if newAmt < minAmt {
		newAmt = minAmt
	}
	if newAmt >= currentAmt {
		return nil
	}
	if _, err := tx.ExecContext(
		ctx,
		`UPDATE expenses SET amount_cents = ? WHERE profile_id = ? AND id = ?`,
		newAmt, profileID, expID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// RecalculateRecurringForecasts updates the planned amount_cents of active recurring predictable
// expenses (series <> ”) using the rolling average of up to the 3 most recent months with actual
// spending (settled payments plus any unpaid imported one-off credit-card invoice items).
// For the current month row, amount_cents is clamped to at least the already-settled amount so
// Expense.Position(settled) invariants remain valid.
func (r *FinanceRepository) RecalculateRecurringForecasts(
	ctx context.Context,
	token, profileID string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return err
	}

	// 1. Collect actual monthly spend per normalized expense name across all months.
	// Includes all sealed, non-reversed expense_payments plus unpaid one-off expenses that were imported
	// (e.g. current-month credit-card invoice purchases awaiting next month's invoice payment).
	spendByNameMonth := map[string]map[string]ledger.Cents{}
	rows, err := tx.QueryContext(
		ctx,
		`SELECT e.name, e.competence,
		        COALESCE((
		          SELECT SUM(p.amount_cents)
		          FROM expense_payments p
		          JOIN ledger_events le
		            ON le.profile_id = p.profile_id AND le.id = p.event_id
		          WHERE p.profile_id = e.profile_id
		            AND p.expense_id = e.id
		            AND le.sealed = 1
		            AND NOT EXISTS (
		              SELECT 1 FROM ledger_events rev
		              WHERE rev.profile_id = le.profile_id
		                AND rev.reversal_of = le.id
		                AND rev.sealed = 1
		            )
		        ), 0) AS paid_cents,
		        CASE WHEN (e.series IS NULL OR e.series = '') THEN e.amount_cents ELSE 0 END AS oneoff_amt,
		        e.expense_date
		 FROM expenses e
		 WHERE e.profile_id = ?
		   AND NOT (coalesce(e.series, '') = '' AND e.stop_month IS NOT NULL)`,
		profileID,
	)
	if err != nil {
		return err
	}
	type expSpendRow struct {
		normName  string
		comp      string
		paid      int64
		oneoffAmt int64
		expDate   string
	}
	var expRows []expSpendRow
	for rows.Next() {
		var name, comp, expDate string
		var paid, oneoffAmt int64
		if err := rows.Scan(&name, &comp, &paid, &oneoffAmt, &expDate); err != nil {
			rows.Close()
			return err
		}
		norm := normalizeExpenseNameSQL(name)
		if norm == "" || comp == "" {
			continue
		}
		expRows = append(expRows, expSpendRow{
			normName:  norm,
			comp:      comp,
			paid:      paid,
			oneoffAmt: oneoffAmt,
			expDate:   expDate,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	// Index imported credit-card invoice entries so unpaid current-month invoice items count as actual spend.
	importedCardKeys := map[string]int{}
	impRows, err := tx.QueryContext(
		ctx,
		`SELECT target_name, effective_date, ABS(amount_cents), payment_method
		 FROM imported_entries
		 WHERE profile_id = ? AND target_type = 'expense'`,
		profileID,
	)
	if err != nil {
		return err
	}
	for impRows.Next() {
		var tName, effDate, pm string
		var amt int64
		if err := impRows.Scan(&tName, &effDate, &amt, &pm); err != nil {
			impRows.Close()
			return err
		}
		pmLow := strings.ToLower(strings.TrimSpace(pm))
		if strings.HasPrefix(pmLow, "cartão") || strings.HasPrefix(pmLow, "cartao") {
			key := normalizeExpenseNameSQL(tName) + "|" + effDate + "|" + fmtInt64(amt)
			importedCardKeys[key]++
		}
	}
	if err := impRows.Err(); err != nil {
		impRows.Close()
		return err
	}
	impRows.Close()

	for _, er := range expRows {
		actual := er.paid
		if actual == 0 && er.oneoffAmt > 0 {
			key := er.normName + "|" + er.expDate + "|" + fmtInt64(er.oneoffAmt)
			if importedCardKeys[key] > 0 {
				actual = er.oneoffAmt
				importedCardKeys[key]--
			}
		}
		if actual <= 0 {
			continue
		}
		if spendByNameMonth[er.normName] == nil {
			spendByNameMonth[er.normName] = map[string]ledger.Cents{}
		}
		nextVal, err := spendByNameMonth[er.normName][er.comp].Add(ledger.Cents(actual))
		if err != nil {
			return err
		}
		spendByNameMonth[er.normName][er.comp] = nextVal
	}

	// 2. Find active recurring predictable expenses and update current/future rows with the
	// rolling average of up to the 3 most recent months with actual spending.
	currentMonth := profileCurrentMonth(ctx, tx, profileID)
	recRows, err := tx.QueryContext(
		ctx,
		`SELECT e.id, e.name, e.competence, e.series,
		        COALESCE((
		          SELECT SUM(p.amount_cents)
		          FROM expense_payments p
		          JOIN ledger_events le
		            ON le.profile_id = p.profile_id AND le.id = p.event_id
		          WHERE p.profile_id = e.profile_id
		            AND p.expense_id = e.id
		            AND le.sealed = 1
		            AND NOT EXISTS (
		              SELECT 1 FROM ledger_events rev
		              WHERE rev.profile_id = le.profile_id
		                AND rev.reversal_of = le.id
		                AND rev.sealed = 1
		            )
		        ), 0) AS paid_cents
		 FROM expenses e
		 WHERE e.profile_id = ?
		   AND e.kind = 'predictable'
		   AND e.series IS NOT NULL AND e.series <> ''
		   AND e.stop_month IS NULL
		   AND e.competence >= ?`,
		profileID, currentMonth,
	)
	if err != nil {
		return err
	}
	type recTarget struct {
		id       string
		normName string
		paid     int64
	}
	var targets []recTarget
	for recRows.Next() {
		var id, name, comp, series string
		var paid int64
		if err := recRows.Scan(&id, &name, &comp, &series, &paid); err != nil {
			recRows.Close()
			return err
		}
		targets = append(targets, recTarget{
			id:       id,
			normName: normalizeExpenseNameSQL(name),
			paid:     paid,
		})
	}
	if err := recRows.Err(); err != nil {
		recRows.Close()
		return err
	}
	recRows.Close()

	for _, t := range targets {
		byMonth := spendByNameMonth[t.normName]
		if len(byMonth) == 0 {
			continue
		}
		months := make([]string, 0, len(byMonth))
		for m, v := range byMonth {
			if v > 0 {
				months = append(months, m)
			}
		}
		if len(months) == 0 {
			continue
		}
		// Sort descending so we take at most the 3 most recent months.
		for i := 0; i < len(months); i++ {
			for j := i + 1; j < len(months); j++ {
				if months[j] > months[i] {
					months[i], months[j] = months[j], months[i]
				}
			}
		}
		if len(months) > 3 {
			months = months[:3]
		}
		var sum ledger.Cents
		for _, m := range months {
			var addErr error
			sum, addErr = sum.Add(byMonth[m])
			if addErr != nil {
				return addErr
			}
		}
		n := int64(len(months))
		avg := int64(sum)/n + (int64(sum)%n*2)/n/2
		if avg <= 0 {
			continue
		}
		if avg < t.paid {
			avg = t.paid
		}
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE expenses SET amount_cents = ? WHERE profile_id = ? AND id = ?`,
			avg, profileID, t.id,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}
