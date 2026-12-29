package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func setupAuditFixFixture(t *testing.T) (*IdentityRepository, *AccountsRepository, *ExpensesRepository, *FinanceRepository, *IncomeScheduleRepository, *MovementsRepository, string, string, string) {
	t.Helper()
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "audit-fixes.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	idRepo, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatalf("identity repo: %v", err)
	}
	if _, err := idRepo.Bootstrap(ctx, identity.Registration{
		DisplayName: "Admin Teste",
		Username:    "admin",
		Email:       "admin@example.com",
		Password:    "SenhaForte123!",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	adminTok, err := idRepo.Login(ctx, "admin", "SenhaForte123!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	accRepo := NewAccountsRepository(db)
	prof, err := accRepo.CreateProfile(ctx, adminTok, accounts.ProfileInput{
		Name:     "Pessoal",
		Timezone: "America/Sao_Paulo",
	})
	if err != nil {
		t.Fatalf("profile: %v", err)
	}

	opening := ledger.Cents(100000)
	acc, err := accRepo.CreateAccount(ctx, adminTok, prof.ID, accounts.AccountInput{
		Name:           "Conta Principal",
		Kind:           accounts.Bank,
		Owner:          "Pessoal",
		Institution:    "Banco Teste",
		Currency:       "BRL",
		OpeningBalance: &opening,
		ReferenceDate:  "2026-01-01",
	})
	if err != nil {
		t.Fatalf("account: %v", err)
	}

	return idRepo, accRepo, NewExpensesRepository(db), NewFinanceRepository(db), NewIncomeScheduleRepository(db), NewMovementsRepository(db), adminTok, prof.ID, acc.ID
}

// GO-P0-1: ApplyExpenseOffset must never lower amount_cents below already-settled amount or corrupt MonthlySummary.
func TestApplyExpenseOffsetPreservesSettledInvariant(t *testing.T) {
	ctx := context.Background()
	_, _, expRepo, finRepo, _, _, tok, profID, accID := setupAuditFixFixture(t)

	exp, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Combustível",
		Kind:       expenses.Predictable,
		Category:   "Essential",
		Amount:     50000,
		Date:       "2026-05-10",
		Competence: "2026-05",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create expense: %v", err)
	}

	if _, err := expRepo.Settle(ctx, tok, profID, exp.ID, expenses.PaymentRequest{
		IdempotencyKey: "pay-comb-1",
		Date:           "2026-05-10",
		Mode:           expenses.FullPayment,
		Sources:        []expenses.Funding{{AccountID: accID, Amount: 50000}},
	}); err != nil {
		t.Fatalf("settle: %v", err)
	}

	// Offset on fully settled expense must keep amount_cents >= alreadySettled (50000).
	if err := finRepo.ApplyExpenseOffset(ctx, tok, profID, "2026-05", "Combustível", 10000); err != nil {
		t.Fatalf("ApplyExpenseOffset: %v", err)
	}

	summary, err := expRepo.MonthlySummary(ctx, tok, profID, "2026-05")
	if err != nil {
		t.Fatalf("MonthlySummary corrupted after offset: %v", err)
	}
	if len(summary.Entries) != 1 || summary.Entries[0].Expense.Amount != 50000 {
		t.Fatalf("unexpected entry after offset: %+v", summary.Entries)
	}

	// Offset exceeding unpaid expense must floor at 1 cent (respecting CHECK(amount_cents > 0)).
	unpaid, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Internet",
		Kind:       expenses.Predictable,
		Category:   "Essential",
		Amount:     10000,
		Date:       "2026-05-15",
		Competence: "2026-05",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create unpaid: %v", err)
	}
	if err := finRepo.ApplyExpenseOffset(ctx, tok, profID, "2026-05", "Internet", 25000); err != nil {
		t.Fatalf("ApplyExpenseOffset unpaid: %v", err)
	}
	pos, err := expRepo.Position(ctx, tok, profID, unpaid.ID)
	if err != nil {
		t.Fatalf("Position: %v", err)
	}
	if pos.Amount != 1 {
		t.Fatalf("expected floor 1 cent, got %d", pos.Amount)
	}
}

// GO-P1-1: Converting a Predictable series expense to Unexpected must keep it visible and consistent.
func TestChangePredictableToUnexpectedRemainsVisible(t *testing.T) {
	ctx := context.Background()
	_, _, expRepo, finRepo, _, _, tok, profID, accID := setupAuditFixFixture(t)

	exp, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Academia",
		Kind:       expenses.Predictable,
		Category:   "Optional",
		Amount:     12000,
		Date:       "2026-05-05",
		Competence: "2026-05",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := expRepo.Settle(ctx, tok, profID, exp.ID, expenses.PaymentRequest{
		IdempotencyKey: "pay-acad-1",
		Date:           "2026-05-05",
		Mode:           expenses.FullPayment,
		Sources:        []expenses.Funding{{AccountID: accID, Amount: 12000}},
	}); err != nil {
		t.Fatalf("settle: %v", err)
	}

	next := expenses.Expense{
		Name:      "Academia",
		Kind:      expenses.Unexpected,
		Amount:    12000,
		Currency:  "BRL",
		FundingID: accID,
	}
	if err := expRepo.Change(ctx, tok, profID, exp.ID, "2026-05", &next); err != nil {
		t.Fatalf("change to unexpected: %v", err)
	}

	sum, err := expRepo.MonthlySummary(ctx, tok, profID, "2026-05")
	if err != nil {
		t.Fatalf("MonthlySummary: %v", err)
	}
	if len(sum.Entries) != 1 || sum.Entries[0].Expense.Kind != expenses.Unexpected {
		t.Fatalf("expense vanished or wrong kind after conversion: %+v", sum.Entries)
	}
	finSum, err := finRepo.MonthlySummary(ctx, tok, profID, "2026-05")
	if err != nil {
		t.Fatalf("FinanceRepository.MonthlySummary: %v", err)
	}
	if finSum.DirectOutstanding < 0 {
		t.Fatalf("negative DirectOutstanding after conversion: %d", finSum.DirectOutstanding)
	}
}

