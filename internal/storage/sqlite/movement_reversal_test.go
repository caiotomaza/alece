package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/income"
	"alece/internal/ledger"
)

func TestMovementReversal(t *testing.T) {
	ctx := context.Background()

	db, err := Open(ctx, filepath.Join(t.TempDir(), "reversal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	users, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	_, err = users.Bootstrap(ctx, identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.com",
		Password:    "test-password",
	})

	if err != nil {
		t.Fatal(err)
	}

	token, err := users.Login(ctx, "admin", "test-password")
	if err != nil {
		t.Fatal(err)
	}

	repository := NewAccountsRepository(db)

	profile, err := repository.CreateProfile(ctx, token,
		accounts.ProfileInput{
			Name:     "Personal",
			Timezone: "UTC",
		})

	if err != nil {
		t.Fatal(err)
	}

	zero := ledger.Cents(0)

	create := func(name string) accounts.Account {
		t.Helper()

		account, err := repository.CreateAccount(ctx, token,
			profile.ID, accounts.AccountInput{
				Name:           name,
				Owner:          "Administrator",
				Kind:           accounts.Cash,
				Currency:       "BRL",
				ReferenceDate:  "2026-01-01",
				OpeningBalance: &zero,
			})

		if err != nil {
			t.Fatal(err)
		}

		return account
	}

	main := create("Main")
	wallet := create("Wallet")

	movements := NewMovementsRepository(db)

	received, err := movements.RecordIncome(ctx, token, profile.ID,
		income.Receipt{
			Source:         "Salary",
			AccountID:      main.ID,
			Competence:     "2026-01",
			EffectiveDate:  "2026-01-10",
			Amount:         100000,
			IdempotencyKey: "income-1",
		})

	if err != nil {
		t.Fatal(err)
	}

	moved, err := movements.Transfer(ctx, token, profile.ID,
		accounts.Transfer{
			FromAccountID:  main.ID,
			ToAccountID:    wallet.ID,
			Amount:         40000,
			EffectiveDate:  "2026-01-11",
			IdempotencyKey: "transfer-1",
		})

	if err != nil {
		t.Fatal(err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, received.EventID,
		"income-reversal", "2026-01-12",
	); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("expected insufficient funds: %v", err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, received.EventID,
		"retroactive-reversal", "2026-01-10",
	); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("expected retroactive rejection: %v", err)
	}

	if _, err := movements.ReverseMovement(
		ctx, "invalid-token", profile.ID, moved.EventID,
		"unauthorized", "2026-01-12",
	); err == nil {
		t.Fatal("unauthenticated reversal accepted")
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, moved.EventID,
		"invalid-date", "2026-01-10",
	); !errors.Is(err, ErrMovementDate) {
		t.Fatalf("expected invalid date: %v", err)
	}

	reversed, err := movements.ReverseMovement(
		ctx, token, profile.ID, moved.EventID,
		"transfer-reversal", "2026-01-12",
	)

	if err != nil {
		t.Fatal(err)
	}

	retry, err := movements.ReverseMovement(
		ctx, token, profile.ID, moved.EventID,
		"transfer-reversal", "2026-01-12",
	)

	if err != nil || retry != reversed {
		t.Fatalf("invalid retry: %+v %v", retry, err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, moved.EventID,
		"transfer-reversal", "2026-01-13",
	); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict: %v", err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, moved.EventID,
		"duplicate-reversal", "2026-01-12",
	); !errors.Is(err, ErrReversalConflict) {
		t.Fatalf("expected duplicate rejection: %v", err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, received.EventID,
		"income-reversal", "2026-01-12",
	); err != nil {
		t.Fatal(err)
	}

	book := NewLedgerRepository(db)

	for _, accountID := range []string{
		main.ID, wallet.ID, incomeLedgerAccount,
	} {
		balance, err := book.Balance(ctx, profile.ID, accountID)

		if err != nil || balance != 0 {
			t.Fatalf("balance %s: %v %v", accountID, balance, err)
		}
	}

	var count int

	err = db.QueryRowContext(ctx, `
        SELECT count(*) FROM ledger_events
        WHERE profile_id=? AND sealed=1
    `, profile.ID).Scan(&count)

	if err != nil || count != 4 {
		t.Fatalf("expected four immutable events: %d %v", count, err)
	}

	err = db.QueryRowContext(ctx, `
        SELECT count(*) FROM ledger_events
        WHERE profile_id=? AND reversal_of IS NOT NULL
    `, profile.ID).Scan(&count)

	if err != nil || count != 2 {
		t.Fatalf("expected two reversals: %d %v", count, err)
	}

	err = db.QueryRowContext(ctx,
		"SELECT count(*) FROM income_receipts").Scan(&count)

	if err != nil || count != 1 {
		t.Fatalf("original income not preserved: %d %v", count, err)
	}

	err = db.QueryRowContext(ctx,
		"SELECT count(*) FROM account_transfers").Scan(&count)

	if err != nil || count != 1 {
		t.Fatalf("original transfer not preserved: %d %v", count, err)
	}
}
