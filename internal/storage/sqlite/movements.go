package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/income"
	"alece/internal/ledger"
)

const incomeLedgerAccount = "system:income:BRL"
const historicalImportLedgerAccount = "system:historical_import:BRL"

var ErrInsufficientFunds = errors.New("insufficient funds")
var ErrUnknownFunds = errors.New("unknown account balance")
var ErrMovementDate = errors.New("movement date unavailable")

type MovementsRepository struct {
	db *sql.DB
}

func NewMovementsRepository(db *sql.DB) *MovementsRepository {
	return &MovementsRepository{db: db}
}

type MovementReceipt struct {
	EventID string       `json:"event_id"`
	Amount  ledger.Cents `json:"amount_cents"`
}

func movementHash(actor string, input any) (string, error) {
	data, err := json.Marshal(struct {
		Actor string
		Input any
	}{actor, input})

	if err != nil {
		return "", err
	}

	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func movementAccount(
	ctx context.Context,
	tx *sql.Tx,
	profileID, accountID, date string,
) error {
	var currency, kind, reference string
	var archived sql.NullString

	err := tx.QueryRowContext(ctx, `
        SELECT l.currency,l.kind,l.archived_at,f.reference_date
        FROM financial_accounts f
        JOIN ledger_accounts l
          ON l.profile_id=f.profile_id
         AND l.id=f.account_id
        WHERE f.profile_id=? AND f.account_id=?
    `, profileID, accountID).Scan(
		&currency, &kind, &archived, &reference,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccountUnavailable
	}

	if err != nil {
		return err
	}

	if archived.Valid || currency != "BRL" || kind != "asset" {
		return ErrAccountUnavailable
	}

	if date < reference {
		return ErrMovementDate
	}

	return nil
}

func movementDate(
	ctx context.Context,
	tx *sql.Tx,
	profileID, date string,
) error {
	var timezone string

	err := tx.QueryRowContext(ctx, `
        SELECT timezone FROM profiles WHERE id=?
    `, profileID).Scan(&timezone)

	if err != nil {
		return err
	}

	location, err := time.LoadLocation(timezone)
	if err != nil {
		return err
	}

	if date > time.Now().In(location).Format("2006-01-02") {
		return ErrMovementDate
	}

	return nil
}

func movementRetry(
	ctx context.Context,
	tx *sql.Tx,
	query, profileID, key, hash string,
) (MovementReceipt, bool, error) {
	var receipt MovementReceipt
	var previousHash string

	err := tx.QueryRowContext(ctx, query, profileID, key).
		Scan(&receipt.EventID, &receipt.Amount, &previousHash)

	if errors.Is(err, sql.ErrNoRows) {
		return MovementReceipt{}, false, nil
	}

	if err != nil {
		return MovementReceipt{}, false, err
	}

	if previousHash != hash {
		return MovementReceipt{}, false, ErrIdempotencyConflict
	}

	return receipt, true, nil
}

func (r *MovementsRepository) RecordIncome(
	ctx context.Context,
	token, profileID string,
	input income.Receipt,
) (MovementReceipt, error) {
	var empty MovementReceipt

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	rec, err := recordIncomeTx(ctx, tx, token, profileID, input)
	if err != nil {
		return empty, err
	}
	if err = tx.Commit(); err != nil {
		return empty, err
	}
	return rec, nil
}

func recordIncomeTx(ctx context.Context, tx *sql.Tx, token, profileID string, input income.Receipt) (MovementReceipt, error) {
	var empty MovementReceipt
	input, err := input.Normalize()
	if err != nil {
		return empty, err
	}
	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}

	if err := authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}

	hash, err := movementHash(actor.ID, input)
	if err != nil {
		return empty, err
	}

	previous, found, err := movementRetry(ctx, tx, `
        SELECT event_id,amount_cents,request_hash
        FROM income_receipts
        WHERE profile_id=? AND idempotency_key=?
    `, profileID, input.IdempotencyKey, hash)

	if err != nil {
		return empty, err
	}

	if found {

		return previous, nil
	}

	if err := movementDate(ctx, tx, profileID, input.EffectiveDate); err != nil {
		return empty, err
	}

	if err := movementAccount(ctx, tx, profileID,
		input.AccountID, input.EffectiveDate); err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id,profile_id,name,currency,kind
        ) VALUES (?,?,'Income','BRL','income')
        ON CONFLICT(profile_id,id) DO NOTHING
    `, incomeLedgerAccount, profileID)

	if err != nil {
		return empty, err
	}

	var kind, currency string

	err = tx.QueryRowContext(ctx, `
        SELECT kind,currency FROM ledger_accounts
        WHERE profile_id=? AND id=?
          AND archived_at IS NULL
    `, profileID, incomeLedgerAccount).Scan(&kind, &currency)

	if err != nil {
		return empty, err
	}

	if kind != "income" || currency != "BRL" {
		return empty, ErrAccountUnavailable
	}

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	event, err := input.Event(
		id, profileID, actor.ID, id,
		incomeLedgerAccount, time.Now().UTC(),
	)

	if err != nil {
		return empty, err
	}

	eventID, err := saveLedgerEvent(ctx, tx, event)
	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO income_receipts(
            profile_id,event_id,source,competence,
            account_id,amount_cents,idempotency_key,request_hash
        ) VALUES (?,?,?,?,?,?,?,?)
    `, profileID, eventID, input.Source,
		input.Competence, input.AccountID,
		int64(input.Amount), input.IdempotencyKey, hash)

	if err != nil {
		return empty, err
	}

	return MovementReceipt{eventID, input.Amount}, nil
}

