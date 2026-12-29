package expenses

import (
	"errors"
	"testing"
	"time"

	"alece/internal/ledger"
)

func fixture() (Expense, PaymentRequest, map[string]FundingAccount) {
	bank := ledger.Cents(10000)
	wallet := ledger.Cents(8000)

	expense := Expense{
		ID:         "expense-1",
		ProfileID:  "profile-1",
		Name:       "Despesa de teste",
		Kind:       Unexpected,
		Amount:     12000,
		Date:       "2026-12-21",
		Competence: "2026-12",
		Currency:   "BRL",
	}

	request := PaymentRequest{
		ID:             "payment-1",
		AuthorID:       "user-1",
		IdempotencyKey: "key-1",
		Date:           "2026-12-21",
		Mode:           FullPayment,
		Sources: []Funding{
			{"bank", 7000},
			{"wallet", 5000},
		},
	}

	accounts := map[string]FundingAccount{
		"bank": {
			ID:        "bank",
			ProfileID: "profile-1",
			Currency:  "BRL",
			Balance:   &bank,
		},
		"wallet": {
			ID:        "wallet",
			ProfileID: "profile-1",
			Currency:  "BRL",
			Balance:   &wallet,
		},
	}

	return expense, request, accounts
}

func TestFullSplitSettlement(t *testing.T) {
	expense, request, accounts := fixture()

	result, err := Settle(
		expense, 0, "expense-ledger",
		request, accounts, time.Now(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.After.Status != Paid ||
		result.After.Outstanding != 0 ||
		result.After.Settled != 12000 {
		t.Fatalf("invalid position: %+v", result.After)
	}

	if len(result.Event.Postings) != 3 {
		t.Fatal("expected three postings")
	}

	if result.Event.Postings[0].Amount != 12000 ||
		result.Event.Postings[1].Amount != 7000 ||
		result.Event.Postings[2].Amount != 5000 {
		t.Fatal("incorrect split")
	}

	if err := result.Event.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPartialSettlement(t *testing.T) {
	expense, request, accounts := fixture()

	request.Mode = PartialPayment
	request.Sources = request.Sources[:1]

	result, err := Settle(
		expense, 0, "expense-ledger",
		request, accounts, time.Now(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.After.Status != Partial ||
		result.After.Outstanding != 5000 {
		t.Fatalf("invalid position: %+v", result.After)
	}

	request.Mode = FullPayment
	request.ID = "payment-2"
	request.IdempotencyKey = "key-2"
	request.Sources = []Funding{{"wallet", 5000}}

	final, err := Settle(
		expense, result.After.Settled,
		"expense-ledger",
		request, accounts, time.Now(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if final.After.Status != Paid {
		t.Fatal("expense not paid")
	}
}

func TestSettlementRejections(t *testing.T) {
	tests := []struct {
		name     string
		change   func(*Expense, *PaymentRequest, map[string]FundingAccount)
		expected error
	}{
		{
			"insufficient second account",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				account := a["wallet"]
				balance := ledger.Cents(4999)
				account.Balance = &balance
				a["wallet"] = account
			},
			ErrInsufficientBalance,
		},
		{
			"unknown balance",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				account := a["wallet"]
				account.Balance = nil
				a["wallet"] = account
			},
			ErrUnknownBalance,
		},
		{
			"other profile",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				account := a["wallet"]
				account.ProfileID = "profile-2"
				a["wallet"] = account
			},
			ErrAccountUnavailable,
		},
		{
			"archived account",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				account := a["wallet"]
				account.Archived = true
				a["wallet"] = account
			},
			ErrAccountUnavailable,
		},
		{
			"duplicate account",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				r.Sources[1].AccountID = "bank"
			},
			ErrInvalidPayment,
		},
		{
			"negative amount",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				r.Sources[1].Amount = -5000
			},
			ErrInvalidPayment,
		},
		{
			"implicit partial",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				r.Sources = r.Sources[:1]
			},
			ErrInvalidPayment,
		},
		{
			"partial equals full",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				r.Mode = PartialPayment
			},
			ErrInvalidPayment,
		},
		{
			"overpayment",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				r.Sources[1].Amount = 5001
			},
			ErrInvalidPayment,
		},
		{
			"invalid date",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				r.Date = "2026-02-30"
			},
			ErrInvalidPayment,
		},
		{
			"different currency",
			func(e *Expense, r *PaymentRequest, a map[string]FundingAccount) {
				account := a["wallet"]
				account.Currency = "USD"
				a["wallet"] = account
			},
			ErrAccountUnavailable,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			expense, request, accounts := fixture()
			tc.change(&expense, &request, accounts)

			result, err := Settle(
				expense, 0, "expense-ledger",
				request, accounts, time.Now(),
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if len(result.Event.Postings) != 0 {
				t.Fatal("failed settlement returned postings")
			}
		})
	}
}

func TestAlreadyPaid(t *testing.T) {
	expense, request, accounts := fixture()

	_, err := Settle(
		expense, expense.Amount, "expense-ledger",
		request, accounts, time.Now(),
	)

	if !errors.Is(err, ErrAlreadyPaid) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExpensePosition(t *testing.T) {
	expense, _, _ := fixture()

	cases := []struct {
		settled     ledger.Cents
		outstanding ledger.Cents
		status      Status
	}{
		{0, 12000, Pending},
		{7000, 5000, Partial},
		{12000, 0, Paid},
		{5000, 7000, Partial},
		{0, 12000, Pending},
	}

	for _, tc := range cases {
		result, err := expense.Position(tc.settled)

		if err != nil {
			t.Fatal(err)
		}

		if result.Status != tc.status ||
			result.Outstanding != tc.outstanding {
			t.Fatalf("incorrect position: %+v", result)
		}
	}
}

func TestInvalidExpense(t *testing.T) {
	expense, _, _ := fixture()
	expense.Amount = 0

	if !errors.Is(expense.Validate(), ErrInvalidExpense) {
		t.Fatal("zero expense accepted")
	}
}

func TestInvalidSettledAmount(t *testing.T) {
	expense, _, _ := fixture()

	for _, amount := range []ledger.Cents{-1, 12001} {
		_, err := expense.Position(amount)

		if !errors.Is(err, ErrInvalidPayment) {
			t.Fatalf("invalid settled amount accepted: %v", amount)
		}
	}
}
