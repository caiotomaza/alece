package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"alece/internal/expenses"
	"alece/internal/identity"
)

var ErrRecurrenceHistory = errors.New(
	"recurrence change would invalidate generated occurrences",
)

type RecurrencesRepository struct {
	db *sql.DB
}

func NewRecurrencesRepository(
	db *sql.DB,
) *RecurrencesRepository {
	return &RecurrencesRepository{db: db}
}

func recurrenceEnd(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func validateRecurrenceReference(
	ctx context.Context,
	tx *sql.Tx,
	recurrence expenses.Recurrence,
) error {
	switch recurrence.Method {
	case expenses.MethodUndefined:
		return nil

	case expenses.MethodAccount:
		var count int

		err := tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM financial_accounts f
            JOIN ledger_accounts a
              ON a.profile_id = f.profile_id
             AND a.id = f.account_id
            WHERE f.profile_id = ?
              AND f.account_id = ?
              AND a.currency = ?
              AND a.archived_at IS NULL
        `,
			recurrence.ProfileID,
			recurrence.PaymentReference,
			recurrence.Currency,
		).Scan(&count)

		if err != nil {
			return err
		}

		if count != 1 {
			return expenses.ErrAccountUnavailable
		}

		return nil

	case expenses.MethodCard:
		card, _, err := readCard(
			ctx, tx, recurrence.ProfileID,
			recurrence.PaymentReference,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return expenses.ErrInvalidRecurrence
		}
		if err != nil {
			return err
		}
		if card.Archived || card.Currency != recurrence.Currency {
			return expenses.ErrInvalidRecurrence
		}
		return card.Validate()

	default:
		return expenses.ErrInvalidRecurrence
	}
}

func insertRecurrence(
	ctx context.Context,
	tx *sql.Tx,
	actor string,
	recurrence expenses.Recurrence,
) error {
	if err := recurrence.Validate(); err != nil {
		return err
	}

	if err := validateRecurrenceReference(
		ctx, tx, recurrence,
	); err != nil {
		return err
	}

	_, err := tx.ExecContext(ctx, `
        INSERT INTO recurrence_versions (
            profile_id, recurrence_id,
            valid_from, valid_until,
            name, purpose, amount_cents,
            due_day, currency, payment_method,
            payment_reference, created_by, created_at
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
    `,
		recurrence.ProfileID,
		recurrence.ID,
		recurrence.ValidFrom,
		recurrenceEnd(recurrence.ValidUntil),
		recurrence.Name,
		recurrence.Purpose,
		recurrence.Amount,
		recurrence.Day,
		recurrence.Currency,
		recurrence.Method,
		recurrence.PaymentReference,
		actor,
		financialNow(),
	)

	return err
}

func (r *RecurrencesRepository) Create(
	ctx context.Context,
	token, profileID string,
	recurrence expenses.Recurrence,
) (expenses.Recurrence, error) {
	var empty expenses.Recurrence

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	recurrence.ID = id
	recurrence.ProfileID = profileID
	recurrence.Name = strings.TrimSpace(recurrence.Name)
	recurrence.Purpose = strings.TrimSpace(recurrence.Purpose)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}

	if err := authorize(
		ctx, tx, token, profileID, identity.Edit,
	); err != nil {
		return empty, err
	}

	if err := insertRecurrence(
		ctx, tx, actor.ID, recurrence,
	); err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return recurrence, nil
}

func readRecurrences(
	ctx context.Context,
	tx *sql.Tx,
	profileID string,
) ([]expenses.Recurrence, error) {
	rows, err := tx.QueryContext(ctx, `
        SELECT recurrence_id, profile_id,
               name, purpose, amount_cents,
               due_day, currency, valid_from,
               COALESCE(valid_until, ''),
               payment_method, payment_reference
        FROM recurrence_versions
        WHERE profile_id = ?
        ORDER BY recurrence_id, valid_from
    `, profileID)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]expenses.Recurrence, 0)

	for rows.Next() {
		var item expenses.Recurrence

		if err := rows.Scan(
			&item.ID,
			&item.ProfileID,
			&item.Name,
			&item.Purpose,
			&item.Amount,
			&item.Day,
			&item.Currency,
			&item.ValidFrom,
			&item.ValidUntil,
			&item.Method,
			&item.PaymentReference,
		); err != nil {
			return nil, err
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func (r *RecurrencesRepository) List(
	ctx context.Context,
	token, profileID string,
) ([]expenses.Recurrence, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := authorize(
		ctx, tx, token, profileID, identity.View,
	); err != nil {
		return nil, err
	}

	result, err := readRecurrences(ctx, tx, profileID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}

func (r *RecurrencesRepository) Revise(
	ctx context.Context,
	token, profileID, recurrenceID string,
	next expenses.Recurrence,
) error {
	next.ID = recurrenceID
	next.ProfileID = profileID
	next.Name = strings.TrimSpace(next.Name)
	next.Purpose = strings.TrimSpace(next.Purpose)

	if err := next.Validate(); err != nil {
		return err
	}

	month, err := time.Parse("2006-01", next.ValidFrom)
	if err != nil {
		return expenses.ErrInvalidRecurrence
	}

	previousEnd := month.AddDate(0, -1, 0).
		Format("2006-01")

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return err
	}

	if err := authorize(
		ctx, tx, token, profileID, identity.Edit,
	); err != nil {
		return err
	}

	var previousFrom string
	var previousUntil sql.NullString

	err = tx.QueryRowContext(ctx, `
        SELECT valid_from, valid_until
        FROM recurrence_versions
        WHERE profile_id = ?
          AND recurrence_id = ?
        ORDER BY valid_from DESC
        LIMIT 1
    `, profileID, recurrenceID).
		Scan(&previousFrom, &previousUntil)

	if err != nil {
		return err
	}

	if next.ValidFrom <= previousFrom {
		return expenses.ErrRecurrenceOverlap
	}

	if !previousUntil.Valid ||
		previousUntil.String >= next.ValidFrom {

		var count int

		err = tx.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM recurrence_occurrences
            WHERE profile_id = ?
              AND recurrence_id = ?
              AND competence >= ?
        `,
			profileID,
			recurrenceID,
			next.ValidFrom,
		).Scan(&count)

		if err != nil {
			return err
		}

		if count != 0 {
			return ErrRecurrenceHistory
		}

		result, err := tx.ExecContext(ctx, `
            UPDATE recurrence_versions
            SET valid_until = ?
            WHERE profile_id = ?
              AND recurrence_id = ?
              AND valid_from = ?
        `,
			previousEnd,
			profileID,
			recurrenceID,
			previousFrom,
		)

		if err != nil {
			return err
		}

		if err := requireChanged(result); err != nil {
			return err
		}
	}

	if err := insertRecurrence(
		ctx, tx, actor.ID, next,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *RecurrencesRepository) End(
	ctx context.Context,
	token, profileID, recurrenceID, lastMonth string,
) error {
	month, err := time.Parse("2006-01", lastMonth)

	if err != nil || month.Format("2006-01") != lastMonth {
		return expenses.ErrInvalidRecurrence
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := authorize(
		ctx, tx, token, profileID, identity.Edit,
	); err != nil {
		return err
	}

	var from string
	var until sql.NullString

	err = tx.QueryRowContext(ctx, `
        SELECT valid_from, valid_until
        FROM recurrence_versions
        WHERE profile_id = ?
          AND recurrence_id = ?
        ORDER BY valid_from DESC
        LIMIT 1
    `, profileID, recurrenceID).Scan(&from, &until)

	if err != nil {
		return err
	}

	if lastMonth < from {
		return expenses.ErrInvalidRecurrence
	}

	if until.Valid {
		if lastMonth == until.String {
			return tx.Commit()
		}

		if lastMonth > until.String {
			return expenses.ErrInvalidRecurrence
		}
	}

	var count int

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM recurrence_occurrences
        WHERE profile_id = ?
          AND recurrence_id = ?
          AND competence > ?
    `, profileID, recurrenceID, lastMonth).Scan(&count)

	if err != nil {
		return err
	}

	if count != 0 {
		return ErrRecurrenceHistory
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE recurrence_versions
        SET valid_until = ?
        WHERE profile_id = ?
          AND recurrence_id = ?
          AND valid_from = ?
    `, lastMonth, profileID, recurrenceID, from)

	if err != nil {
		return err
	}

	if err := requireChanged(result); err != nil {
		return err
	}

	return tx.Commit()
}

type GenerationResult struct {
	Created     int                   `json:"created"`
	Existing    int                   `json:"existing"`
	Occurrences []expenses.Occurrence `json:"occurrences"`
}

func (r *RecurrencesRepository) Generate(
	ctx context.Context,
	token, profileID, competence string,
) (GenerationResult, error) {
	var empty GenerationResult

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}

	if err := authorize(
		ctx, tx, token, profileID, identity.Edit,
	); err != nil {
		return empty, err
	}

	versions, err := readRecurrences(ctx, tx, profileID)
	if err != nil {
		return empty, err
	}

	occurrences, err := expenses.GenerateOccurrences(
		versions, competence,
	)

	if err != nil {
		return empty, err
	}

	result := GenerationResult{
		Occurrences: occurrences,
	}

	for _, occurrence := range occurrences {
		var existingID string

		err := tx.QueryRowContext(ctx, `
            SELECT expense_id
            FROM recurrence_occurrences
            WHERE profile_id = ?
              AND recurrence_id = ?
              AND competence = ?
        `,
			profileID,
			occurrence.RecurrenceID,
			competence,
		).Scan(&existingID)

		if err == nil {
			if existingID != occurrence.ID {
				return empty, ErrRecurrenceHistory
			}

			result.Existing++
			continue
		}

		if !errors.Is(err, sql.ErrNoRows) {
			return empty, err
		}

		expense, err := occurrence.Expense()
		if err != nil {
			return empty, err
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO expenses (
                profile_id, id, name, kind,
                amount_cents, expense_date,
                competence, currency,
                created_by, created_at
            ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
        `,
			expense.ProfileID,
			expense.ID,
			expense.Name,
			expense.Kind,
			expense.Amount,
			expense.Date,
			expense.Competence,
			expense.Currency,
			actor.ID,
			financialNow(),
		)

		if err != nil {
			return empty, err
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO recurrence_occurrences (
                profile_id, recurrence_id,
                competence, version_from,
                expense_id, generated_by, generated_at
            ) VALUES (?, ?, ?, ?, ?, ?, ?)
        `,
			profileID,
			occurrence.RecurrenceID,
			competence,
			occurrence.VersionFrom,
			occurrence.ID,
			actor.ID,
			financialNow(),
		)

		if err != nil {
			return empty, err
		}

		result.Created++
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return result, nil
}