// GO-P1-2 & GO-P1-8: Deleting a Predictable series expense with reversed payment hides it,
// and FindUnpaidExpenseByName ignores reversed payments.
func TestDeleteSeriesExpenseAfterReversalAndFindUnpaid(t *testing.T) {
	ctx := context.Background()
	_, _, expRepo, finRepo, _, movRepo, tok, profID, accID := setupAuditFixFixture(t)

	exp, err := expRepo.CreateExpense(ctx, tok, profID, expenses.Expense{
		Name:       "Energia",
		Kind:       expenses.Predictable,
		Category:   "Essential",
		Amount:     20000,
		Date:       "2026-05-08",
		Competence: "2026-05",
		Currency:   "BRL",
		FundingID:  accID,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	receipt, err := expRepo.Settle(ctx, tok, profID, exp.ID, expenses.PaymentRequest{
		IdempotencyKey: "pay-energia-1",
		Date:           "2026-05-08",
		Mode:           expenses.FullPayment,
		Sources:        []expenses.Funding{{AccountID: accID, Amount: 20000}},
	})
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if _, err := movRepo.ReverseMovement(ctx, tok, profID, receipt.EventID, "rev-energia-1", "2026-05-08"); err != nil {
		t.Fatalf("reverse: %v", err)
	}

	// GO-P1-8: FindUnpaidExpenseByName must see remaining=20000 after reversal.
	foundID, rem, err := finRepo.FindUnpaidExpenseByName(ctx, tok, profID, "2026-05", "Energia")
	if err != nil {
		t.Fatalf("FindUnpaidExpenseByName: %v", err)
	}
	if foundID != exp.ID || rem != 20000 {
		t.Fatalf("expected (%s, 20000), got (%s, %d)", exp.ID, foundID, rem)
	}

	// GO-P1-2: Deleting the series expense after reversal must hide it from MonthlySummary.
	if err := expRepo.Change(ctx, tok, profID, exp.ID, "2026-05", nil); err != nil {
		t.Fatalf("delete after reversal: %v", err)
	}
	sum, err := expRepo.MonthlySummary(ctx, tok, profID, "2026-05")
	if err != nil {
		t.Fatalf("MonthlySummary: %v", err)
	}
	if len(sum.Entries) != 0 {
		t.Fatalf("expected 0 entries after deleting reversed series expense, got %d", len(sum.Entries))
	}
}

// GO-P1-6 & GO-P1-7: IncomeScheduleRepository.Delete requires Delete permission,
// and ImportContext loads active income schedules from `source`.
func TestIncomeScheduleDeletePermissionAndImportContext(t *testing.T) {
	ctx := context.Background()
	idRepo, _, _, finRepo, schedRepo, _, adminTok, profID, accID := setupAuditFixFixture(t)

	sched, err := schedRepo.Create(ctx, adminTok, profID, IncomeScheduleInput{
		Source:    "Salário Mensal",
		AccountID: accID,
		Amount:    500000,
		Rule:      "fixed_day",
		StartDate: "2026-01-05",
	})
	if err != nil {
		t.Fatalf("create schedule: %v", err)
	}

	// GO-P1-7: ImportContext must include active income schedules.
	importCtx, _, err := finRepo.ImportContext(ctx, adminTok, profID)
	if err != nil {
		t.Fatalf("ImportContext: %v", err)
	}
	if len(importCtx.Incomes) != 1 || importCtx.Incomes[0].Name != "Salário Mensal" {
		t.Fatalf("expected Salário Mensal in ImportContext.Incomes, got %+v", importCtx.Incomes)
	}

	// GO-P1-6: Common user with View+Edit (no Delete) must be denied Delete.
	editor, err := idRepo.CreateUser(ctx, adminTok, identity.Registration{
		DisplayName: "Editor",
		Username:    "editor",
		Email:       "editor@example.com",
		Password:    "SenhaForte123!",
	}, identity.Common)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := idRepo.SetPermissions(ctx, adminTok, editor.ID, profID, identity.Permissions{
		View:   true,
		Edit:   true,
		Delete: false,
	}); err != nil {
		t.Fatalf("set permissions: %v", err)
	}
	editorTok, err := idRepo.Login(ctx, "editor", "SenhaForte123!")
	if err != nil {
		t.Fatalf("editor login: %v", err)
	}
	if err := schedRepo.Delete(ctx, editorTok, profID, sched.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for Edit-only user deleting schedule, got %v", err)
	}
	if err := schedRepo.Delete(ctx, adminTok, profID, sched.ID); err != nil {
		t.Fatalf("expected admin delete to succeed, got %v", err)
	}
}