// RecordHistoricalIncome records an imported income receipt dated prior to the account's
// opening balance reference_date without altering the account's post-opening ledger balance.
func (r *MovementsRepository) RecordHistoricalIncome(
	ctx context.Context,
	token, profileID string,
	input income.Receipt,
) (MovementReceipt, error) {
	var empty MovementReceipt

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	input, err = input.Normalize()
	if err != nil {
		return empty, err
	}
	actor, err := authenticate(ctx, tx, token)
	if err != nil {
		return empty, err
	}
	if err := authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}

	hash, err := movementHash(actor.ID, input)
	if err != nil {
		return empty, err
	}
	previous, found, err := movementRetry(ctx, tx, `
        SELECT event_id,amount_cents,request_hash
        FROM income_receipts
        WHERE profile_id=? AND idempotency_key=?
    `, profileID, input.IdempotencyKey, hash)
	if err != nil {
		return empty, err
	}
	if found {
		return previous, nil
	}

	if err := movementDate(ctx, tx, profileID, input.EffectiveDate); err != nil {
		return empty, err
	}

	// Verify target financial account exists and is active, allowing dates earlier than reference_date.
	var accCurrency, accKind string
	var accArchived sql.NullString
	err = tx.QueryRowContext(ctx, `
        SELECT l.currency, l.kind, l.archived_at
        FROM financial_accounts f
        JOIN ledger_accounts l
          ON l.profile_id=f.profile_id
         AND l.id=f.account_id
        WHERE f.profile_id=? AND f.account_id=?
    `, profileID, input.AccountID).Scan(&accCurrency, &accKind, &accArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return empty, ErrAccountUnavailable
	}
	if err != nil {
		return empty, err
	}
	if accArchived.Valid || accCurrency != "BRL" || accKind != "asset" {
		return empty, ErrAccountUnavailable
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id,profile_id,name,currency,kind
        ) VALUES (?,?,'Income','BRL','income')
        ON CONFLICT(profile_id,id) DO NOTHING
    `, incomeLedgerAccount, profileID)
	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO ledger_accounts(
            id,profile_id,name,currency,kind
        ) VALUES (?,?,'Historical Import','BRL','equity')
        ON CONFLICT(profile_id,id) DO NOTHING
    `, historicalImportLedgerAccount, profileID)
	if err != nil {
		return empty, err
	}

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	event := ledger.Event{
		ID:             id,
		ProfileID:      profileID,
		AuthorID:       actor.ID,
		OriginID:       id,
		IdempotencyKey: "income:" + input.IdempotencyKey,
		EffectiveDate:  input.EffectiveDate,
		RecordedAt:     time.Now().UTC(),
		Postings: []ledger.Posting{
			{
				AccountID: historicalImportLedgerAccount,
				Currency:  "BRL",
				Side:      ledger.Debit,
				Amount:    input.Amount,
			},
			{
				AccountID: incomeLedgerAccount,
				Currency:  "BRL",
				Side:      ledger.Credit,
				Amount:    input.Amount,
			},
		},
	}

	eventID, err := saveLedgerEvent(ctx, tx, event)
	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO income_receipts(
            profile_id,event_id,source,competence,
            account_id,amount_cents,idempotency_key,request_hash
        ) VALUES (?,?,?,?,?,?,?,?)
    `, profileID, eventID, input.Source,
		input.Competence, input.AccountID,
		int64(input.Amount), input.IdempotencyKey, hash)
	if err != nil {
		return empty, err
	}

	if err = tx.Commit(); err != nil {
		return empty, err
	}
	return MovementReceipt{eventID, input.Amount}, nil
}

func (r *MovementsRepository) Transfer(
	ctx context.Context,
	token, profileID string,
	input accounts.Transfer,
) (MovementReceipt, error) {
	var empty MovementReceipt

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

	if err := authorize(ctx, tx, token, profileID, identity.Edit); err != nil {
		return empty, err
	}

	hash, err := movementHash(actor.ID, input)
	if err != nil {
		return empty, err
	}

	previous, found, err := movementRetry(ctx, tx, `
        SELECT event_id,amount_cents,request_hash
        FROM account_transfers
        WHERE profile_id=? AND idempotency_key=?
    `, profileID, input.IdempotencyKey, hash)

	if err != nil {
		return empty, err
	}

	if found {
		if err := tx.Commit(); err != nil {
			return empty, err
		}
		return previous, nil
	}

	if err := movementDate(ctx, tx, profileID, input.EffectiveDate); err != nil {
		return empty, err
	}

	for _, accountID := range []string{
		input.FromAccountID, input.ToAccountID,
	} {
		if err := movementAccount(ctx, tx, profileID,
			accountID, input.EffectiveDate); err != nil {
			return empty, err
		}
	}

	balance, err := financialBalanceTx(
		ctx, tx, profileID, input.FromAccountID, input.EffectiveDate,
	)

	if err != nil {
		return empty, err
	}

	if balance.Amount == nil {
		return empty, ErrUnknownFunds
	}

	if *balance.Amount < input.Amount {
		return empty, ErrInsufficientFunds
	}

	// A retroactive debit must not invalidate later balances.
	rows, err := tx.QueryContext(ctx, `
        SELECT DISTINCT e.effective_date
        FROM ledger_events e
        JOIN ledger_postings p
          ON p.profile_id=e.profile_id AND p.event_id=e.id
        WHERE e.profile_id=? AND p.account_id=?
          AND e.sealed=1 AND e.effective_date>?
        ORDER BY e.effective_date
    `, profileID, input.FromAccountID, input.EffectiveDate)

	if err != nil {
		return empty, err
	}

	dates := make([]string, 0)

	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			rows.Close()
			return empty, err
		}
		dates = append(dates, date)
	}

	err = rows.Err()
	rows.Close()

	if err != nil {
		return empty, err
	}

	for _, date := range dates {
		later, err := financialBalanceTx(
			ctx, tx, profileID, input.FromAccountID, date,
		)

		if err != nil {
			return empty, err
		}

		if later.Amount == nil {
			return empty, ErrUnknownFunds
		}

		if *later.Amount < input.Amount {
			return empty, ErrInsufficientFunds
		}
	}

	id, err := identity.RandomToken()
	if err != nil {
		return empty, err
	}

	event, err := input.Event(
		id, profileID, actor.ID, id, time.Now().UTC(),
	)

	if err != nil {
		return empty, err
	}

	eventID, err := saveLedgerEvent(ctx, tx, event)
	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO account_transfers(
            profile_id,event_id,from_account_id,to_account_id,
            amount_cents,idempotency_key,request_hash
        ) VALUES (?,?,?,?,?,?,?)
    `, profileID, eventID, input.FromAccountID,
		input.ToAccountID, int64(input.Amount),
		input.IdempotencyKey, hash)

	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return MovementReceipt{eventID, input.Amount}, nil
}
