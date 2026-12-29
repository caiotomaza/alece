package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

var ErrCardRecurrenceSettlement = errors.New(
	"card recurrence must be settled through its invoice",
)

func guardRecurrenceSettlement(
	ctx context.Context,
	tx *sql.Tx,
	profileID, expenseID string,
) error {
	var blocked bool

	err := tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM recurrence_occurrences o
            JOIN recurrence_versions v
              ON v.profile_id = o.profile_id
             AND v.recurrence_id = o.recurrence_id
             AND v.valid_from = o.version_from
            WHERE o.profile_id = ?
              AND o.expense_id = ?
              AND v.payment_method = 'card'
        )
    `, profileID, expenseID).Scan(&blocked)

	if err != nil {
		return err
	}

	if blocked {
		return ErrCardRecurrenceSettlement
	}

	return nil
}
