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

func TestAutomaticMonths(t *testing.T) {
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

	now := time.Now()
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

	e := expenses.Expense{Name: "Internet", Category: "Essential", Kind: expenses.Predictable, Competence: previous, Date: previous + "-01", Currency: "BRL", Amount: 9900, FundingID: account.ID}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = expenseRepo.CreateExpense(ctx, token, profile.ID, e)
	must(err)
	_, err = expenseRepo.CreateExpense(ctx, token, profile.ID, expenses.Expense{Name: "Repair", Kind: expenses.Unexpected, Competence: previous, Date: previous + "-01", Currency: "BRL", Amount: 100})
	must(err)
	sync := func() { t.Helper(); must(expenseRepo.SyncMonths(ctx, token, profile.ID)) }
	sync()
	sync()
	var id string
	must(db.QueryRow("SELECT id FROM expenses WHERE profile_id=? AND competence=?", profile.ID, month).Scan(&id))
	check := func(m string, n, total int) {
		t.Helper()
		var count, value int
		must(db.QueryRow("SELECT COUNT(*),coalesce(sum(amount_cents),0) FROM expenses WHERE profile_id=? AND competence=?", profile.ID, m).Scan(&count, &value))
		if count != n || value != total {
			t.Fatalf("%s: %d rows, %d cents", m, count, value)
		}
	}
	check(month, 1, 9900)
	check(previous, 2, 10000)
	e.Amount = 10500
	if expenseRepo.Change(ctx, token, foreign.ID, id, month, &e) == nil {
		t.Fatal("cross-profile update")
	}
	must(expenseRepo.Change(ctx, token, profile.ID, id, month, &e))
	check(month, 1, 10500)
	check(previous, 2, 10000)
	must(expenseRepo.Change(ctx, token, profile.ID, id, month, nil))
	sync()
	check(month, 0, 0)
	check(previous, 2, 10000)
}
