package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/cards"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func TestCardPersistence(t *testing.T) {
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
		ctx, registration.Username, registration.Password,
	)

	if err != nil {
		t.Fatal(err)
	}

	accountsRepo := NewAccountsRepository(db)

	profile, err := accountsRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Personal",
			Timezone: "America/Fortaleza",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	other, err := accountsRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Other",
			Timezone: "America/Fortaleza",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	location, err := time.LoadLocation("America/Fortaleza")
	if err != nil {
		t.Fatal(err)
	}

	date := time.Now().In(location).Format("2006-01-02")
	opening := ledger.Cents(50000)

	bank, err := accountsRepo.CreateAccount(
		ctx, token, profile.ID, accounts.AccountInput{
			Name:           "Bank",
			Kind:           accounts.Bank,
			Owner:          "Owner",
			Institution:    "Bank",
			Currency:       "BRL",
			OpeningBalance: &opening,
			ReferenceDate:  date,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	repo := NewCardsRepository(db)

	input := cards.Card{
		Name:             "Credit card",
		Issuer:           "Bank",
		Currency:         "BRL",
		ClosingDay:       25,
		DueDay:           5,
		PaymentAccountID: bank.ID,
	}

	if _, err := repo.CreateCard(
		ctx, token, other.ID, input,
	); err == nil {
		t.Fatal("cross-profile payment account accepted")
	}

	card, err := repo.CreateCard(
		ctx, token, profile.ID, input,
	)

	if err != nil {
		t.Fatal(err)
	}

	list, err := repo.ListCards(
		ctx, token, profile.ID, false,
	)

	if err != nil || len(list) != 1 {
		t.Fatalf("cards: %+v %v", list, err)
	}

	purchase := cards.Purchase{
		Name:         "Purchase",
		Date:         date,
		Currency:     "BRL",
		Amount:       10000,
		Installments: 3,
	}

	if _, err := repo.CreatePurchase(
		ctx, "invalid", profile.ID,
		card.ID, "invalid-token", purchase,
	); err == nil {
		t.Fatal("unauthenticated purchase accepted")
	}

	if _, err := repo.CreatePurchase(
		ctx, token, other.ID,
		card.ID, "cross-profile", purchase,
	); err == nil {
		t.Fatal("cross-profile purchase accepted")
	}

	_, err = db.ExecContext(ctx, `
        CREATE TRIGGER test_card_rollback
        BEFORE INSERT ON card_installments
        WHEN NEW.installment_number = 2
        BEGIN
            SELECT RAISE(ABORT, 'synthetic failure');
        END
    `)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.CreatePurchase(
		ctx, token, profile.ID,
		card.ID, "rollback", purchase,
	); err == nil {
		t.Fatal("expected transaction failure")
	}

	for _, table := range []string{
		"card_purchases", "card_installments", "card_invoices",
	} {
		var count int

		err := db.QueryRowContext(
			ctx, "SELECT COUNT(*) FROM "+table,
		).Scan(&count)

		if err != nil || count != 0 {
			t.Fatalf("rollback failed: %s %d %v", table, count, err)
		}
	}

	ledgerRepo := NewLedgerRepository(db)

	liability, err := ledgerRepo.Balance(
		ctx, profile.ID, "system:card:"+card.ID,
	)

	if err != nil || liability != 0 {
		t.Fatalf("ledger rollback failed: %v %v", liability, err)
	}

	if _, err := db.ExecContext(
		ctx, "DROP TRIGGER test_card_rollback",
	); err != nil {
		t.Fatal(err)
	}

	saved, err := repo.CreatePurchase(
		ctx, token, profile.ID,
		card.ID, "purchase-one", purchase,
	)

	if err != nil {
		t.Fatal(err)
	}

	retry, err := repo.CreatePurchase(
		ctx, token, profile.ID,
		card.ID, "purchase-one", purchase,
	)

	if err != nil || retry.ID != saved.ID {
		t.Fatalf("idempotency failed: %+v %v", retry, err)
	}

	changed := purchase
	changed.Amount = 11000

	_, err = repo.CreatePurchase(
		ctx, token, profile.ID,
		card.ID, "purchase-one", changed,
	)

	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict: %v", err)
	}

	invoices, err := repo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)

	if err != nil || len(invoices) != 3 {
		t.Fatalf("invoices: %+v %v", invoices, err)
	}

	expected := []ledger.Cents{3334, 3333, 3333}

	for i, invoice := range invoices {
		if invoice.Amount != expected[i] {
			t.Fatalf("invalid invoice amount: %+v", invoice)
		}
	}

	second := purchase
	second.Amount = 2000
	second.Installments = 1

	if _, err := repo.CreatePurchase(
		ctx, token, profile.ID,
		card.ID, "purchase-two", second,
	); err != nil {
		t.Fatal(err)
	}

	invoices, err = repo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)

	if err != nil ||
		len(invoices) != 3 ||
		invoices[0].Amount != 5334 {
		t.Fatalf("invoice consolidation: %+v %v", invoices, err)
	}

	cash, err := ledgerRepo.Balance(
		ctx, profile.ID, bank.ID,
	)

	if err != nil || cash != opening {
		t.Fatalf("purchase reduced cash: %v %v", cash, err)
	}

	liability, err = ledgerRepo.Balance(
		ctx, profile.ID, "system:card:"+card.ID,
	)

	if err != nil || liability != 12000 {
		t.Fatalf("invalid liability: %v %v", liability, err)
	}

	expense, err := ledgerRepo.Balance(
		ctx, profile.ID, "system:expenses:BRL",
	)

	if err != nil || expense != 12000 {
		t.Fatalf("invalid expense: %v %v", expense, err)
	}

	if _, err := db.ExecContext(
		ctx, "DELETE FROM card_purchases",
	); err == nil {
		t.Fatal("purchase history deletion accepted")
	}

	if _, err := db.ExecContext(
		ctx, "UPDATE card_installments SET amount_cents = 1",
	); err == nil {
		t.Fatal("installment history modification accepted")
	}
}
