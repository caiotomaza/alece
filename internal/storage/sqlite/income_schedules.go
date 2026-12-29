package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alece/internal/identity"
	"alece/internal/income"
	"alece/internal/ledger"
)

type IncomeScheduleInput struct {
	Source    string       `json:"source"`
	AccountID string       `json:"account_id"`
	Amount    ledger.Cents `json:"amount_cents"`
	Rule      string       `json:"rule"`
	StartDate string       `json:"start_date"`
}

type IncomeSchedule struct {
	ID         string       `json:"id"`
	ProfileID  string       `json:"profile_id"`
	Source     string       `json:"source"`
	AccountID  string       `json:"account_id"`
	Amount     ledger.Cents `json:"amount_cents"`
	Rule       string       `json:"rule"`
	StartDate  string       `json:"start_date"`
	DayOfMonth int          `json:"day_of_month"`
	Active     bool         `json:"active"`
	CreatedAt  string       `json:"created_at"`
}

type PendingIncome struct {
	ScheduleID string       `json:"schedule_id"`
	Source     string       `json:"source"`
	AccountID  string       `json:"account_id"`
	Amount     ledger.Cents `json:"amount_cents"`
	Rule       string       `json:"rule"`
	Competence string       `json:"competence"`
	DueDate    string       `json:"due_date"`
}

type IncomeScheduleRepository struct {
	db *sql.DB
}

func NewIncomeScheduleRepository(db *sql.DB) *IncomeScheduleRepository {
	return &IncomeScheduleRepository{db: db}
}

func normalizeIncomeSchedule(input IncomeScheduleInput) (IncomeScheduleInput, int, error) {
	input.Source = strings.TrimSpace(input.Source)
	input.AccountID = strings.TrimSpace(input.AccountID)
	input.Rule = strings.TrimSpace(input.Rule)
	input.StartDate = strings.TrimSpace(input.StartDate)

	if input.Source == "" || len(input.Source) > 512 || !utf8.ValidString(input.Source) ||
		input.AccountID == "" || input.Amount <= 0 {
		return input, 0, income.ErrInvalidInput
	}
	switch input.Rule {
	case "fixed_day", "fifth_business_day", "once":
	default:
		return input, 0, income.ErrInvalidInput
	}
	parsed, err := time.Parse("2006-01-02", input.StartDate)
	if err != nil || parsed.Format("2006-01-02") != input.StartDate {
		return input, 0, income.ErrInvalidInput
	}
	return input, parsed.Day(), nil
}

