package sqlite

import (
	"context"
	"testing"

	"alece/internal/accounts"
	"alece/internal/identity"
)

func TestFinanceMonthlySummaryEmpty(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	users, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	_, err = users.Bootstrap(ctx, identity.Registration{
		DisplayName: "Finance Admin",
		Username:    "financeadmin",
		Email:       "finance@example.test",
		Password:    "finance-test",
	})
	if err != nil {
		t.Fatal(err)
	}

	token, err := users.Login(
		ctx, "financeadmin", "finance-test",
	)
	if err != nil {
		t.Fatal(err)
	}

	profiles := NewAccountsRepository(db)

	profile, err := profiles.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Finance test",
			Timezone: "America/Fortaleza",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewFinanceRepository(db)

	got, err := repo.MonthlySummary(
		ctx, token, profile.ID, "2026-12",
	)
	if err != nil {
		t.Fatal(err)
	}

	if got.ProfileID != profile.ID ||
		got.Competence != "2026-12" ||
		got.Currency != "BRL" {
		t.Fatal("invalid summary metadata")
	}

	if got.DirectExpenses != 0 ||
		got.CardForecast != 0 ||
		got.CardPurchases != 0 ||
		got.CardInvoiceAmount != 0 ||
		got.CashOutflow != 0 ||
		got.NetCashFlow != 0 {
		t.Fatal("empty profile returned financial movements")
	}

	if _, err := repo.MonthlySummary(
		ctx, "", profile.ID, "2026-12",
	); err == nil {
		t.Fatal("unauthenticated access accepted")
	}

	if _, err := repo.MonthlySummary(
		ctx, token, profile.ID, "2026-13",
	); err == nil {
		t.Fatal("invalid competence accepted")
	}
}
