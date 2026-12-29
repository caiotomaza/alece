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

func TestMonthlyExpenseCategoryTransitions(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(Migrate(ctx, db))

	identities, err := NewIdentityRepository(db)
	must(err)

	registration := identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.test",
		Password:    "synthetic-test-password",
	}

	_, err = identities.Bootstrap(ctx, registration)
	must(err)

	token, err := identities.Login(
		ctx, registration.Username, registration.Password,
	)
	must(err)

	ar := NewAccountsRepository(db)
	er := NewExpensesRepository(db)

	profile, err := ar.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Regression",
			Timezone: "UTC",
		},
	)
	must(err)

	now := time.Now()
	current := now.Format("2006-01")
	previous := now.AddDate(0, 0, 1-now.Day()).
		AddDate(0, -1, 0).Format("2006-01")

	opening := ledger.Cents(100000)

	account, err := ar.CreateAccount(
		ctx, token, profile.ID, accounts.AccountInput{
			Name:           "Wallet",
			Kind:           accounts.Cash,
			Owner:          "Test",
			Currency:       "BRL",
			OpeningBalance: &opening,
			ReferenceDate:  now.Format("2006-01-02"),
		},
	)
	must(err)

	makeExpense := func(
		name, category, month string,
		recurring bool,
	) expenses.Expense {
		e := expenses.Expense{
			Name:       name,
			Category:   category,
			Competence: month,
			Date:       month + "-01",
			Currency:   "BRL",
			Amount:     1000,
			FundingID:  account.ID,
		}

		if recurring {
			e.Kind = expenses.Predictable
		} else {
			e.Kind = expenses.Unexpected
		}

		return e
	}

	create := func(e expenses.Expense) {
		t.Helper()
		_, err := er.CreateExpense(ctx, token, profile.ID, e)
		must(err)
	}

	sync := func() {
		t.Helper()
		must(er.SyncMonths(ctx, token, profile.ID))
	}

	count := func(name, month string, expected int) {
		t.Helper()

		var actual int

		must(db.QueryRowContext(ctx,
			`SELECT count(*) FROM expenses
             WHERE profile_id=? AND name=? AND competence=?`,
			profile.ID, name, month,
		).Scan(&actual))

		if actual != expected {
			t.Fatalf(
				"%s/%s: expected %d rows, got %d",
				name, month, expected, actual,
			)
		}
	}

	find := func(name, month string) string {
		t.Helper()

		var id string

		must(db.QueryRowContext(ctx,
			`SELECT id FROM expenses
             WHERE profile_id=? AND name=? AND competence=?`,
			profile.ID, name, month,
		).Scan(&id))

		return id
	}

	categories := []string{
		"Essential",
		"Strategic",
		"Optional",
	}

	for _, category := range categories {
		create(makeExpense(category, category, previous, true))
	}

	create(makeExpense("Unexpected A", "", previous, false))
	create(makeExpense("Unexpected B", "", previous, false))

	// A legacy empty series must not generate recurring expenses.
	// Only one row may use this value per profile and competence.
	_, err = db.ExecContext(ctx,
		`UPDATE expenses SET series=''
         WHERE profile_id=? AND name=? AND competence=?`,
		profile.ID, "Unexpected B", previous,
	)
	must(err)

	sync()
	sync()

	for _, category := range categories {
		count(category, previous, 1)
		count(category, current, 1)
	}

	count("Unexpected A", current, 0)
	count("Unexpected B", current, 0)

	// Convert one unexpected expense into a monthly series.
	id := find("Unexpected A", previous)

	next := makeExpense(
		"Converted A", "Essential", previous, true,
	)

	must(er.Change(
		ctx, token, profile.ID, id, previous, &next,
	))

	sync()
	sync()

	count("Converted A", previous, 1)
	count("Converted A", current, 1)
	count("Unexpected B", previous, 1)
	count("Unexpected B", current, 0)

	// Convert the current recurring occurrence into a one-off.
	id = find("Converted A", current)

	next = makeExpense(
		"One-off A", "", current, false,
	)

	must(er.Change(
		ctx, token, profile.ID, id, current, &next,
	))

	sync()
	sync()

	count("Converted A", previous, 1)
	count("Converted A", current, 0)
	count("One-off A", current, 1)
	count("Unexpected B", previous, 1)

	// Delete the one-off without touching other expenses.
	id = find("One-off A", current)

	must(er.Change(
		ctx, token, profile.ID, id, current, nil,
	))

	sync()
	sync()

	count("One-off A", current, 0)
	count("Converted A", current, 0)
	count("Converted A", previous, 1)
	count("Unexpected B", previous, 1)

	// Stop a recurring expense without deleting its history.
	id = find("Strategic", current)

	must(er.Change(
		ctx, token, profile.ID, id, current, nil,
	))

	sync()
	sync()

	count("Strategic", previous, 1)
	count("Strategic", current, 0)

	count("Essential", current, 1)
	count("Optional", current, 1)
}
