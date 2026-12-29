package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

const (
	expenseLedgerAccount         = "system:expenses:BRL"
	externalPaymentLedgerAccount = "system:external-payment:BRL"
)

type ExpensesRepository struct {
	db *sql.DB
}

func NewExpensesRepository(db *sql.DB) *ExpensesRepository {
	return &ExpensesRepository{db: db}
}

func (r *ExpensesRepository) CreateExpense(
	ctx context.Context,
	token, profileID string,
	input expenses.Expense,
) (expenses.Expense, error) {
	var empty expenses.Expense

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	input.ID = id
	input.ProfileID = profileID
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)

	if err := input.Validate(); err != nil {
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

	if err := authorize(ctx, tx, token,
		profileID, identity.Edit); err != nil {
		return empty, err
	}

	var series any
	if input.OneOff {
		if strings.TrimSpace(input.Frequency) == "" {
			input.Frequency = "Única"
		} else {
			input.Frequency = strings.TrimSpace(input.Frequency)
		}
	} else if input.Kind == expenses.Predictable && input.Category != "" {
		series = id
		if strings.TrimSpace(input.Frequency) == "" {
			input.Frequency = "Mensal"
		} else {
			input.Frequency = strings.TrimSpace(input.Frequency)
		}
	}
	if input.Kind == expenses.Unexpected {
		input.Frequency = "Única"
		input.Category = ""
	}
	if len(input.Frequency) > 32 || len(input.Installment) > 16 {
		return empty, expenses.ErrInvalidExpense
	}
	if input.FundingID != "" {
		var exists bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM financial_accounts f JOIN ledger_accounts a ON a.profile_id=f.profile_id AND a.id=f.account_id WHERE f.profile_id=? AND f.account_id=? AND a.archived_at IS NULL)`, profileID, input.FundingID).Scan(&exists)
		if err != nil {
			return empty, err
		}
		if !exists {
			return empty, expenses.ErrAccountUnavailable
		}
	}
	_, err = tx.ExecContext(ctx, `
        INSERT INTO expenses(
            profile_id,id,name,description,kind,amount_cents,
            expense_date,competence,currency,
            created_by,created_at,category,funding_id,frequency,installment,series
        ) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
    `, profileID, id, input.Name, input.Description, input.Kind,
		int64(input.Amount), input.Date,
		input.Competence, input.Currency,
		actor.ID, financialNow(), input.Category, input.FundingID, input.Frequency, input.Installment, series)

	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return input, nil
}

func readExpense(
	ctx context.Context,
	tx *sql.Tx,
	profileID, expenseID string,
) (expenses.Expense, error) {
	var e expenses.Expense

	err := tx.QueryRowContext(ctx, `
        SELECT id,profile_id,name,coalesce(description,''),kind,amount_cents,
               expense_date,competence,currency,category,funding_id,frequency,installment
        FROM expenses
        WHERE profile_id=? AND id=?
    `, profileID, expenseID).Scan(
		&e.ID, &e.ProfileID, &e.Name, &e.Description, &e.Kind,
		&e.Amount, &e.Date, &e.Competence, &e.Currency, &e.Category, &e.FundingID, &e.Frequency, &e.Installment,
	)

	return e, err
}

func settledExpenseAmount(
	ctx context.Context,
	tx *sql.Tx,
	profileID, expenseID string,
) (ledger.Cents, error) {
	rows, err := tx.QueryContext(ctx, `
        SELECT p.amount_cents
        FROM expense_payments p
        JOIN ledger_events e
          ON e.profile_id=p.profile_id
         AND e.id=p.event_id
        WHERE p.profile_id=?
          AND p.expense_id=?
          AND e.sealed=1
          AND NOT EXISTS (
              SELECT 1 FROM ledger_events rev
              WHERE rev.profile_id=e.profile_id
                AND rev.reversal_of=e.id
                AND rev.sealed=1
          )
    `, profileID, expenseID)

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

func readExpensePayments(
	ctx context.Context,
	tx *sql.Tx,
	profileID, expenseID string,
) ([]expenses.PaymentRecord, error) {
	rows, err := tx.QueryContext(ctx, `
        SELECT p.event_id,
               e.effective_date,
               COALESCE(p.description, ''),
               COALESCE(
                   NULLIF(p.account_name, ''),
                   (
                       SELECT a.name
                       FROM ledger_postings lp
                       JOIN ledger_accounts a
                         ON a.profile_id = lp.profile_id
                        AND a.id = lp.account_id
                       WHERE lp.profile_id = p.profile_id
                         AND lp.event_id = p.event_id
                         AND lp.side = 'credit'
                       LIMIT 1
                   ),
                   ''
               ) AS account_name,
               p.amount_cents
        FROM expense_payments p
        JOIN ledger_events e
          ON e.profile_id = p.profile_id
         AND e.id = p.event_id
        WHERE p.profile_id = ?
          AND p.expense_id = ?
          AND e.sealed = 1
          AND NOT EXISTS (
              SELECT 1 FROM ledger_events rev
              WHERE rev.profile_id = e.profile_id
                AND rev.reversal_of = e.id
                AND rev.sealed = 1
          )
        ORDER BY e.effective_date DESC, p.event_id DESC
    `, profileID, expenseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []expenses.PaymentRecord
	for rows.Next() {
		var rec expenses.PaymentRecord
		if err := rows.Scan(&rec.EventID, &rec.Date, &rec.Description, &rec.Account, &rec.Amount); err != nil {
			return nil, err
		}
		list = append(list, rec)
	}
	return list, rows.Err()
}

func (r *ExpensesRepository) Position(
	ctx context.Context,
	token, profileID, expenseID string,
) (expenses.Position, error) {
	var empty expenses.Position

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	if err := authorize(ctx, tx, token,
		profileID, identity.View); err != nil {
		return empty, err
	}

	e, err := readExpense(ctx, tx, profileID, expenseID)
	if err != nil {
		return empty, err
	}

	total, err := settledExpenseAmount(
		ctx, tx, profileID, expenseID,
	)
	if err != nil {
		return empty, err
	}

	result, err := e.Position(total)
	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return result, nil
}

func expenseRequestHash(
	expenseID string,
	request expenses.PaymentRequest,
) (string, error) {
	request.ID = ""

	data, err := json.Marshal(struct {
		ExpenseID string
		Request   expenses.PaymentRequest
	}{expenseID, request})

	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

type ExpensePaymentReceipt struct {
	EventID   string            `json:"event_id"`
	ExpenseID string            `json:"expense_id"`
	Amount    ledger.Cents      `json:"amount_cents"`
	Before    expenses.Position `json:"before"`
	After     expenses.Position `json:"after"`
}

func paymentReceipt(
	e expenses.Expense,
	eventID string,
	before, amount ledger.Cents,
) (ExpensePaymentReceipt, error) {
	var result ExpensePaymentReceipt

	initial, err := e.Position(before)
	if err != nil {
		return result, err
	}

	total, err := before.Add(amount)
	if err != nil {
		return result, err
	}

	final, err := e.Position(total)
	if err != nil {
		return result, err
	}

	return ExpensePaymentReceipt{
		EventID:   eventID,
		ExpenseID: e.ID,
		Amount:    amount,
		Before:    initial,
		After:     final,
	}, nil
}

func (r *ExpensesRepository) Settle(
	ctx context.Context,
	token, profileID, expenseID string,
	request expenses.PaymentRequest,
) (ExpensePaymentReceipt, error) {
	receipt, err := r.SettleGroup(ctx, token, profileID, []PaymentItem{{ID: expenseID, Payment: request}})
	if err != nil {
		return ExpensePaymentReceipt{}, err
	}
	return receipt[0], nil
}

type PaymentItem struct {
	ID      string
	Payment expenses.PaymentRequest
}

func (r *ExpensesRepository) SettleGroup(ctx context.Context, token, profileID string, items []PaymentItem) ([]ExpensePaymentReceipt, error) {
	if len(items) < 1 || len(items) > 100 {
		return nil, expenses.ErrInvalidPayment
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	receipts := make([]ExpensePaymentReceipt, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		if seen[item.ID] {
			return nil, expenses.ErrInvalidPayment
		}
		seen[item.ID] = true
		receipt, err := settleTx(ctx, tx, token, profileID, item.ID, item.Payment)
		if err != nil {
			return nil, err
		}
		receipts = append(receipts, receipt)
	}
	return receipts, tx.Commit()
}
func settleTx(ctx context.Context, tx *sql.Tx, token, profileID, expenseID string, request expenses.PaymentRequest) (ExpensePaymentReceipt, error) {
	var empty ExpensePaymentReceipt
	if strings.TrimSpace(request.IdempotencyKey) == "" ||
		len(request.IdempotencyKey) > 256 ||
		!validFinancialDate(request.Date) {
		return empty, expenses.ErrInvalidPayment
	}

	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}

	if err := authorize(ctx, tx, token,
		profileID, identity.Edit); err != nil {
		return empty, err
	}

	request.AuthorID = actor.ID

	e, err := readExpense(ctx, tx, profileID, expenseID)
	if err != nil {
		return empty, err
	}

	if err := guardRecurrenceSettlement(
		ctx, tx, profileID, expenseID,
	); err != nil {
		return empty, err
	}

	request.AuthorID = actor.ID
	hash, err := expenseRequestHash(expenseID, request)
	if err != nil {
		return empty, err
	}

	// Resolve retries before checking current balances.
	var previousID, previousHash string
	var previousAmount, previousBefore ledger.Cents

	err = tx.QueryRowContext(ctx, `
        SELECT event_id,request_hash,
               amount_cents,settled_before_cents
        FROM expense_payments
        WHERE profile_id=? AND idempotency_key=?
    `, profileID, request.IdempotencyKey).Scan(
		&previousID, &previousHash,
		&previousAmount, &previousBefore,
	)

	if err == nil {
		if previousHash != hash {
			return empty, ErrIdempotencyConflict
		}

		receipt, err := paymentReceipt(
			e, previousID, previousBefore, previousAmount,
		)
		if err != nil {
			return empty, err
		}

		return receipt, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}

	if err := movementDate(ctx, tx, profileID, request.Date); err != nil {
		return empty, err
	}

	already, err := settledExpenseAmount(
		ctx, tx, profileID, expenseID,
	)
	if err != nil {
		return empty, err
	}

	if request.External {
		outstanding, err := e.Amount.Sub(already)
		if err != nil || outstanding <= 0 {
			return empty, expenses.ErrAlreadyPaid
		}
		payAmt := outstanding
		switch request.Mode {
		case "", expenses.FullPayment:
			// Settle remaining outstanding amount.
		case expenses.PartialPayment:
			if len(request.Sources) == 0 {
				return empty, expenses.ErrInvalidPayment
			}
			var partial ledger.Cents
			for _, src := range request.Sources {
				if src.Amount <= 0 {
					return empty, expenses.ErrInvalidPayment
				}
				partial, err = partial.Add(src.Amount)
				if err != nil {
					return empty, err
				}
			}
			if partial <= 0 || partial >= outstanding {
				return empty, expenses.ErrInvalidPayment
			}
			payAmt = partial
		default:
			return empty, expenses.ErrInvalidPayment
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO ledger_accounts(
                id,profile_id,name,currency,kind
            ) VALUES (?,?,'Expenses','BRL','expense')
            ON CONFLICT(profile_id,id) DO NOTHING
        `, expenseLedgerAccount, profileID)
		if err != nil {
			return empty, err
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO ledger_accounts(
                id,profile_id,name,currency,kind
            ) VALUES (?,?,'Fonte externa','BRL','equity')
            ON CONFLICT(profile_id,id) DO NOTHING
        `, externalPaymentLedgerAccount, profileID)
		if err != nil {
			return empty, err
		}

		evID, err := identity.RandomToken()
		if err != nil {
			return empty, err
		}
		originalKey := request.IdempotencyKey
		event := ledger.Event{
			ID:             evID,
			ProfileID:      profileID,
			AuthorID:       actor.ID,
			OriginID:       expenseID,
			IdempotencyKey: "expense-payment:" + originalKey,
			EffectiveDate:  request.Date,
			RecordedAt:     time.Now().UTC(),
			Postings: []ledger.Posting{
				{
					AccountID: expenseLedgerAccount,
					Currency:  e.Currency,
					Side:      ledger.Debit,
					Amount:    payAmt,
				},
				{
					AccountID: externalPaymentLedgerAccount,
					Currency:  e.Currency,
					Side:      ledger.Credit,
					Amount:    payAmt,
				},
			},
		}
		if err := event.Validate(); err != nil {
			return empty, err
		}
		eventID, err := saveLedgerEvent(ctx, tx, event)
		if err != nil {
			return empty, err
		}

		desc := strings.TrimSpace(request.Description)
		if desc == "" {
			desc = "Pagamento externo"
		}
		accName := strings.TrimSpace(request.AccountName)
		if accName == "" {
			accName = "Fonte externa"
		}

		_, err = tx.ExecContext(ctx, `
            INSERT INTO expense_payments(
                profile_id,expense_id,event_id,
                request_hash,idempotency_key,
                amount_cents,settled_before_cents,
                description,account_name
            ) VALUES (?,?,?,?,?,?,?,?,?)
        `, profileID, expenseID, eventID, hash,
			originalKey, int64(payAmt), int64(already),
			desc, accName)
		if err != nil {
			return empty, err
		}

		return paymentReceipt(e, eventID, already, payAmt)
	}

	funding := make(map[string]expenses.FundingAccount)

	for _, source := range request.Sources {
		var account expenses.FundingAccount
		var archived sql.NullString

		err := tx.QueryRowContext(ctx, `
            SELECT l.id,l.profile_id,l.currency,l.archived_at
            FROM financial_accounts f
            JOIN ledger_accounts l
              ON l.profile_id=f.profile_id
             AND l.id=f.account_id
            WHERE f.profile_id=? AND f.account_id=?
        `, profileID, source.AccountID).Scan(
			&account.ID, &account.ProfileID,
			&account.Currency, &archived,
		)

		if errors.Is(err, sql.ErrNoRows) {
			return empty, expenses.ErrAccountUnavailable
		}
		if err != nil {
			return empty, err
		}

		account.Archived = archived.Valid

		balance, err := financialBalanceTx(
			ctx, tx, profileID, account.ID, request.Date,
		)
		if err != nil {
			return empty, err
		}

		account.Balance = balance.Amount
		funding[account.ID] = account
	}

	request.ID, err = identity.RandomToken()
	if err != nil {
		return empty, err
	}

	originalKey := request.IdempotencyKey
	request.IdempotencyKey = "expense-payment:" + originalKey

	result, err := expenses.Settle(
		e, already, expenseLedgerAccount,
		request, funding, time.Now().UTC(),
	)
	if err != nil {
		return empty, err
	}

	for _, source := range request.Sources {
		if err := checkReversalFunds(
			ctx, tx, profileID, source.AccountID,
			request.Date, source.Amount,
		); err != nil {
			switch {
			case errors.Is(err, ErrInsufficientFunds):
				return empty, expenses.ErrInsufficientBalance
			case errors.Is(err, ErrUnknownFunds):
				return empty, expenses.ErrUnknownBalance
			default:
				return empty, err
			}
		}
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id,profile_id,name,currency,kind
        ) VALUES (?,?,'Expenses','BRL','expense')
        ON CONFLICT(profile_id,id) DO NOTHING
    `, expenseLedgerAccount, profileID)

	if err != nil {
		return empty, err
	}

	var kind, currency string

	err = tx.QueryRowContext(ctx, `
        SELECT kind,currency FROM ledger_accounts
        WHERE profile_id=? AND id=?
          AND archived_at IS NULL
    `, profileID, expenseLedgerAccount).Scan(
		&kind, &currency,
	)

	if err != nil {
		return empty, err
	}

	if kind != "expense" || currency != "BRL" {
		return empty, expenses.ErrAccountUnavailable
	}

	eventID, err := saveLedgerEvent(ctx, tx, result.Event)
	if err != nil {
		return empty, err
	}

	amount := result.Event.Postings[0].Amount

	_, err = tx.ExecContext(ctx, `
        INSERT INTO expense_payments(
            profile_id,expense_id,event_id,
            request_hash,idempotency_key,
            amount_cents,settled_before_cents,
            description,account_name
        ) VALUES (?,?,?,?,?,?,?,?,?)
    `, profileID, expenseID, eventID, hash,
		originalKey, int64(amount), int64(already),
		strings.TrimSpace(request.Description), strings.TrimSpace(request.AccountName))

	if err != nil {
		return empty, err
	}

	receipt, err := paymentReceipt(
		e, eventID, already, amount,
	)
	if err != nil {
		return empty, err
	}

	return receipt, nil
}

