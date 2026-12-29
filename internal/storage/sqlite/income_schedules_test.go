package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/income"
	"alece/internal/ledger"
)

func TestIncomeSchedulesLifecycle(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "alece.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	idRepo, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatalf("identity repo: %v", err)
	}
	if _, err := idRepo.Bootstrap(ctx, identity.Registration{
		DisplayName: "Pessoa Teste",
		Username:    "pessoa.teste",
		Email:       "pessoa@exemplo.test",
		Password:    "Str0ng!Pass#2026",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	token, err := idRepo.Login(ctx, "pessoa.teste", "Str0ng!Pass#2026")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	accRepo := NewAccountsRepository(db)
	profile, err := accRepo.CreateProfile(ctx, token, accounts.ProfileInput{
		Name:     "Pessoal",
		Timezone: "America/Fortaleza",
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	zero := ledger.Cents(0)
	acc, err := accRepo.CreateAccount(ctx, token, profile.ID, accounts.AccountInput{
		Name:           "Banco Exemplo",
		Kind:           accounts.Bank,
		Owner:          "Pessoa Teste",
		Institution:    "Banco Exemplo",
		Currency:       "BRL",
		ReferenceDate:  "2026-01-01",
		OpeningBalance: &zero,
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	schedRepo := NewIncomeScheduleRepository(db)
	sched, err := schedRepo.Create(ctx, token, profile.ID, IncomeScheduleInput{
		Source:    "Salário Exemplo",
		AccountID: acc.ID,
		Amount:    220000,
		Rule:      "fixed_day",
		StartDate: "2099-02-05",
	})
	if err != nil {
		t.Fatalf("create future schedule: %v", err)
	}

	// Not pending before start date.
	pending, err := schedRepo.Pending(ctx, token, profile.ID, "2026-12-22")
	if err != nil {
		t.Fatalf("pending before start: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending before start date, got %d", len(pending))
	}

	// Pending on start date.
	pending, err = schedRepo.Pending(ctx, token, profile.ID, "2099-02-05")
	if err != nil {
		t.Fatalf("pending on start: %v", err)
	}
	if len(pending) != 1 || pending[0].Competence != "2099-02" || pending[0].DueDate != "2099-02-05" {
		t.Fatalf("unexpected pending on start date: %+v", pending)
	}

	// Skip removes it from pending for that month without crediting ledger.
	if err := schedRepo.Skip(ctx, token, profile.ID, sched.ID, "2099-02"); err == nil {
		t.Fatal("future occurrence accepted")
	}
	if _, err := db.Exec("UPDATE income_schedules SET start_date='2026-11-05' WHERE id=?", sched.ID); err != nil {
		t.Fatal(err)
	}
	if err := schedRepo.Skip(ctx, token, profile.ID, sched.ID, "2026-11"); err != nil {
		t.Fatalf("skip: %v", err)
	}
	pending, err = schedRepo.Pending(ctx, token, profile.ID, "2026-11-05")
	if err != nil {
		t.Fatalf("pending after skip: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending after skip, got %d", len(pending))
	}

	if _, err := schedRepo.Confirm(ctx, token, profile.ID, sched.ID, "2026-11", income.Receipt{EffectiveDate: "2026-11-05", IdempotencyKey: "skipped"}); err == nil {
		t.Fatal("skipped month credited")
	}
	receipt := income.Receipt{EffectiveDate: "2026-12-05", IdempotencyKey: "first"}
	confirm := func() (MovementReceipt, error) {
		return schedRepo.Confirm(ctx, token, profile.ID, sched.ID, "2026-12", receipt)
	}
	if _, err := db.Exec("CREATE TRIGGER fail_resolution BEFORE INSERT ON income_schedule_events BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := confirm(); err == nil {
		t.Fatal("expected rollback")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM income_receipts").Scan(&count); err != nil || count != 0 {
		t.Fatal("partial receipt", err, count)
	}
	if _, err := db.Exec("DROP TRIGGER fail_resolution"); err != nil {
		t.Fatal(err)
	}
	first, err := confirm()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := confirm(); err != nil || again != first {
		t.Fatal("retry", err)
	}
	receipt.Amount = 1
	if _, err := confirm(); err == nil {
		t.Fatal("changed amount")
	}
	receipt.Amount = 0
	receipt.IdempotencyKey = "second"
	if _, err := confirm(); err == nil {
		t.Fatal("duplicate receipt")
	}
	if err := db.QueryRow("SELECT count(*) FROM income_receipts").Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate", err, count)
	}
	// Fifth business day test for Feb 2027 (starts on Mon 2027-02-01 -> 5th business day is 2027-02-05).
	if got := scheduleDueDateForMonth(2027, 2, "fifth_business_day", 1); got != "2027-02-05" {
		t.Fatalf("fifth business day 2027-02 = %s, want 2027-02-05", got)
	}

	// Past schedule can be confirmed and credited immediately.
	pastSched, err := schedRepo.Create(ctx, token, profile.ID, IncomeScheduleInput{
		Source:    "Salário",
		AccountID: acc.ID,
		Amount:    300000,
		Rule:      "once",
		StartDate: "2026-12-01",
	})
	if err != nil {
		t.Fatalf("create past schedule: %v", err)
	}
	pending, err = schedRepo.Pending(ctx, token, profile.ID, "2026-12-22")
	if err != nil || len(pending) != 1 {
		t.Fatalf("expected 1 pending past schedule, got %d (err=%v)", len(pending), err)
	}
	if _, err := schedRepo.Confirm(ctx, token, profile.ID, pastSched.ID, "2026-12", income.Receipt{
		EffectiveDate:  "2026-12-01",
		IdempotencyKey: "confirm-past-1",
	}); err != nil {
		t.Fatalf("confirm past schedule: %v", err)
	}
	pending, err = schedRepo.Pending(ctx, token, profile.ID, "2026-12-22")
	if err != nil || len(pending) != 0 {
		t.Fatalf("expected 0 pending after confirm, got %d (err=%v)", len(pending), err)
	}
}
