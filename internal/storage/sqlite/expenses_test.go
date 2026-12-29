package sqlite

import (
	"context"
	"errors"
	"testing"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func TestExpensePersistence(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	identities, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	registration := identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.test",
		Password:    "synthetic-test-password",
	}

	_, err = identities.Bootstrap(ctx, registration)
	if err != nil {
		t.Fatal(err)
	}

	token, err := identities.Login(
		ctx, registration.Username, registration.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	accountRepo := NewAccountsRepository(db)

	profile, err := accountRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Personal",
			Timezone: "America/Fortaleza",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	date := "2026-12-21"
	bankAmount := ledger.Cents(10000)
	walletAmount := ledger.Cents(8000)

	input := accounts.AccountInput{
		Name:           "Bank",
		Kind:           accounts.Bank,
		Owner:          "Personal",
		Institution:    "Synthetic Bank",
		Currency:       "BRL",
		OpeningBalance: &bankAmount,
		ReferenceDate:  date,
	}

	bank, err := accountRepo.CreateAccount(
		ctx, token, profile.ID, input,
	)
	if err != nil {
		t.Fatal(err)
	}

	input.Name = "Wallet"
	input.Kind = accounts.Cash
	input.Institution = ""
	input.OpeningBalance = &walletAmount

	wallet, err := accountRepo.CreateAccount(
		ctx, token, profile.ID, input,
	)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewExpensesRepository(db)

	expenseInput := expenses.Expense{
		Name:       "Synthetic expense",
		Kind:       expenses.Unexpected,
		Amount:     12000,
		Date:       date,
		Competence: "2026-12",
		Currency:   "BRL",
	}

	e, err := repo.CreateExpense(
		ctx, token, profile.ID, expenseInput,
	)
	if err != nil {
		t.Fatal(err)
	}

	position, err := repo.Position(
		ctx, token, profile.ID, e.ID,
	)
	if err != nil || position.Status != expenses.Pending {
		t.Fatalf("initial position: %+v %v", position, err)
	}

	request := expenses.PaymentRequest{
		IdempotencyKey: "payment-1",
		Date:           date,
		Mode:           expenses.FullPayment,
		Sources: []expenses.Funding{
			{AccountID: bank.ID, Amount: 7000},
			{AccountID: wallet.ID, Amount: 5000},
		},
	}

	if _, err := repo.Settle(
		ctx, "invalid-token", profile.ID, e.ID, request,
	); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("unauthorized settlement: %v", err)
	}

	// Fail after ledger persistence but before payment commit.
	_, err = db.ExecContext(ctx, `
        CREATE TRIGGER test_expense_failure
        BEFORE INSERT ON expense_payments
        BEGIN
            SELECT RAISE(ABORT, 'synthetic failure');
        END;
    `)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Settle(
		ctx, token, profile.ID, e.ID, request,
	); err == nil {
		t.Fatal("simulated failure ignored")
	}

	position, err = repo.Position(
		ctx, token, profile.ID, e.ID,
	)
	if err != nil || position.Settled != 0 {
		t.Fatal("partial payment survived rollback")
	}

	ledgerRepo := NewLedgerRepository(db)

	checkBalance := func(id string, expected ledger.Cents) {
		t.Helper()

		actual, err := ledgerRepo.Balance(
			ctx, profile.ID, id,
		)
		if err != nil || actual != expected {
			t.Fatalf("balance: %v expected %v: %v",
				actual, expected, err)
		}
	}

	checkBalance(bank.ID, 10000)
	checkBalance(wallet.ID, 8000)

	if _, err := db.ExecContext(ctx,
		"DROP TRIGGER test_expense_failure",
	); err != nil {
		t.Fatal(err)
	}

	receipt, err := repo.Settle(
		ctx, token, profile.ID, e.ID, request,
	)
	if err != nil {
		t.Fatal(err)
	}

	if receipt.After.Status != expenses.Paid ||
		receipt.Amount != 12000 {
		t.Fatalf("incorrect receipt: %+v", receipt)
	}

	checkBalance(bank.ID, 3000)
	checkBalance(wallet.ID, 3000)

	retry, err := repo.Settle(
		ctx, token, profile.ID, e.ID, request,
	)
	if err != nil || retry.EventID != receipt.EventID {
		t.Fatalf("idempotency: %+v %v", retry, err)
	}

	checkBalance(bank.ID, 3000)
	checkBalance(wallet.ID, 3000)

	request.Sources[0].Amount = 7001

	if _, err := repo.Settle(
		ctx, token, profile.ID, e.ID, request,
	); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("idempotency conflict: %v", err)
	}

	expenseInput.Amount = 5000

	second, err := repo.CreateExpense(
		ctx, token, profile.ID, expenseInput,
	)
	if err != nil {
		t.Fatal(err)
	}

	request.IdempotencyKey = "payment-2"
	request.Sources = []expenses.Funding{
		{AccountID: bank.ID, Amount: 5000},
	}

	if _, err := repo.Settle(
		ctx, token, profile.ID, second.ID, request,
	); !errors.Is(err, expenses.ErrInsufficientBalance) {
		t.Fatalf("insufficient funds: %v", err)
	}

	request.Mode = expenses.PartialPayment
	request.Sources[0].Amount = 2000

	partial, err := repo.Settle(
		ctx, token, profile.ID, second.ID, request,
	)
	if err != nil ||
		partial.After.Status != expenses.Partial ||
		partial.After.Outstanding != 3000 {
		t.Fatalf("partial: %+v %v", partial, err)
	}

	request.IdempotencyKey = "payment-3"
	request.Mode = expenses.FullPayment
	request.Sources = []expenses.Funding{
		{AccountID: wallet.ID, Amount: 3000},
	}

	final, err := repo.Settle(
		ctx, token, profile.ID, second.ID, request,
	)
	if err != nil || final.After.Status != expenses.Paid {
		t.Fatalf("final settlement: %+v %v", final, err)
	}

	checkBalance(bank.ID, 1000)
	checkBalance(wallet.ID, 0)

	var count int
	err = db.QueryRowContext(ctx, `
        SELECT count(*) FROM expense_payments
    `).Scan(&count)

	if err != nil || count != 3 {
		t.Fatalf("payment count: %d %v", count, err)
	}

	if _, err := db.ExecContext(ctx, `
        DELETE FROM expense_payments
    `); err == nil {
		t.Fatal("payment history deletion accepted")
	}
}
