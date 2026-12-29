package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func TestExpenseReversalAndTemporalIntegrity(t *testing.T) {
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

	if _, err := identities.Bootstrap(ctx, registration); err != nil {
		t.Fatal(err)
	}

	token, err := identities.Login(
		ctx, registration.Username, registration.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	accountRepo := NewAccountsRepository(db)
	expenseRepo := NewExpensesRepository(db)
	movements := NewMovementsRepository(db)
	ledgerRepo := NewLedgerRepository(db)

	profile, err := accountRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Test profile",
			Timezone: "UTC",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	reference := now.AddDate(0, 0, -2).Format("2006-01-02")

	createAccount := func(name string, amount ledger.Cents) accounts.Account {
		t.Helper()

		a, err := accountRepo.CreateAccount(
			ctx, token, profile.ID, accounts.AccountInput{
				Name:           name,
				Kind:           accounts.Cash,
				Owner:          "Test",
				Currency:       "BRL",
				OpeningBalance: &amount,
				ReferenceDate:  reference,
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}

	bank := createAccount("Bank", 10000)
	wallet := createAccount("Wallet", 8000)

	createExpense := func(name string, amount ledger.Cents) expenses.Expense {
		t.Helper()

		e, err := expenseRepo.CreateExpense(
			ctx, token, profile.ID, expenses.Expense{
				Name:       name,
				Kind:       expenses.Unexpected,
				Amount:     amount,
				Date:       today,
				Competence: now.Format("2006-01"),
				Currency:   "BRL",
			},
		)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}

	assertBalance := func(accountID string, expected ledger.Cents) {
		t.Helper()

		balance, err := ledgerRepo.Balance(
			ctx, profile.ID, accountID,
		)
		if err != nil || balance != expected {
			t.Fatalf("balance=%v expected=%v err=%v",
				balance, expected, err)
		}
	}

	assertPosition := func(
		expenseID string,
		expected expenses.Status,
		amount ledger.Cents,
	) {
		t.Helper()

		position, err := expenseRepo.Position(
			ctx, token, profile.ID, expenseID,
		)
		if err != nil ||
			position.Status != expected ||
			position.Settled != amount {
			t.Fatalf("position=%+v err=%v", position, err)
		}
	}

	first := createExpense("Split expense", 12000)

	request := expenses.PaymentRequest{
		IdempotencyKey: "split-payment",
		Date:           tomorrow,
		Mode:           expenses.FullPayment,
		Sources: []expenses.Funding{
			{AccountID: bank.ID, Amount: 7000},
			{AccountID: wallet.ID, Amount: 5000},
		},
	}

	if _, err := expenseRepo.Settle(
		ctx, token, profile.ID, first.ID, request,
	); !errors.Is(err, ErrMovementDate) {
		t.Fatalf("future payment: %v", err)
	}

	assertBalance(bank.ID, 10000)
	assertBalance(wallet.ID, 8000)
	assertPosition(first.ID, expenses.Pending, 0)

	request.Date = today

	receipt, err := expenseRepo.Settle(
		ctx, token, profile.ID, first.ID, request,
	)
	if err != nil {
		t.Fatal(err)
	}

	assertBalance(bank.ID, 3000)
	assertBalance(wallet.ID, 3000)
	assertPosition(first.ID, expenses.Paid, 12000)

	second := createExpense("Retroactive expense", 4000)

	retroactive := expenses.PaymentRequest{
		IdempotencyKey: "retroactive-payment",
		Date:           yesterday,
		Mode:           expenses.FullPayment,
		Sources: []expenses.Funding{
			{AccountID: bank.ID, Amount: 4000},
		},
	}

	if _, err := expenseRepo.Settle(
		ctx, token, profile.ID, second.ID, retroactive,
	); !errors.Is(err, expenses.ErrInsufficientBalance) {
		t.Fatalf("retroactive payment: %v", err)
	}

	assertPosition(second.ID, expenses.Pending, 0)
	assertBalance(bank.ID, 3000)

	if _, err := movements.ReverseMovement(
		ctx, "invalid-token", profile.ID,
		receipt.EventID, "expense-reversal", today,
	); err == nil {
		t.Fatal("unauthorized reversal accepted")
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID,
		receipt.EventID, "expense-reversal", yesterday,
	); err == nil {
		t.Fatal("reversal before payment accepted")
	}

	reversal, err := movements.ReverseMovement(
		ctx, token, profile.ID,
		receipt.EventID, "expense-reversal", today,
	)
	if err != nil {
		t.Fatal(err)
	}

	if reversal.Amount != 12000 {
		t.Fatalf("invalid reversal: %+v", reversal)
	}

	assertBalance(bank.ID, 10000)
	assertBalance(wallet.ID, 8000)
	assertPosition(first.ID, expenses.Pending, 0)

	retry, err := movements.ReverseMovement(
		ctx, token, profile.ID,
		receipt.EventID, "expense-reversal", today,
	)
	if err != nil || retry.EventID != reversal.EventID {
		t.Fatalf("reversal retry: %+v %v", retry, err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID,
		receipt.EventID, "duplicate-reversal", today,
	); err == nil {
		t.Fatal("duplicate reversal accepted")
	}

	assertBalance(bank.ID, 10000)
	assertBalance(wallet.ID, 8000)

	request.IdempotencyKey = "new-payment"

	if _, err := expenseRepo.Settle(
		ctx, token, profile.ID, first.ID, request,
	); err != nil {
		t.Fatal(err)
	}

	assertPosition(first.ID, expenses.Paid, 12000)
	assertBalance(bank.ID, 3000)
	assertBalance(wallet.ID, 3000)

	var count int

	if err := db.QueryRowContext(ctx, `
        SELECT count(*) FROM expense_payments
        WHERE profile_id=? AND expense_id=?
    `, profile.ID, first.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Fatalf("payment history lost: %d", count)
	}
}