// SettleHistoricalExpense marks an imported historical expense as paid without
// altering post-opening account balances (using the historical import equity account).
func (r *ExpensesRepository) SettleHistoricalExpense(
	ctx context.Context,
	token, profileID, expenseID string,
	request expenses.PaymentRequest,
) (ExpensePaymentReceipt, error) {
	var empty ExpensePaymentReceipt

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
	if strings.TrimSpace(request.IdempotencyKey) == "" || len(request.Sources) == 0 {
		return empty, expenses.ErrInvalidPayment
	}

	e, err := readExpense(ctx, tx, profileID, expenseID)
	if err != nil {
		return empty, err
	}

	request.AuthorID = actor.ID
	hash, err := expenseRequestHash(expenseID, request)
	if err != nil {
		return empty, err
	}

	var previousID, previousHash string
	var previousAmount, previousBefore ledger.Cents
	err = tx.QueryRowContext(ctx, `
        SELECT event_id,request_hash,amount_cents,settled_before_cents
        FROM expense_payments
        WHERE profile_id=? AND idempotency_key=?
    `, profileID, request.IdempotencyKey).Scan(
		&previousID, &previousHash, &previousAmount, &previousBefore,
	)
	if err == nil {
		if previousHash != hash {
			return empty, ErrIdempotencyConflict
		}
		return paymentReceipt(e, previousID, previousBefore, previousAmount)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return empty, err
	}

	already, err := settledExpenseAmount(ctx, tx, profileID, expenseID)
	if err != nil {
		return empty, err
	}
	outstanding, err := e.Amount.Sub(already)
	if err != nil || outstanding <= 0 {
		return empty, expenses.ErrAlreadyPaid
	}

	var payAmount ledger.Cents
	for _, s := range request.Sources {
		if s.Amount > 0 {
			payAmount, err = payAmount.Add(s.Amount)
			if err != nil {
				return empty, err
			}
		}
	}
	if payAmount <= 0 {
		return empty, expenses.ErrInvalidPayment
	}
	if payAmount > outstanding {
		payAmount = outstanding
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(id,profile_id,name,currency,kind)
        VALUES (?,?,'Expenses','BRL','expense')
        ON CONFLICT(profile_id,id) DO NOTHING
    `, expenseLedgerAccount, profileID)
	if err != nil {
		return empty, err
	}
	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(id,profile_id,name,currency,kind)
        VALUES (?,?,'Historical Import','BRL','equity')
        ON CONFLICT(profile_id,id) DO NOTHING
    `, historicalImportLedgerAccount, profileID)
	if err != nil {
		return empty, err
	}

	evID, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}
	effDate := request.Date
	if len(effDate) != 10 {
		effDate = e.Date
	}

	event := ledger.Event{
		ID:             evID,
		ProfileID:      profileID,
		AuthorID:       actor.ID,
		OriginID:       expenseID,
		IdempotencyKey: "expense-payment:" + request.IdempotencyKey,
		EffectiveDate:  effDate,
		RecordedAt:     time.Now().UTC(),
		Postings: []ledger.Posting{
			{
				AccountID: expenseLedgerAccount,
				Currency:  "BRL",
				Side:      ledger.Debit,
				Amount:    payAmount,
			},
			{
				AccountID: historicalImportLedgerAccount,
				Currency:  "BRL",
				Side:      ledger.Credit,
				Amount:    payAmount,
			},
		},
	}

	eventID, err := saveLedgerEvent(ctx, tx, event)
	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO expense_payments(
            profile_id,expense_id,event_id,
            request_hash,idempotency_key,
            amount_cents,settled_before_cents,
            description,account_name
        ) VALUES (?,?,?,?,?,?,?,?,?)
    `, profileID, expenseID, eventID, hash, request.IdempotencyKey, int64(payAmount), int64(already),
		strings.TrimSpace(request.Description), strings.TrimSpace(request.AccountName))
	if err != nil {
		return empty, err
	}

	receipt, err := paymentReceipt(e, eventID, already, payAmount)
	if err != nil {
		return empty, err
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	return receipt, nil
}
