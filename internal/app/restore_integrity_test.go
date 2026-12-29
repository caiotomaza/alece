package app

import (
	"context"
	"path/filepath"
	"testing"

	"alece/internal/accounts"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/ledger"
	"alece/internal/storage/sqlite"
)

func TestRestoreZipInvalidatesSessionsAndRestoresExactBalances(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "alece.db")

	application, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("open app: %v", err)
	}
	defer application.Close()

	idRepo, err := sqlite.NewIdentityRepository(application.db)
	if err != nil {
		t.Fatalf("identity repo: %v", err)
	}
	if _, err := idRepo.Bootstrap(ctx, identity.Registration{
		DisplayName: "Admin",
		Username:    "admin",
		Email:       "admin@example.com",
		Password:    "SenhaForte!1234",
	}); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	tok, err := idRepo.Login(ctx, "admin", "SenhaForte!1234")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	accRepo := sqlite.NewAccountsRepository(application.db)
	prof, err := accRepo.CreateProfile(ctx, tok, accounts.ProfileInput{
		Name:     "Família",
		Timezone: "America/Sao_Paulo",
	})
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
	opening := ledger.Cents(300000)
	acc, err := accRepo.CreateAccount(ctx, tok, prof.ID, accounts.AccountInput{
		Name:           "Conta Corrente",
		Kind:           accounts.Bank,
		Owner:          "Família",
		Institution:    "Banco Exemplo",
		Currency:       "BRL",
		OpeningBalance: &opening,
		ReferenceDate:  "2026-01-01",
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	// Create backup while balance is 300000 cents.
	backupPath := filepath.Join(t.TempDir(), "snapshot.zip")
	if err := application.BackupZip(ctx, backupPath); err != nil {
		t.Fatalf("BackupZip: %v", err)
	}

	// Mutate state after backup: pay 75000 cents expense -> balance drops to 225000.
	expRepo := sqlite.NewExpensesRepository(application.db)
	exp, err := expRepo.CreateExpense(ctx, tok, prof.ID, expenses.Expense{
		Name:       "Compra Pós-Backup",
		Kind:       expenses.Unexpected,
		Category:   "Optional",
		Amount:     75000,
		Date:       "2026-06-15",
		Competence: "2026-06",
		Currency:   "BRL",
		FundingID:  acc.ID,
	})
	if err != nil {
		t.Fatalf("create expense: %v", err)
	}
	if _, err := expRepo.Settle(ctx, tok, prof.ID, exp.ID, expenses.PaymentRequest{
		IdempotencyKey: "post-backup-pay",
		Date:           "2026-06-15",
		Mode:           expenses.FullPayment,
		Sources:        []expenses.Funding{{AccountID: acc.ID, Amount: 75000}},
	}); err != nil {
		t.Fatalf("settle: %v", err)
	}

	// Restore backup -> old session must be invalidated and balance restored to 300000.
	if _, err := application.RestoreZip(ctx, backupPath); err != nil {
		t.Fatalf("RestoreZip: %v", err)
	}

	restoredIDRepo, err := sqlite.NewIdentityRepository(application.db)
	if err != nil {
		t.Fatalf("restored identity repo: %v", err)
	}
	if _, err := restoredIDRepo.Authenticate(ctx, tok); err == nil {
		t.Fatal("expected pre-restore session token to be invalidated after RestoreZip")
	}

	freshTok, err := restoredIDRepo.Login(ctx, "admin", "SenhaForte!1234")
	if err != nil {
		t.Fatalf("re-login after restore: %v", err)
	}
	restoredAccRepo := sqlite.NewAccountsRepository(application.db)
	balances, err := restoredAccRepo.Balances(ctx, freshTok, prof.ID, "2026-06-30")
	if err != nil {
		t.Fatalf("Balances after restore: %v", err)
	}
	if balances.KnownSubtotal != 300000 {
		t.Fatalf("expected restored balance 300000, got %d", balances.KnownSubtotal)
	}
}
