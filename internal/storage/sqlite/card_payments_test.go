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

func TestCardInvoicePaymentPersistence(t *testing.T) {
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

	location, err := time.LoadLocation("America/Fortaleza")
	if err != nil {
		t.Fatal(err)
	}

	date := time.Now().In(location).Format("2006-01-02")

	createAccount := func(name string, amount ledger.Cents) accounts.Account {
		t.Helper()

		account, err := accountsRepo.CreateAccount(
			ctx, token, profile.ID, accounts.AccountInput{
				Name:           name,
				Kind:           accounts.Cash,
				Owner:          "Owner",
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

	first := createAccount("First account", 10000)
	second := createAccount("Second account", 8000)

	repo := NewCardsRepository(db)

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

	_, err = repo.CreatePurchase(
		ctx, token, profile.ID, card.ID,
		"purchase", cards.Purchase{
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

	invoices, err := repo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)
	if err != nil || len(invoices) != 1 {
		t.Fatalf("invoices: %+v %v", invoices, err)
	}

	invoiceID := invoices[0].ID

	position, err := repo.InvoicePosition(
		ctx, token, profile.ID, invoiceID,
	)
	if err != nil || position.Outstanding != 12000 {
		t.Fatalf("initial position: %+v %v", position, err)
	}

	ledgerRepo := NewLedgerRepository(db)

	assertBalance := func(accountID string, expected ledger.Cents) {
		t.Helper()
		actual, err := ledgerRepo.Balance(ctx, profile.ID, accountID)
		if err != nil || actual != expected {
			t.Fatalf("balance %s: got %v want %v: %v",
				accountID, actual, expected, err)
		}
	}

	request := cards.PaymentRequest{
		IdempotencyKey: "first-payment",
		Date:           date,
		Partial:        true,
		Sources: []cards.Funding{
			{AccountID: first.ID, Amount: 4000},
			{AccountID: second.ID, Amount: 3000},
		},
	}

	if _, err := repo.PayInvoice(
		ctx, "invalid", profile.ID, invoiceID, request,
	); err == nil {
		t.Fatal("unauthenticated payment accepted")
	}

	_, err = db.ExecContext(ctx, `
        CREATE TRIGGER test_invoice_payment_rollback
        BEFORE INSERT ON card_invoice_payments
        BEGIN
            SELECT RAISE(ABORT, 'synthetic payment failure');
        END
    `)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, request,
	); err == nil {
		t.Fatal("expected rollback")
	}

	assertBalance(first.ID, 10000)
	assertBalance(second.ID, 8000)
	assertBalance("system:card:"+card.ID, 12000)
	assertBalance("system:expenses:BRL", 12000)

	if _, err := db.ExecContext(
		ctx, "DROP TRIGGER test_invoice_payment_rollback",
	); err != nil {
		t.Fatal(err)
	}

	receipt, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, request,
	)
	if err != nil {
		t.Fatal(err)
	}

	if receipt.Amount != 7000 ||
		receipt.After.Status != "partial" ||
		receipt.After.Outstanding != 5000 {
		t.Fatalf("partial receipt: %+v", receipt)
	}

	retry, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, request,
	)
	if err != nil || retry.EventID != receipt.EventID {
		t.Fatalf("idempotency: %+v %v", retry, err)
	}

	changed := request
	changed.Sources = []cards.Funding{
		{AccountID: first.ID, Amount: 1000},
	}

	_, err = repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, changed,
	)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict: %v", err)
	}

	assertBalance(first.ID, 6000)
	assertBalance(second.ID, 5000)
	assertBalance("system:card:"+card.ID, 5000)
	assertBalance("system:expenses:BRL", 12000)

	invalid := cards.PaymentRequest{
		IdempotencyKey: "overpayment",
		Date:           date,
		Sources: []cards.Funding{
			{AccountID: first.ID, Amount: 6000},
		},
	}

	if _, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, invalid,
	); err == nil {
		t.Fatal("overpayment accepted")
	}

	invalid.IdempotencyKey = "insufficient"
	invalid.Sources = []cards.Funding{
		{AccountID: first.ID, Amount: 1000},
		{AccountID: second.ID, Amount: 6000},
	}

	if _, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, invalid,
	); err == nil {
		t.Fatal("insufficient funding accepted")
	}

	assertBalance(first.ID, 6000)
	assertBalance(second.ID, 5000)

	finalRequest := cards.PaymentRequest{
		IdempotencyKey: "final-payment",
		Date:           date,
		Sources: []cards.Funding{
			{AccountID: first.ID, Amount: 3000},
			{AccountID: second.ID, Amount: 2000},
		},
	}

	finalReceipt, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, finalRequest,
	)
	if err != nil {
		t.Fatal(err)
	}

	if finalReceipt.After.Status != "paid" ||
		finalReceipt.After.Outstanding != 0 {
		t.Fatalf("final receipt: %+v", finalReceipt)
	}

	position, err = repo.InvoicePosition(
		ctx, token, profile.ID, invoiceID,
	)
	if err != nil ||
		position.Paid != 12000 ||
		position.Status != "paid" {
		t.Fatalf("final position: %+v %v", position, err)
	}

	assertBalance(first.ID, 3000)
	assertBalance(second.ID, 3000)
	assertBalance("system:card:"+card.ID, 0)
	assertBalance("system:expenses:BRL", 12000)

	finalRequest.IdempotencyKey = "duplicate-payment"

	if _, err := repo.PayInvoice(
		ctx, token, profile.ID, invoiceID, finalRequest,
	); err == nil {
		t.Fatal("already paid invoice accepted")
	}

	var count int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM card_invoice_payments
    `).Scan(&count)

	if err != nil || count != 2 {
		t.Fatalf("payment count: %d %v", count, err)
	}

	if _, err := db.ExecContext(
		ctx, "DELETE FROM card_invoice_payments",
	); err == nil {
		t.Fatal("payment deletion accepted")
	}

	if _, err := db.ExecContext(
		ctx, "UPDATE card_invoice_payments SET amount_cents = 1",
	); err == nil {
		t.Fatal("payment modification accepted")
	}
}