func (r *IncomeScheduleRepository) Create(
	ctx context.Context,
	token, profileID string,
	input IncomeScheduleInput,
) (IncomeSchedule, error) {
	var empty IncomeSchedule
	norm, day, err := normalizeIncomeSchedule(input)
	if err != nil {
		return empty, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}
	if err := authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}

	var exists int
	if err := tx.QueryRowContext(ctx, `
		SELECT 1
		FROM financial_accounts f
		JOIN ledger_accounts l
		  ON l.profile_id = f.profile_id AND l.id = f.account_id
		WHERE f.profile_id = ? AND f.account_id = ?
		  AND l.archived_at IS NULL AND l.currency = 'BRL' AND l.kind = 'asset'
	`, profileID, norm.AccountID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return empty, ErrAccountUnavailable
		}
		return empty, err
	}

	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return empty, err
	}
	id := hex.EncodeToString(buf[:])
	now := time.Now().UTC().Format(time.RFC3339Nano)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO income_schedules(
			id, profile_id, source, account_id, amount_cents,
			rule, start_date, day_of_month, active, created_by, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
	`, id, profileID, norm.Source, norm.AccountID, norm.Amount, norm.Rule, norm.StartDate, day, actor.ID, now)
	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return IncomeSchedule{
		ID:         id,
		ProfileID:  profileID,
		Source:     norm.Source,
		AccountID:  norm.AccountID,
		Amount:     norm.Amount,
		Rule:       norm.Rule,
		StartDate:  norm.StartDate,
		DayOfMonth: day,
		Active:     true,
		CreatedAt:  now,
	}, nil
}

func (r *IncomeScheduleRepository) List(
	ctx context.Context,
	token, profileID string,
) ([]IncomeSchedule, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := authorize(ctx, tx, token, profileID, identity.View); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT id, profile_id, source, account_id, amount_cents, rule, start_date, day_of_month, active, created_at
		FROM income_schedules
		WHERE profile_id = ? AND active = 1
		ORDER BY start_date ASC, source ASC
	`, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []IncomeSchedule
	for rows.Next() {
		var s IncomeSchedule
		var active int
		if err := rows.Scan(&s.ID, &s.ProfileID, &s.Source, &s.AccountID, &s.Amount, &s.Rule, &s.StartDate, &s.DayOfMonth, &active, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.Active = active == 1
		result = append(result, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *IncomeScheduleRepository) Delete(
	ctx context.Context,
	token, profileID, scheduleID string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := authorize(ctx, tx, token, profileID, identity.Delete); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE income_schedules SET active = 0
		WHERE id = ? AND profile_id = ? AND active = 1
	`, strings.TrimSpace(scheduleID), profileID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func scheduleDueDateForMonth(year int, month time.Month, rule string, dayOfMonth int) string {
	switch rule {
	case "fifth_business_day":
		business := 0
		for d := 1; d <= 15; d++ {
			t := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
			if t.Weekday() != time.Saturday && t.Weekday() != time.Sunday {
				business++
				if business == 5 {
					return t.Format("2006-01-02")
				}
			}
		}
		return fmt.Sprintf("%04d-%02d-07", year, month)
	default:
		lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
		day := dayOfMonth
		if day > lastDay {
			day = lastDay
		}
		if day < 1 {
			day = 1
		}
		return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
	}
}

// Pending returns all active income schedules that have a due date on or before asOfDate
// (defaults to today in the profile's timezone) and have not been received or skipped yet.
func (r *IncomeScheduleRepository) Pending(
	ctx context.Context,
	token, profileID, asOfDate string,
) ([]PendingIncome, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := authorize(ctx, tx, token, profileID, identity.View); err != nil {
		return nil, err
	}

	if strings.TrimSpace(asOfDate) == "" {
		var timezone string
		if err := tx.QueryRowContext(ctx, `SELECT timezone FROM profiles WHERE id = ?`, profileID).Scan(&timezone); err != nil {
			return nil, err
		}
		loc, err := time.LoadLocation(timezone)
		if err != nil {
			return nil, err
		}
		asOfDate = time.Now().In(loc).Format("2006-01-02")
	}

	asOfTime, err := time.Parse("2006-01-02", asOfDate)
	if err != nil {
		return nil, income.ErrInvalidInput
	}
	asOfMonth := time.Date(asOfTime.Year(), asOfTime.Month(), 1, 0, 0, 0, 0, time.UTC)

	rows, err := tx.QueryContext(ctx, `
		SELECT id, source, account_id, amount_cents, rule, start_date, day_of_month
		FROM income_schedules
		WHERE profile_id = ? AND active = 1 AND start_date <= ?
		ORDER BY start_date ASC, source ASC
	`, profileID, asOfDate)
	if err != nil {
		return nil, err
	}
	var schedules []IncomeSchedule
	for rows.Next() {
		var s IncomeSchedule
		if err := rows.Scan(&s.ID, &s.Source, &s.AccountID, &s.Amount, &s.Rule, &s.StartDate, &s.DayOfMonth); err != nil {
			rows.Close()
			return nil, err
		}
		schedules = append(schedules, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	handledSet := make(map[[2]string]bool)
	if len(schedules) > 0 {
		evRows, err := tx.QueryContext(ctx, `
			SELECT e.schedule_id, e.competence
			FROM income_schedule_events e
			JOIN income_schedules s ON s.id = e.schedule_id
			WHERE s.profile_id = ? AND s.active = 1
		`, profileID)
		if err != nil {
			return nil, err
		}
		for evRows.Next() {
			var sid, comp string
			if err := evRows.Scan(&sid, &comp); err != nil {
				evRows.Close()
				return nil, err
			}
			handledSet[[2]string{sid, comp}] = true
		}
		if err := evRows.Err(); err != nil {
			evRows.Close()
			return nil, err
		}
		evRows.Close()
	}

	minStartMonth := time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC)
	var pending []PendingIncome
	for _, s := range schedules {
		startTime, err := time.Parse("2006-01-02", s.StartDate)
		if err != nil {
			continue
		}
		startMonth := time.Date(startTime.Year(), startTime.Month(), 1, 0, 0, 0, 0, time.UTC)

		if s.Rule == "once" {
			comp := startMonth.Format("2006-01")
			if !handledSet[[2]string{s.ID, comp}] && s.StartDate <= asOfDate {
				pending = append(pending, PendingIncome{
					ScheduleID: s.ID,
					Source:     s.Source,
					AccountID:  s.AccountID,
					Amount:     s.Amount,
					Rule:       s.Rule,
					Competence: comp,
					DueDate:    s.StartDate,
				})
			}
			continue
		}

		if startMonth.Before(minStartMonth) {
			startMonth = minStartMonth
		}
		for m := startMonth; !m.After(asOfMonth); m = m.AddDate(0, 1, 0) {
			comp := m.Format("2006-01")
			due := scheduleDueDateForMonth(m.Year(), m.Month(), s.Rule, s.DayOfMonth)
			if due < s.StartDate {
				due = s.StartDate
			}
			if due > asOfDate {
				continue
			}
			if !handledSet[[2]string{s.ID, comp}] {
				pending = append(pending, PendingIncome{
					ScheduleID: s.ID,
					Source:     s.Source,
					AccountID:  s.AccountID,
					Amount:     s.Amount,
					Rule:       s.Rule,
					Competence: comp,
					DueDate:    due,
				})
			}
		}
	}

	return pending, nil
}

func (r *IncomeScheduleRepository) Confirm(
	ctx context.Context,
	token, profileID, scheduleID, competence string,
	receipt income.Receipt,
) (MovementReceipt, error) {
	var empty MovementReceipt
	scheduleID = strings.TrimSpace(scheduleID)
	competence = strings.TrimSpace(competence)
	if scheduleID == "" || len(competence) != 7 {
		return empty, income.ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if err = authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}
	var source, rule, accountID, start string
	var amount ledger.Cents
	var active bool
	var day int
	err = tx.QueryRowContext(ctx, `SELECT source,account_id,amount_cents,rule,start_date,day_of_month,active FROM income_schedules WHERE id=? AND profile_id=?`, scheduleID, profileID).Scan(&source, &accountID, &amount, &rule, &start, &day, &active)
	if err != nil {
		return empty, err
	}
	if err = checkOccurrence(ctx, tx, profileID, start, rule, day, competence); err != nil {
		return empty, err
	}

	if strings.TrimSpace(receipt.Source) == "" {
		receipt.Source = source
	}
	if strings.TrimSpace(receipt.AccountID) == "" {
		receipt.AccountID = accountID
	}
	if receipt.Amount == 0 {
		receipt.Amount = amount
	}
	receipt.Competence = competence

	// Repetir uma confirmação só é válido com o mesmo recibo, autor e conteúdo.
	var previous sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT receipt_event_id FROM income_schedule_events WHERE schedule_id=? AND competence=?`, scheduleID, competence).Scan(&previous)
	resolved := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}
	if resolved && !previous.Valid || !resolved && !active {
		return empty, ErrIdempotencyConflict
	}
	var existing bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM income_receipts WHERE profile_id=? AND idempotency_key=?)`, profileID, strings.TrimSpace(receipt.IdempotencyKey)).Scan(&existing)
	if err != nil {
		return empty, err
	}
	if existing != resolved {
		return empty, ErrIdempotencyConflict
	}
	rec, err := recordIncomeTx(ctx, tx, token, profileID, receipt)
	if err != nil {
		return empty, err
	}
	if resolved {
		if rec.EventID != previous.String {
			return empty, ErrIdempotencyConflict
		}
		return rec, nil
	}
	err = resolveOccurrence(ctx, tx, scheduleID, competence, rule, "received", rec.EventID)
	if err != nil {
		return empty, err
	}
	if err = tx.Commit(); err != nil {
		return empty, err
	}
	return rec, nil
}

func checkOccurrence(ctx context.Context, tx *sql.Tx, profile, start, rule string, day int, month string) error {
	m, err := time.Parse("2006-01", month)
	if err != nil || month < start[:7] || rule == "once" && month != start[:7] {
		return income.ErrInvalidInput
	}
	due := max(start, scheduleDueDateForMonth(m.Year(), m.Month(), rule, day))
	return movementDate(ctx, tx, profile, due)
}

func resolveOccurrence(ctx context.Context, tx *sql.Tx, id, month, rule, status string, event any) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO income_schedule_events(schedule_id,competence,status,receipt_event_id,resolved_at) VALUES(?,?,?,?,?)`, id, month, status, event, time.Now().UTC().Format(time.RFC3339Nano))
	if err == nil && rule == "once" {
		_, err = tx.ExecContext(ctx, "UPDATE income_schedules SET active=0 WHERE id=?", id)
	}
	return err
}

func (r *IncomeScheduleRepository) Skip(
	ctx context.Context,
	token, profileID, scheduleID, competence string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := authorize(ctx, tx, token, profileID, identity.Delete); err != nil {
		return err
	}

	var rule, start string
	var day int
	var active bool
	scheduleID = strings.TrimSpace(scheduleID)
	if err = tx.QueryRowContext(ctx, "SELECT rule,start_date,day_of_month,active FROM income_schedules WHERE id=? AND profile_id=?", scheduleID, profileID).Scan(&rule, &start, &day, &active); err != nil {
		return err
	}
	if err = checkOccurrence(ctx, tx, profileID, start, rule, day, competence); err != nil {
		return err
	}
	var status string
	err = tx.QueryRowContext(ctx, "SELECT status FROM income_schedule_events WHERE schedule_id=? AND competence=?", scheduleID, competence).Scan(&status)
	if err == nil && status == "skipped" {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !active || status != "" {
		return ErrIdempotencyConflict
	}
	if err = resolveOccurrence(ctx, tx, scheduleID, competence, rule, "skipped", nil); err != nil {
		return err
	}
	return tx.Commit()
}
