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

func TestMovementPersistence(t *testing.T) {
	ctx := context.Background()

	db, err := Open(ctx, filepath.Join(t.TempDir(), "movements.db"))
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
		accounts.ProfileInput{Name: "Personal", Timezone: "UTC"})

	if err != nil {
		t.Fatal(err)
	}

	zero := ledger.Cents(0)

	create := func(name string, opening *ledger.Cents) accounts.Account {
		t.Helper()

		account, err := repository.CreateAccount(ctx, token, profile.ID,
			accounts.AccountInput{
				Name:           name,
				Owner:          "Administrator",
				Kind:           accounts.Cash,
				Currency:       "BRL",
				ReferenceDate:  "2026-01-01",
				OpeningBalance: opening,
			})

		if err != nil {
			t.Fatal(err)
		}

		return account
	}

	bank := create("Main", &zero)
	wallet := create("Wallet", &zero)
	unknown := create("Unknown", nil)

	movements := NewMovementsRepository(db)

	receipt := income.Receipt{
		Source:         "Salary",
		AccountID:      bank.ID,
		Competence:     "2026-01",
		EffectiveDate:  "2026-02-01",
		Amount:         100000,
		IdempotencyKey: "income-1",
	}

	first, err := movements.RecordIncome(ctx, token, profile.ID, receipt)
	if err != nil {
		t.Fatal(err)
	}

	retry, err := movements.RecordIncome(ctx, token, profile.ID, receipt)
	if err != nil || retry != first {
		t.Fatalf("income retry: %+v %v", retry, err)
	}

	conflict := receipt
	conflict.Competence = "2026-02"

	if _, err := movements.RecordIncome(ctx, token, profile.ID, conflict); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected income conflict, got %v", err)
	}

	transfer := accounts.Transfer{
		FromAccountID:  bank.ID,
		ToAccountID:    wallet.ID,
		Amount:         40000,
		EffectiveDate:  "2026-02-02",
		IdempotencyKey: "transfer-1",
	}

	moved, err := movements.Transfer(ctx, token, profile.ID, transfer)
	if err != nil {
		t.Fatal(err)
	}

	retry, err = movements.Transfer(ctx, token, profile.ID, transfer)
	if err != nil || retry != moved {
		t.Fatalf("transfer retry: %+v %v", retry, err)
	}

	invalid := transfer
	invalid.Amount = 70000
	invalid.IdempotencyKey = "transfer-2"

	if _, err := movements.Transfer(ctx, token, profile.ID, invalid); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("expected insufficient funds, got %v", err)
	}

	invalid = transfer
	invalid.FromAccountID = unknown.ID
	invalid.IdempotencyKey = "transfer-3"

	if _, err := movements.Transfer(ctx, token, profile.ID, invalid); !errors.Is(err, ErrUnknownFunds) {
		t.Fatalf("expected unknown funds, got %v", err)
	}

	invalid = transfer
	invalid.Amount = 70000
	invalid.EffectiveDate = "2026-02-01"
	invalid.IdempotencyKey = "transfer-retroactive"

	if _, err := movements.Transfer(ctx, token, profile.ID, invalid); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("expected retroactive rejection, got %v", err)
	}

	invalid = transfer
	invalid.Amount = 1
	invalid.IdempotencyKey = "transfer-1"

	if _, err := movements.Transfer(ctx, token, profile.ID, invalid); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected transfer conflict, got %v", err)
	}

	if _, err := movements.RecordIncome(ctx, "invalid-token", profile.ID, receipt); err == nil {
		t.Fatal("unauthenticated income accepted")
	}

	book := NewLedgerRepository(db)

	for accountID, expected := range map[string]ledger.Cents{
		bank.ID:             60000,
		wallet.ID:           40000,
		incomeLedgerAccount: 100000,
	} {
		actual, err := book.Balance(ctx, profile.ID, accountID)
		if err != nil || actual != expected {
			t.Fatalf("balance %s: %v, %v", accountID, actual, err)
		}
	}

	var count int
	if err := db.QueryRowContext(ctx,
		"SELECT count(*) FROM income_receipts").Scan(&count); err != nil || count != 1 {
		t.Fatalf("income count: %d, %v", count, err)
	}

	if err := db.QueryRowContext(ctx,
		"SELECT count(*) FROM account_transfers").Scan(&count); err != nil || count != 1 {
		t.Fatalf("transfer count: %d, %v", count, err)
	}

	if _, err := db.ExecContext(ctx,
		"UPDATE income_receipts SET source='Changed'"); err == nil {
		t.Fatal("income history was modified")
	}

	if _, err := db.ExecContext(ctx,
		"DELETE FROM account_transfers"); err == nil {
		t.Fatal("transfer history was deleted")
	}
}
