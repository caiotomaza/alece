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

func TestCardReversalPersistence(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	users, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	registration := identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.test",
		Password:    "synthetic-test-password",
	}

	if _, err := users.Bootstrap(ctx, registration); err != nil {
		t.Fatal(err)
	}

	token, err := users.Login(
		ctx, registration.Username, registration.Password,
	)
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

	date := time.Now().UTC().Format("2006-01-02")

	createAccount := func(name string, amount ledger.Cents) accounts.Account {
		t.Helper()

		account, err := accountRepo.CreateAccount(
			ctx, token, profile.ID, accounts.AccountInput{
				Name:           name,
				Owner:          "Owner",
				Kind:           accounts.Cash,
				Currency:       "BRL",
				OpeningBalance: &amount,
				ReferenceDate:  date,
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		return account
	}

	first := createAccount("First", 10000)
	second := createAccount("Second", 8000)

	repo := NewCardsRepository(db)
	movements := NewMovementsRepository(db)
	book := NewLedgerRepository(db)

	card, err := repo.CreateCard(
		ctx, token, profile.ID, cards.Card{
			Name:             "Credit card",
			Issuer:           "Bank",
			Currency:         "BRL",
			ClosingDay:       25,
			DueDay:           5,
			PaymentAccountID: first.ID,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	purchase, err := repo.CreatePurchase(
		ctx, token, profile.ID, card.ID,
		"purchase-one", cards.Purchase{
			Name:         "Purchase",
			Date:         date,
			Currency:     "BRL",
			Amount:       12000,
			Installments: 1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	var purchaseEventID string

	err = db.QueryRowContext(ctx, `
        SELECT event_id FROM card_purchases
        WHERE profile_id=? AND id=?
    `, profile.ID, purchase.ID).Scan(&purchaseEventID)

	if err != nil {
		t.Fatal(err)
	}

	invoices, err := repo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)
	if err != nil || len(invoices) != 1 {
		t.Fatalf("invoices: %+v %v", invoices, err)
	}

	invoiceID := invoices[0].ID

	request := cards.PaymentRequest{
		IdempotencyKey: "payment-one",
		Date:           date,
		Partial:        true,
		Sources: []cards.Funding{
			{AccountID: first.ID, Amount: 4000},
			{AccountID: second.ID, Amount: 3000},
		},
	}

	payment, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, request,
	)
	if err != nil {
		t.Fatal(err)
	}

	assertBalance := func(id string, expected ledger.Cents) {
		t.Helper()

		actual, err := book.Balance(ctx, profile.ID, id)
		if err != nil || actual != expected {
			t.Fatalf("balance %s: got %v want %v: %v",
				id, actual, expected, err)
		}
	}

	assertBalance(first.ID, 6000)
	assertBalance(second.ID, 5000)
	assertBalance("system:card:"+card.ID, 5000)

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, purchaseEventID,
		"reverse-purchase", date,
	); !errors.Is(err, ErrCardReversalConflict) {
		t.Fatalf("expected invoice conflict: %v", err)
	}

	if _, err := movements.ReverseMovement(
		ctx, "invalid", profile.ID, payment.EventID,
		"reverse-payment", date,
	); err == nil {
		t.Fatal("unauthenticated reversal accepted")
	}

	reversed, err := movements.ReverseMovement(
		ctx, token, profile.ID, payment.EventID,
		"reverse-payment", date,
	)
	if err != nil {
		t.Fatal(err)
	}

	retry, err := movements.ReverseMovement(
		ctx, token, profile.ID, payment.EventID,
		"reverse-payment", date,
	)
	if err != nil || retry != reversed {
		t.Fatalf("idempotency: %+v %v", retry, err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, payment.EventID,
		"duplicate-reversal", date,
	); !errors.Is(err, ErrReversalConflict) {
		t.Fatalf("expected duplicate rejection: %v", err)
	}

	assertBalance(first.ID, 10000)
	assertBalance(second.ID, 8000)
	assertBalance("system:card:"+card.ID, 12000)
	assertBalance("system:expenses:BRL", 12000)

	position, err := repo.InvoicePosition(
		ctx, token, profile.ID, invoiceID,
	)
	if err != nil ||
		position.Paid != 0 ||
		position.Outstanding != 12000 {
		t.Fatalf("reopened invoice: %+v %v", position, err)
	}

	if _, err := movements.ReverseMovement(
		ctx, token, profile.ID, purchaseEventID,
		"reverse-purchase", date,
	); err != nil {
		t.Fatal(err)
	}

	assertBalance(first.ID, 10000)
	assertBalance(second.ID, 8000)
	assertBalance("system:card:"+card.ID, 0)
	assertBalance("system:expenses:BRL", 0)

	invoices, err = repo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)
	if err != nil || len(invoices) != 0 {
		t.Fatalf("active invoices: %+v %v", invoices, err)
	}

	historical, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, request,
	)
	if err != nil || historical != payment {
		t.Fatalf("historical receipt: %+v %v", historical, err)
	}

	for _, table := range []string{
		"card_purchases",
		"card_installments",
		"card_invoice_payments",
	} {
		var count int

		err := db.QueryRowContext(
			ctx, "SELECT COUNT(*) FROM "+table,
		).Scan(&count)

		if err != nil || count != 1 {
			t.Fatalf("history %s: %d %v", table, count, err)
		}
	}

	var count int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM ledger_events
        WHERE profile_id=?
          AND reversal_of IS NOT NULL
          AND sealed=1
    `, profile.ID).Scan(&count)

	if err != nil || count != 2 {
		t.Fatalf("reversals: %d %v", count, err)
	}
}
