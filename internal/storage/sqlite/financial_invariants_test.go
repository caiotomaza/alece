package sqlite

import (
	"context"
	"testing"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/ledger"
)

func TestIdempotencySameAndDivergentPayloads(t *testing.T) {
	ctx := context.Background()
	_, accRepo, expRepo, _, _, _, tok, profID, accID := setupAuditFixFixture(t)

	exp, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Energia",
		Kind:       expenses.Predictable,
		Category:   "Essential",
		Amount:     25000,
		Date:       "2026-06-10",
		Competence: "2026-06",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create expense: %v", err)
	}

	req := expenses.PaymentRequest{
		IdempotencyKey: "idem-energia-001",
		Date:           "2026-06-10",
		Mode:           expenses.PartialPayment,
		Sources:        []expenses.Funding{{AccountID: accID, Amount: 10000}},
	}
	first, err := expRepo.Settle(ctx, tok, profID, exp.ID, req)
	if err != nil {
		t.Fatalf("first settle: %v", err)
	}

	// Exact replay with same idempotency key must succeed once without double debiting.
	replay, err := expRepo.Settle(ctx, tok, profID, exp.ID, req)
	if err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if replay.EventID != first.EventID || replay.Amount != first.Amount {
		t.Fatalf("replay diverged: got %+v, want %+v", replay, first)
	}

	// Same idempotency key with divergent amount must be rejected.
	divergent := req
	divergent.Sources = []expenses.Funding{{AccountID: accID, Amount: 15000}}
	if _, err := expRepo.Settle(ctx, tok, profID, exp.ID, divergent); err == nil {
		t.Fatal("expected error for divergent payload with reused idempotency key")
	}

	balances, err := accRepo.Balances(ctx, tok, profID, "2026-06-30")
	if err != nil {
		t.Fatalf("Balances: %v", err)
	}
	if balances.KnownSubtotal != 90000 {
		t.Fatalf("expected single debit (90000), got %d", balances.KnownSubtotal)
	}
}

func TestGroupedPaymentAtomicRollbackOnLastItemFailure(t *testing.T) {
	ctx := context.Background()
	_, accRepo, expRepo, _, _, _, tok, profID, accID := setupAuditFixFixture(t)

	exp1, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Aluguel Parte 1",
		Kind:       expenses.Predictable,
		Category:   "Essential",
		Amount:     60000,
		Date:       "2026-06-05",
		Competence: "2026-06",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create exp1: %v", err)
	}
	exp2, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Aluguel Parte 2",
		Kind:       expenses.Predictable,
		Category:   "Essential",
		Amount:     60000,
		Date:       "2026-06-05",
		Competence: "2026-06",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create exp2: %v", err)
	}

	// Account has 100000 cents; first expense (60000) fits, second (60000) fails insufficient balance.
	_, err = expRepo.SettleGroup(ctx, tok, profID, []PaymentItem{
		{
			ID: exp1.ID,
			Payment: expenses.PaymentRequest{
				IdempotencyKey: "grp-1",
				Date:           "2026-06-05",
				Mode:           expenses.FullPayment,
				Sources:        []expenses.Funding{{AccountID: accID, Amount: 60000}},
			},
		},
		{
			ID: exp2.ID,
			Payment: expenses.PaymentRequest{
				IdempotencyKey: "grp-2",
				Date:           "2026-06-05",
				Mode:           expenses.FullPayment,
				Sources:        []expenses.Funding{{AccountID: accID, Amount: 60000}},
			},
		},
	})
	if err == nil {
		t.Fatal("expected grouped payment to fail when last item exceeds balance")
	}

	// Entire operation must roll back: balance remains 100000 and exp1 stays completely unpaid.
	balances, err := accRepo.Balances(ctx, tok, profID, "2026-06-30")
	if err != nil {
		t.Fatalf("Balances: %v", err)
	}
	if balances.KnownSubtotal != 100000 {
		t.Fatalf("expected atomic rollback to keep balance 100000, got %d", balances.KnownSubtotal)
	}
	pos1, err := expRepo.Position(ctx, tok, profID, exp1.ID)
	if err != nil {
		t.Fatalf("Position exp1: %v", err)
	}
	if pos1.Settled != 0 || pos1.Outstanding != 60000 {
		t.Fatalf("expected exp1 to remain unpaid after rollback, got %+v", pos1)
	}
}

func TestInternalTransferPreservesNetWorthWithoutIncome(t *testing.T) {
	ctx := context.Background()
	_, accRepo, _, finRepo, _, movRepo, tok, profID, accA := setupAuditFixFixture(t)

	openingB := ledger.Cents(25000)
	accB, err := accRepo.CreateAccount(ctx, tok, profID, accounts.AccountInput{
		Name:           "Conta Secundária",
		Kind:           accounts.Bank,
		Owner:          "Pessoal",
		Institution:    "Banco Secundário",
		Currency:       "BRL",
		OpeningBalance: &openingB,
		ReferenceDate:  "2026-01-01",
	})
	if err != nil {
		t.Fatalf("create accB: %v", err)
	}

	if _, err := movRepo.Transfer(ctx, tok, profID, accounts.Transfer{
		FromAccountID:  accA,
		ToAccountID:    accB.ID,
		Amount:         40000,
		EffectiveDate:  "2026-06-12",
		IdempotencyKey: "xfer-001",
	}); err != nil {
		t.Fatalf("transfer: %v", err)
	}

	balances, err := accRepo.Balances(ctx, tok, profID, "2026-06-30")
	if err != nil {
		t.Fatalf("Balances: %v", err)
	}
	if balances.KnownSubtotal != 125000 {
		t.Fatalf("net worth must stay 125000, got %d", balances.KnownSubtotal)
	}
	byID := map[string]ledger.Cents{}
	for _, b := range balances.Accounts {
		if b.Amount != nil {
			byID[b.AccountID] = *b.Amount
		}
	}
	if byID[accA] != 60000 || byID[accB.ID] != 65000 {
		t.Fatalf("unexpected account balances after transfer: A=%d B=%d", byID[accA], byID[accB.ID])
	}

	summary, err := finRepo.MonthlySummary(ctx, tok, profID, "2026-06")
	if err != nil {
		t.Fatalf("MonthlySummary: %v", err)
	}
	if summary.PlannedIncomeReceived != 0 || summary.CashIncome != 0 {
		t.Fatalf("internal transfer must not generate income, got comp=%d cash=%d", summary.PlannedIncomeReceived, summary.CashIncome)
	}
}
