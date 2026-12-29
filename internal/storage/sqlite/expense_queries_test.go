package sqlite

import (
	"context"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func TestMonthlyExpenseQuery(t *testing.T) {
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

	createProfile := func(name string) accounts.Profile {
		t.Helper()

		profile, err := accountRepo.CreateProfile(
			ctx, token, accounts.ProfileInput{
				Name:     name,
				Timezone: "UTC",
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		return profile
	}

	profile := createProfile("Main")
	foreign := createProfile("Foreign")

	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	month := now.Format("2006-01")
	previous := now.AddDate(0, 0, 1-now.Day()).
		AddDate(0, -1, 0).Format("2006-01")

	opening := ledger.Cents(20000)

	account, err := accountRepo.CreateAccount(
		ctx, token, profile.ID, accounts.AccountInput{
			Name:           "Wallet",
			Kind:           accounts.Cash,
			Owner:          "Test",
			Currency:       "BRL",
			OpeningBalance: &opening,
			ReferenceDate:  today,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	createExpense := func(
		profileID, competence, name string,
		kind expenses.Kind,
		amount ledger.Cents,
	) expenses.Expense {
		t.Helper()

		expense, err := expenseRepo.CreateExpense(
			ctx, token, profileID, expenses.Expense{
				Name:       name,
				Kind:       kind,
				Amount:     amount,
				Date:       today,
				Competence: competence,
				Currency:   "BRL",
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		return expense
	}

	first := createExpense(
		profile.ID, month, "Rent",
		expenses.Predictable, 10000,
	)

	createExpense(
		profile.ID, month, "Repair",
		expenses.Unexpected, 5000,
	)

	createExpense(
		profile.ID, previous, "Previous",
		expenses.Predictable, 9000,
	)

	createExpense(
		foreign.ID, month, "Foreign",
		expenses.Unexpected, 99999,
	)

	receipt, err := expenseRepo.Settle(
		ctx, token, profile.ID, first.ID,
		expenses.PaymentRequest{
			IdempotencyKey: "summary-payment",
			Date:           today,
			Mode:           expenses.PartialPayment,
			Sources: []expenses.Funding{
				{AccountID: account.ID, Amount: 4000},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	summary, err := expenseRepo.MonthlySummary(
		ctx, token, profile.ID, month,
	)
	if err != nil {
		t.Fatal(err)
	}

	if summary.Total.Count != 2 ||
		summary.Total.Amount != 15000 ||
		summary.Total.Settled != 4000 ||
		summary.Total.Outstanding != 11000 ||
		summary.Total.Partial != 1 ||
		summary.Total.Pending != 1 {
		t.Fatalf("invalid monthly summary: %+v", summary)
	}

	if summary.Predictable.Amount != 10000 ||
		summary.Unexpected.Amount != 5000 {
		t.Fatal("incorrect classification")
	}

	commonRegistration := identity.Registration{
		DisplayName: "Common",
		Username:    "common",
		Email:       "common@example.test",
		Password:    "synthetic-common-password",
	}

	common, err := identities.CreateUser(
		ctx, token, commonRegistration, identity.Common,
	)
	if err != nil {
		t.Fatal(err)
	}

	commonToken, err := identities.Login(
		ctx, commonRegistration.Username,
		commonRegistration.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := expenseRepo.MonthlySummary(
		ctx, commonToken, profile.ID, month,
	); err == nil {
		t.Fatal("unauthorized query accepted")
	}

	if err := identities.SetPermissions(
		ctx, token, common.ID, profile.ID,
		identity.Permissions{View: true},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := expenseRepo.MonthlySummary(
		ctx, commonToken, profile.ID, month,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := expenseRepo.MonthlySummary(
		ctx, commonToken, foreign.ID, month,
	); err == nil {
		t.Fatal("foreign profile exposed")
	}

	if err := identities.SetPermissions(
		ctx, token, common.ID, profile.ID,
		identity.Permissions{},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := expenseRepo.MonthlySummary(
		ctx, commonToken, profile.ID, month,
	); err == nil {
		t.Fatal("revoked permission accepted")
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID,
		receipt.EventID, "summary-reversal", today,
	); err != nil {
		t.Fatal(err)
	}

	summary, err = expenseRepo.MonthlySummary(
		ctx, token, profile.ID, month,
	)
	if err != nil {
		t.Fatal(err)
	}

	if summary.Total.Settled != 0 ||
		summary.Total.Outstanding != 15000 ||
		summary.Total.Pending != 2 {
		t.Fatalf("reversal ignored: %+v", summary)
	}

	historical, err := expenseRepo.MonthlySummary(
		ctx, token, profile.ID, previous,
	)
	if err != nil ||
		historical.Total.Count != 1 ||
		historical.Total.Amount != 9000 {
		t.Fatalf("invalid historical summary: %+v %v",
			historical, err)
	}

	if _, err := expenseRepo.MonthlySummary(
		ctx, token, profile.ID, "2026-13",
	); err == nil {
		t.Fatal("invalid competence accepted")
	}
}
