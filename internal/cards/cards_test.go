package cards

import (
	"errors"
	"testing"
	"time"

	"alece/internal/ledger"
)

func fixtureCard() Card {
	return Card{
		ID:               "card",
		ProfileID:        "personal",
		Name:             "Credit card",
		Issuer:           "Bank",
		Currency:         "BRL",
		ClosingDay:       25,
		DueDay:           5,
		PaymentAccountID: "bank",
	}
}

func fixturePurchase() Purchase {
	return Purchase{
		ID:           "purchase",
		ProfileID:    "personal",
		CardID:       "card",
		Name:         "Purchase",
		Date:         "2026-12-20",
		Currency:     "BRL",
		Amount:       10000,
		Installments: 3,
	}
}

func fixtureInvoice() Invoice {
	return Invoice{
		ID:        "invoice",
		ProfileID: "personal",
		CardID:    "card",
		Currency:  "BRL",
		Amount:    10000,
		Cycle: Cycle{
			Competence:  "2027-01",
			ClosingDate: "2026-12-25",
			DueDate:     "2027-01-05",
		},
	}
}

func TestCardCalendar(t *testing.T) {
	card := fixtureCard()

	cases := []struct {
		purchase string
		closing  string
		due      string
	}{
		{"2026-12-24", "2026-12-25", "2027-01-05"},
		{"2026-12-25", "2027-01-25", "2027-02-05"},
		{"2026-12-26", "2027-01-25", "2027-02-05"},
	}

	for _, item := range cases {
		cycle, err := card.CycleFor(item.purchase)

		if err != nil ||
			cycle.ClosingDate != item.closing ||
			cycle.DueDate != item.due {
			t.Fatalf("%+v: %+v %v", item, cycle, err)
		}
	}

	card.ClosingDay = 31

	cycle, err := card.CycleFor("2028-02-15")

	if err != nil ||
		cycle.ClosingDate != "2028-02-29" ||
		cycle.DueDate != "2028-03-05" {
		t.Fatalf("leap year: %+v %v", cycle, err)
	}

	// ClosingDay=30, DueDay=31 in a 30-day month must not collapse consecutive billing competences.
	shortMonthCard := fixtureCard()
	shortMonthCard.ClosingDay = 30
	shortMonthCard.DueDay = 31
	p := fixturePurchase()
	p.Date = "2026-04-10"
	p.Installments = 2
	items, err := p.Schedule(shortMonthCard)
	if err != nil || len(items) != 2 {
		t.Fatalf("short month schedule failed: %+v %v", items, err)
	}
	if items[0].Cycle.Competence != "2026-04" || items[1].Cycle.Competence != "2026-05" {
		t.Fatalf("short month cycles collapsed: %+v %+v", items[0].Cycle, items[1].Cycle)
	}
}

func TestInstallmentExactness(t *testing.T) {
	purchase := fixturePurchase()

	items, err := purchase.Schedule(fixtureCard())

	if err != nil || len(items) != 3 {
		t.Fatalf("%+v %v", items, err)
	}

	expected := []ledger.Cents{3334, 3333, 3333}
	months := []string{"2027-01", "2027-02", "2027-03"}
	var total ledger.Cents

	for i, item := range items {
		if item.Amount != expected[i] ||
			item.Number != i+1 ||
			item.Cycle.Competence != months[i] {
			t.Fatalf("invalid installment: %+v", item)
		}

		total, err = total.Add(item.Amount)
		if err != nil {
			t.Fatal(err)
		}
	}

	if total != purchase.Amount {
		t.Fatal("installment total differs from purchase")
	}
}

