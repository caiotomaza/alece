package sqlite

import (
	"context"
	"database/sql"
	"time"

	"alece/internal/expenses"
	"alece/internal/finance"
	"alece/internal/identity"
	"alece/internal/ledger"
)

type FinanceRepository struct {
	db *sql.DB
}

func NewFinanceRepository(db *sql.DB) *FinanceRepository {
	return &FinanceRepository{db: db}
}

func financeSum(
	ctx context.Context,
	tx *sql.Tx,
	query string,
	args ...any,
) (ledger.Cents, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	var total ledger.Cents

	for rows.Next() {
		var amount ledger.Cents

		if err := rows.Scan(&amount); err != nil {
			return 0, err
		}

		total, err = total.Add(amount)
		if err != nil {
			return 0, err
		}
	}

	return total, rows.Err()
}

func (r *FinanceRepository) MonthlySummary(
	ctx context.Context,
	token, profileID, competence string,
) (finance.MonthlySummary, error) {
	var empty finance.MonthlySummary

	if !expenses.ValidCompetence(competence) {
		return empty, expenses.ErrInvalidExpense
	}

	month, err := time.Parse("2006-01", competence)
	if err != nil {
		return empty, err
	}

	start := month.Format("2006-01-02")
	end := month.AddDate(0, 1, 0).Format("2006-01-02")

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	if err := authorize(
		ctx, tx, token, profileID, identity.View,
	); err != nil {
		return empty, err
	}

	result := finance.MonthlySummary{
		ProfileID:  profileID,
		Competence: competence,
		Currency:   "BRL",
	}

	const directFilter = `
        NOT EXISTS (
            SELECT 1
            FROM recurrence_occurrences o
            JOIN recurrence_versions v
              ON v.profile_id=o.profile_id
             AND v.recurrence_id=o.recurrence_id
             AND v.valid_from=o.version_from
            WHERE o.profile_id=d.profile_id
              AND o.expense_id=d.id
              AND v.payment_method='card'
        )
    `

	const activeEvent = `
        e.sealed=1
        AND NOT EXISTS (
            SELECT 1 FROM ledger_events rev
            WHERE rev.profile_id=e.profile_id
              AND rev.reversal_of=e.id
              AND rev.sealed=1
        )
    `

	queries := []struct {
		target *ledger.Cents
		query  string
		args   []any
	}{
		{
			&result.DirectExpenses,
			`SELECT d.amount_cents FROM expenses d
             WHERE d.profile_id=? AND d.competence=?
               AND NOT (coalesce(d.series, '') = '' AND d.stop_month IS NOT NULL)
               AND ` + directFilter,
			[]any{profileID, competence},
		},
		{
			&result.DirectSettled,
			`SELECT p.amount_cents
             FROM expense_payments p
             JOIN expenses d
               ON d.profile_id=p.profile_id
              AND d.id=p.expense_id
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND e.id=p.event_id
             WHERE d.profile_id=? AND d.competence=?
               AND ` + directFilter + ` AND ` + activeEvent,
			[]any{profileID, competence},
		},
		{
			&result.CardForecast,
			`SELECT d.amount_cents
             FROM expenses d
             JOIN recurrence_occurrences o
               ON o.profile_id=d.profile_id
              AND o.expense_id=d.id
             JOIN recurrence_versions v
               ON v.profile_id=o.profile_id
              AND v.recurrence_id=o.recurrence_id
              AND v.valid_from=o.version_from
             WHERE d.profile_id=? AND d.competence=?
               AND v.payment_method='card'
               AND NOT EXISTS (
                   SELECT 1
                   FROM recurrence_card_links l
                   JOIN card_purchases p
                     ON p.profile_id=l.profile_id
                    AND p.id=l.purchase_id
                   JOIN ledger_events e
                     ON e.profile_id=p.profile_id
                    AND e.id=p.event_id
                   WHERE l.profile_id=o.profile_id
                     AND l.recurrence_id=o.recurrence_id
                     AND l.competence=o.competence
                     AND ` + activeEvent + `
               )`,
			[]any{profileID, competence},
		},
		{
			&result.CardPurchases,
			`SELECT p.amount_cents
             FROM card_purchases p
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND e.id=p.event_id
             WHERE p.profile_id=?
               AND p.purchase_date>=?
               AND p.purchase_date<?
               AND ` + activeEvent,
			[]any{profileID, start, end},
		},
		{
			&result.CardInvoiceAmount,
			`SELECT s.amount_cents
             FROM card_installments s
             JOIN card_invoices i
               ON i.profile_id=s.profile_id
              AND i.id=s.invoice_id
             JOIN card_purchases p
               ON p.profile_id=s.profile_id
              AND p.id=s.purchase_id
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND e.id=p.event_id
             WHERE i.profile_id=? AND i.competence=?
               AND ` + activeEvent,
			[]any{profileID, competence},
		},
		{
			&result.CardInvoicePaid,
			`SELECT p.amount_cents
             FROM card_invoice_payments p
             JOIN card_invoices i
               ON i.profile_id=p.profile_id
              AND i.id=p.invoice_id
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND e.id=p.event_id
             WHERE i.profile_id=? AND i.competence=?
               AND ` + activeEvent,
			[]any{profileID, competence},
		},
		{
			&result.PlannedIncomeReceived,
			`SELECT p.amount_cents
             FROM income_receipts p
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND e.id=p.event_id
             WHERE p.profile_id=? AND p.competence=?
               AND ` + activeEvent,
			[]any{profileID, competence},
		},
	}

	for _, item := range queries {
		value, err := financeSum(
			ctx, tx, item.query, item.args...,
		)
		if err != nil {
			return empty, err
		}
		*item.target = value
	}

	// Cash movements belong to their actual effective month.
	// Reversals contribute negatively in the reversal month.
	// Transfers and opening balances are deliberately excluded.
	cashQueries := []struct {
		target *ledger.Cents
		query  string
	}{
		{
			&result.CashIncome,
			`SELECT CASE WHEN e.reversal_of IS NULL
                         THEN p.amount_cents
                         ELSE -p.amount_cents END
             FROM income_receipts p
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND (e.id=p.event_id OR e.reversal_of=p.event_id)
             WHERE p.profile_id=? AND e.sealed=1
               AND e.effective_date>=? AND e.effective_date<?`,
		},
		{
			&result.CashExpensePayments,
			`SELECT CASE WHEN e.reversal_of IS NULL
                         THEN p.amount_cents
                         ELSE -p.amount_cents END
             FROM expense_payments p
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND (e.id=p.event_id OR e.reversal_of=p.event_id)
             WHERE p.profile_id=? AND e.sealed=1
               AND e.effective_date>=? AND e.effective_date<?
               AND NOT EXISTS (
                   SELECT 1 FROM ledger_postings lp
                   WHERE lp.profile_id=p.profile_id
                     AND lp.event_id=p.event_id
                     AND lp.side='credit'
                     AND lp.account_id='system:external-payment:BRL'
               )`,
		},
		{
			&result.CashInvoicePayments,
			`SELECT CASE WHEN e.reversal_of IS NULL
                         THEN p.amount_cents
                         ELSE -p.amount_cents END
             FROM card_invoice_payments p
             JOIN ledger_events e
               ON e.profile_id=p.profile_id
              AND (e.id=p.event_id OR e.reversal_of=p.event_id)
             WHERE p.profile_id=? AND e.sealed=1
               AND e.effective_date>=? AND e.effective_date<?`,
		},
	}

	for _, item := range cashQueries {
		value, err := financeSum(
			ctx, tx, item.query, profileID, start, end,
		)
		if err != nil {
			return empty, err
		}
		*item.target = value
	}

	result, err = result.Calculate()
	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return result, nil
}
