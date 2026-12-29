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

func TestRecurrenceAuthenticatedLifecycle(t *testing.T) {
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

	if _, err := identities.Bootstrap(
		ctx, registration,
	); err != nil {
		t.Fatal(err)
	}

	token, err := identities.Login(
		ctx,
		registration.Username,
		registration.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	profiles := NewAccountsRepository(db)
	repo := NewRecurrencesRepository(db)
	expenseRepo := NewExpensesRepository(db)

	createProfile := func(name string) accounts.Profile {
		t.Helper()

		profile, err := profiles.CreateProfile(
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

	main := createProfile("Main")
	foreign := createProfile("Foreign")

	opening := ledger.Cents(50000)

	account, err := profiles.CreateAccount(
		ctx, token, main.ID, accounts.AccountInput{
			Name:           "Wallet",
			Kind:           accounts.Cash,
			Owner:          "Test",
			Currency:       "BRL",
			OpeningBalance: &opening,
			ReferenceDate:  "2026-01-01",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	input := expenses.Recurrence{
		Name:             "Internet",
		Purpose:          "Residential internet",
		Amount:           10000,
		Day:              31,
		Currency:         "BRL",
		ValidFrom:        "2026-01",
		Method:           expenses.MethodAccount,
		PaymentReference: account.ID,
	}

	if _, err := repo.Create(
		ctx, token, foreign.ID, input,
	); err == nil {
		t.Fatal("foreign account reference accepted")
	}

	recurrence, err := repo.Create(
		ctx, token, main.ID, input,
	)
	if err != nil {
		t.Fatal(err)
	}

	if recurrence.ID == "" ||
		recurrence.ProfileID != main.ID {
		t.Fatalf("invalid recurrence: %+v", recurrence)
	}

	versions, err := repo.List(ctx, token, main.ID)
	if err != nil ||
		len(versions) != 1 ||
		versions[0].ID != recurrence.ID {
		t.Fatalf("invalid versions: %+v %v", versions, err)
	}

	assertMonth := func(
		competence string,
		count int,
		amount ledger.Cents,
		date string,
	) {
		t.Helper()

		summary, err := expenseRepo.MonthlySummary(
			ctx, token, main.ID, competence,
		)
		if err != nil {
			t.Fatal(err)
		}

		if summary.Total.Count != count ||
			summary.Total.Amount != amount ||
			summary.Total.Settled != 0 {
			t.Fatalf("%s: invalid summary %+v",
				competence, summary)
		}

		if count == 1 {
			entry := summary.Entries[0]

			if entry.Expense.Date != date ||
				entry.Expense.Kind != expenses.Predictable ||
				entry.Position.Status != expenses.Pending {
				t.Fatalf("%s: invalid entry %+v",
					competence, entry)
			}
		}
	}

	generate := func(competence string) {
		t.Helper()

		if _, err := repo.Generate(
			ctx, token, main.ID, competence,
		); err != nil {
			t.Fatal(err)
		}
	}

	generate("2025-12")
	assertMonth("2025-12", 0, 0, "")

	generate("2026-01")
	generate("2026-01")
	assertMonth("2026-01", 1, 10000, "2026-01-31")

	generate("2026-02")
	assertMonth("2026-02", 1, 10000, "2026-02-28")

	next := recurrence
	next.Amount = 12000
	next.ValidFrom = "2026-02"

	if err := repo.Revise(
		ctx, token, main.ID, recurrence.ID, next,
	); !errors.Is(err, ErrRecurrenceHistory) {
		t.Fatalf("generated history not protected: %v", err)
	}

	next.ValidFrom = "2026-03"

	if err := repo.Revise(
		ctx, token, main.ID, recurrence.ID, next,
	); err != nil {
		t.Fatal(err)
	}

	versions, err = repo.List(ctx, token, main.ID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("invalid revision history: %+v %v",
			versions, err)
	}

	if versions[0].ValidUntil != "2026-02" ||
		versions[0].Amount != 10000 ||
		versions[1].ValidFrom != "2026-03" ||
		versions[1].Amount != 12000 {
		t.Fatalf("invalid version boundaries: %+v", versions)
	}

	generate("2026-01")
	generate("2026-02")
	generate("2026-03")
	generate("2026-04")

	assertMonth("2026-01", 1, 10000, "2026-01-31")
	assertMonth("2026-02", 1, 10000, "2026-02-28")
	assertMonth("2026-03", 1, 12000, "2026-03-31")
	assertMonth("2026-04", 1, 12000, "2026-04-30")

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
		ctx,
		commonRegistration.Username,
		commonRegistration.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.List(
		ctx, commonToken, main.ID,
	); err == nil {
		t.Fatal("unauthorized recurrence listing accepted")
	}

	if err := identities.SetPermissions(
		ctx, token, common.ID, main.ID,
		identity.Permissions{View: true},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.List(
		ctx, commonToken, main.ID,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Create(
		ctx, commonToken, main.ID, input,
	); err == nil {
		t.Fatal("read-only user created recurrence")
	}

	if _, err := repo.Generate(
		ctx, commonToken, main.ID, "2026-05",
	); err == nil {
		t.Fatal("read-only user generated occurrences")
	}

	if _, err := repo.List(
		ctx, commonToken, foreign.ID,
	); err == nil {
		t.Fatal("foreign profile exposed")
	}

	if err := identities.SetPermissions(
		ctx, token, common.ID, main.ID,
		identity.Permissions{
			View: true,
			Edit: true,
		},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Generate(
		ctx, commonToken, main.ID, "2026-05",
	); err != nil {
		t.Fatal(err)
	}

	assertMonth("2026-05", 1, 12000, "2026-05-31")

	if err := identities.SetPermissions(
		ctx, token, common.ID, main.ID,
		identity.Permissions{},
	); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Generate(
		ctx, commonToken, main.ID, "2026-06",
	); err == nil {
		t.Fatal("revoked permission accepted")
	}

	assertMonth("2026-06", 0, 0, "")

	var count int

	if err := db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM recurrence_occurrences
        WHERE profile_id=? AND recurrence_id=?
    `, main.ID, recurrence.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 5 {
		t.Fatalf("expected 5 occurrences, got %d", count)
	}

	balance, err := NewLedgerRepository(db).Balance(
		ctx, main.ID, account.ID,
	)
	if err != nil || balance != opening {
		t.Fatalf("generation changed cash: %v %v",
			balance, err)
	}

	foreignVersions, err := repo.List(
		ctx, token, foreign.ID,
	)
	if err != nil || len(foreignVersions) != 0 {
		t.Fatalf("foreign profile contaminated: %+v %v",
			foreignVersions, err)
	}
}
