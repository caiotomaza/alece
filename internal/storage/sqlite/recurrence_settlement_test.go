package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/cards"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func TestCardRecurrenceSettlementGuard(t *testing.T) {
	ctx := context.Background()

	db, err := Open(
		ctx, filepath.Join(t.TempDir(), "guard.db"),
	)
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

	token, err := auth.Login(
		ctx, "admin", "test-password",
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
	month := date[:7]
	opening := ledger.Cents(100000)

	account, err := accountRepo.CreateAccount(
		ctx, token, profile.ID, accounts.AccountInput{
			Name:           "Bank",
			Kind:           accounts.Bank,
			Owner:          "Admin",
			Institution:    "Bank",
			Currency:       "BRL",
			OpeningBalance: &opening,
			ReferenceDate:  date,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	cardRepo := NewCardsRepository(db)

	card, err := cardRepo.CreateCard(
		ctx, token, profile.ID, cards.Card{
			Name:             "Credit card",
			Issuer:           "Bank",
			Currency:         "BRL",
			ClosingDay:       10,
			DueDay:           20,
			PaymentAccountID: account.ID,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	recurrenceRepo := NewRecurrencesRepository(db)

	recurrence, err := recurrenceRepo.Create(
		ctx, token, profile.ID, expenses.Recurrence{
			Name:             "Subscription",
			Purpose:          "Services",
			Amount:           3990,
			Day:              1,
			Currency:         "BRL",
			ValidFrom:        month,
			Method:           expenses.MethodCard,
			PaymentReference: card.ID,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	generated, err := recurrenceRepo.Generate(
		ctx, token, profile.ID, month,
	)
	if err != nil || len(generated.Occurrences) != 1 {
		t.Fatalf("generation: %+v, %v", generated, err)
	}

	expenseID := generated.Occurrences[0].ID
	expenseRepo := NewExpensesRepository(db)

	request := expenses.PaymentRequest{
		IdempotencyKey: "direct-payment",
		Date:           date,
		Mode:           expenses.FullPayment,
		Sources: []expenses.Funding{
			{
				AccountID: account.ID,
				Amount:    3990,
			},
		},
	}

	checkBlocked := func() {
		t.Helper()

		_, err := expenseRepo.Settle(
			ctx, token, profile.ID, expenseID, request,
		)

		if !errors.Is(err, ErrCardRecurrenceSettlement) {
			t.Fatalf("direct payment was not blocked: %v", err)
		}
	}

	checkBlocked()

	purchase, err := cardRepo.CreatePurchase(
		ctx, token, profile.ID, card.ID,
		"subscription-purchase",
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

	if err := recurrenceRepo.LinkCardPurchase(
		ctx, token, profile.ID,
		recurrence.ID, month, purchase.ID,
	); err != nil {
		t.Fatal(err)
	}

	checkBlocked()

	var count int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM expense_payments
        WHERE profile_id = ? AND expense_id = ?
    `, profile.ID, expenseID).Scan(&count)

	if err != nil || count != 0 {
		t.Fatalf("unexpected direct payments: %d, %v", count, err)
	}

	invoices, err := cardRepo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)
	if err != nil || len(invoices) != 1 {
		t.Fatalf("invoices: %+v, %v", invoices, err)
	}

	_, err = cardRepo.PayInvoice(
		ctx, token, profile.ID, invoices[0].ID,
		cards.PaymentRequest{
			IdempotencyKey: "invoice-payment",
			Date:           date,
			Sources: []cards.Funding{
				{
					AccountID: account.ID,
					Amount:    3990,
				},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	checkBlocked()

	balance, err := accountRepo.Balances(
		ctx, token, profile.ID, date,
	)
	if err != nil || balance.Total == nil ||
		*balance.Total != 96010 {
		t.Fatalf("incorrect balance: %+v, %v", balance, err)
	}

	position, err := cardRepo.InvoicePosition(
		ctx, token, profile.ID, invoices[0].ID,
	)
	if err != nil || position.Outstanding != 0 {
		t.Fatalf("invoice position: %+v, %v", position, err)
	}

	_, err = db.ExecContext(ctx, `
        INSERT INTO ledger_events (
            id, profile_id, author_id,
            origin_id, idempotency_key,
            payload_hash, effective_date,
            recorded_at, sealed
        )
        SELECT
            'forbidden-event', profile_id, author_id,
            ?, 'forbidden-event',
            payload_hash, effective_date,
            recorded_at, 0
        FROM ledger_events
        WHERE profile_id = ?
        LIMIT 1
    `, expenseID, profile.ID)

	if err == nil {
		t.Fatal("database accepted direct recurrence event")
	}

	normal, err := recurrenceRepo.Create(
		ctx, token, profile.ID, expenses.Recurrence{
			Name:             "Normal recurring expense",
			Purpose:          "Services",
			Amount:           1000,
			Day:              1,
			Currency:         "BRL",
			ValidFrom:        month,
			Method:           expenses.MethodAccount,
			PaymentReference: account.ID,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := recurrenceRepo.Generate(
		ctx, token, profile.ID, month,
	); err != nil {
		t.Fatal(err)
	}

	occurrence, err := normal.Generate(month)
	if err != nil {
		t.Fatal(err)
	}

	_, err = expenseRepo.Settle(
		ctx, token, profile.ID, occurrence.ID,
		expenses.PaymentRequest{
			IdempotencyKey: "normal-payment",
			Date:           date,
			Mode:           expenses.FullPayment,
			Sources: []expenses.Funding{
				{
					AccountID: account.ID,
					Amount:    1000,
				},
			},
		},
	)

	if err != nil {
		t.Fatalf("normal recurring payment blocked: %v", err)
	}

	balance, err = accountRepo.Balances(
		ctx, token, profile.ID, date,
	)

	if err != nil || balance.Total == nil ||
		*balance.Total != 95010 {
		t.Fatalf("final balance: %+v, %v", balance, err)
	}
}