func TestPurchaseDoesNotReduceCash(t *testing.T) {
	purchase := fixturePurchase()

	event, err := purchase.Event(
		fixtureCard(),
		PurchasePosting{
			EventID:            "purchase-event",
			AuthorID:           "author",
			IdempotencyKey:     "purchase-key",
			ExpenseAccountID:   "expenses",
			LiabilityAccountID: "credit-card",
			RecordedAt:         time.Now().UTC(),
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(event.Postings) != 2 ||
		event.Postings[0].AccountID != "expenses" ||
		event.Postings[0].Side != ledger.Debit ||
		event.Postings[1].AccountID != "credit-card" ||
		event.Postings[1].Side != ledger.Credit ||
		event.Postings[1].Amount != purchase.Amount {
		t.Fatalf("invalid postings: %+v", event.Postings)
	}
}

func TestInvoicePaymentDoesNotDuplicateExpense(t *testing.T) {
	bank := ledger.Cents(8000)
	wallet := ledger.Cents(5000)

	accounts := map[string]FundingAccount{
		"bank": {
			ID:        "bank",
			ProfileID: "personal",
			Currency:  "BRL",
			Balance:   &bank,
		},
		"wallet": {
			ID:        "wallet",
			ProfileID: "personal",
			Currency:  "BRL",
			Balance:   &wallet,
		},
	}

	request := PaymentRequest{
		ID:             "payment-event",
		AuthorID:       "author",
		IdempotencyKey: "payment-key",
		Date:           "2027-01-05",
		Sources: []Funding{
			{AccountID: "bank", Amount: 7000},
			{AccountID: "wallet", Amount: 3000},
		},
	}

	result, err := Pay(
		fixtureInvoice(), 0, "credit-card",
		request, accounts, time.Now().UTC(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.After.Status != "paid" ||
		result.After.Outstanding != 0 ||
		len(result.Event.Postings) != 3 ||
		result.Event.Postings[0].AccountID != "credit-card" ||
		result.Event.Postings[0].Side != ledger.Debit {
		t.Fatalf("invalid payment: %+v", result)
	}

	for _, posting := range result.Event.Postings {
		if posting.AccountID == "expenses" {
			t.Fatal("invoice payment duplicated expense")
		}
	}

	request.Sources[1].Amount = 6000

	_, err = Pay(
		fixtureInvoice(), 0, "credit-card",
		request, accounts, time.Now().UTC(),
	)

	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("expected insufficient balance: %v", err)
	}
}

func TestPartialInvoicePayment(t *testing.T) {
	balance := ledger.Cents(10000)

	accounts := map[string]FundingAccount{
		"bank": {
			ID:        "bank",
			ProfileID: "personal",
			Currency:  "BRL",
			Balance:   &balance,
		},
	}

	request := PaymentRequest{
		ID:             "partial",
		AuthorID:       "author",
		IdempotencyKey: "partial-key",
		Date:           "2027-01-05",
		Partial:        true,
		Sources: []Funding{
			{AccountID: "bank", Amount: 4000},
		},
	}

	result, err := Pay(
		fixtureInvoice(), 0, "credit-card",
		request, accounts, time.Now().UTC(),
	)

	if err != nil ||
		result.After.Status != "partial" ||
		result.After.Outstanding != 6000 {
		t.Fatalf("%+v %v", result, err)
	}

	request.Partial = false

	if _, err := Pay(
		fixtureInvoice(), 0, "credit-card",
		request, accounts, time.Now().UTC(),
	); err == nil {
		t.Fatal("implicit partial payment accepted")
	}

	request.Sources[0].Amount = 6000

	result, err = Pay(
		fixtureInvoice(), 4000, "credit-card",
		request, accounts, time.Now().UTC(),
	)

	if err != nil || result.After.Status != "paid" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestCardProfileIsolation(t *testing.T) {
	card := fixtureCard()
	purchase := fixturePurchase()
	purchase.ProfileID = "another-profile"

	if _, err := purchase.Schedule(card); err == nil {
		t.Fatal("cross-profile purchase accepted")
	}

	purchase = fixturePurchase()
	card.Archived = true

	if _, err := purchase.Schedule(card); err == nil {
		t.Fatal("archived card accepted")
	}
}

func TestInvalidCardPurchase(t *testing.T) {
	card := fixtureCard()

	cases := []struct {
		name   string
		change func(*Purchase)
	}{
		{"zero", func(p *Purchase) { p.Amount = 0 }},
		{"negative", func(p *Purchase) { p.Amount = -1 }},
		{"installments", func(p *Purchase) { p.Installments = 0 }},
		{"excessive", func(p *Purchase) { p.Installments = 121 }},
		{"currency", func(p *Purchase) { p.Currency = "USD" }},
		{"date", func(p *Purchase) { p.Date = "2026-02-30" }},
		{"card", func(p *Purchase) { p.CardID = "other" }},
		{"fraction", func(p *Purchase) { p.Amount = 1 }},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			purchase := fixturePurchase()
			item.change(&purchase)

			if _, err := purchase.Schedule(card); err == nil {
				t.Fatal("invalid purchase accepted")
			}
		})
	}
}

func TestInvoiceFundingIsolation(t *testing.T) {
	balance := ledger.Cents(10000)

	account := FundingAccount{
		ID:        "bank",
		ProfileID: "another-profile",
		Currency:  "BRL",
		Balance:   &balance,
	}

	request := PaymentRequest{
		ID:             "event",
		AuthorID:       "author",
		IdempotencyKey: "key",
		Date:           "2027-01-05",
		Sources: []Funding{
			{AccountID: "bank", Amount: 10000},
		},
	}

	accounts := map[string]FundingAccount{"bank": account}

	if _, err := Pay(
		fixtureInvoice(), 0, "credit-card",
		request, accounts, time.Now().UTC(),
	); err == nil {
		t.Fatal("cross-profile funding accepted")
	}

	account.ProfileID = "personal"
	account.Balance = nil
	accounts["bank"] = account

	if _, err := Pay(
		fixtureInvoice(), 0, "credit-card",
		request, accounts, time.Now().UTC(),
	); err == nil {
		t.Fatal("unknown balance accepted")
	}
}
