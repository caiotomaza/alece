package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/cards"
	"alece/internal/expenses"
	"alece/internal/identity"
)

func TestRecurrenceCardIntegration(t *testing.T) {
	ctx := context.Background()

	db, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	auth, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	_, err = auth.Bootstrap(ctx, identity.Registration{
		DisplayName: "Admin",
		Username:    "admin",
		Email:       "admin@example.com",
		Password:    "test-password",
	})
	if err != nil {
		t.Fatal(err)
	}

	token, err := auth.Login(ctx, "admin", "test-password")
	if err != nil {
		t.Fatal(err)
	}

	accountRepo := NewAccountsRepository(db)

	profile, err := accountRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Personal",
			Timezone: "UTC",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	other, err := accountRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Other",
			Timezone: "UTC",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	cardRepo := NewCardsRepository(db)

	card, err := cardRepo.CreateCard(
		ctx, token, profile.ID, cards.Card{
			Name:       "Credit card",
			Issuer:     "Bank",
			Currency:   "BRL",
			ClosingDay: 10,
			DueDay:     20,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	date := time.Now().UTC().Format("2006-01-02")
	month := date[:7]

	repo := NewRecurrencesRepository(db)

	input := expenses.Recurrence{
		Name:             "Subscription",
		Purpose:          "Entertainment",
		Amount:           3990,
		Day:              1,
		Currency:         "BRL",
		ValidFrom:        month,
		Method:           expenses.MethodCard,
		PaymentReference: card.ID,
	}

	if _, err := repo.Create(
		ctx, token, other.ID, input,
	); err == nil {
		t.Fatal("cross-profile card accepted")
	}

	recurrence, err := repo.Create(
		ctx, token, profile.ID, input,
	)
	if err != nil {
		t.Fatal(err)
	}

	generated, err := repo.Generate(
		ctx, token, profile.ID, month,
	)
	if err != nil || generated.Created != 1 {
		t.Fatalf("generation: %+v, %v", generated, err)
	}

	repeated, err := repo.Generate(
		ctx, token, profile.ID, month,
	)
	if err != nil || repeated.Existing != 1 ||
		repeated.Created != 0 {
		t.Fatalf("duplicate occurrence: %+v, %v", repeated, err)
	}

	var count int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM ledger_events
        WHERE profile_id = ?
    `, profile.ID).Scan(&count)

	if err != nil || count != 0 {
		t.Fatalf("forecast created ledger events: %d, %v", count, err)
	}

	purchase, err := cardRepo.CreatePurchase(
		ctx, token, profile.ID, card.ID, "subscription-1",
		cards.Purchase{
			Name:         "Subscription",
			Date:         date,
			Currency:     "BRL",
			Amount:       3990,
			Installments: 1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := repo.LinkCardPurchase(
			ctx, token, profile.ID,
			recurrence.ID, month, purchase.ID,
		); err != nil {
			t.Fatal(err)
		}
	}

	links, err := repo.CardLinks(ctx, token, profile.ID)

	if err != nil || len(links) != 1 ||
		!links[0].Active ||
		links[0].PurchaseID != purchase.ID {
		t.Fatalf("links: %+v, %v", links, err)
	}

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM ledger_events
        WHERE profile_id = ?
    `, profile.ID).Scan(&count)

	if err != nil || count != 1 {
		t.Fatalf("link duplicated financial event: %d, %v", count, err)
	}

	second, err := repo.Create(
		ctx, token, profile.ID, input,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Generate(
		ctx, token, profile.ID, month,
	); err != nil {
		t.Fatal(err)
	}

	if err := repo.LinkCardPurchase(
		ctx, token, profile.ID,
		second.ID, month, purchase.ID,
	); err == nil {
		t.Fatal("same purchase linked to two occurrences")
	}

	if err := repo.LinkCardPurchase(
		ctx, token, other.ID,
		recurrence.ID, month, purchase.ID,
	); err == nil {
		t.Fatal("cross-profile link accepted")
	}

	if err := repo.LinkCardPurchase(
		ctx, "invalid-session", profile.ID,
		recurrence.ID, month, purchase.ID,
	); err == nil {
		t.Fatal("unauthenticated link accepted")
	}
}
