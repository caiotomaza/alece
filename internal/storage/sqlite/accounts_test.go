package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/ledger"
)

func TestFinancialAccountLifecycle(t *testing.T) {
	ctx := context.Background()

	db, err := Open(ctx, filepath.Join(t.TempDir(), "alece.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	identities, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	_, err = identities.Bootstrap(ctx, identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.test",
		Password:    "synthetic-test-password",
	})
	if err != nil {
		t.Fatal(err)
	}

	admin, err := identities.Login(
		ctx, "admin", "synthetic-test-password",
	)
	if err != nil {
		t.Fatal(err)
	}

	commonUser, err := identities.CreateUser(
		ctx, admin, identity.Registration{
			DisplayName: "Common",
			Username:    "common",
			Email:       "common@example.test",
			Password:    "synthetic-common-password",
		}, identity.Common,
	)
	if err != nil {
		t.Fatal(err)
	}

	common, err := identities.Login(
		ctx, "common", "synthetic-common-password",
	)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewAccountsRepository(db)

	profileInput := accounts.ProfileInput{
		Name:     "Personal",
		Timezone: "America/Fortaleza",
	}

	p, err := repo.CreateProfile(ctx, admin, profileInput)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.CreateProfile(ctx, common, profileInput); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("common created profile: %v", err)
	}

	if err := repo.ArchiveProfile(ctx, admin, p.ID); !errors.Is(err, accounts.ErrLastProfile) {
		t.Fatalf("last profile protection: %v", err)
	}

	p2, err := repo.CreateProfile(ctx, admin, profileInput)
	if err != nil {
		t.Fatal(err)
	}

	profiles, err := repo.ListProfiles(ctx, common, false)
	if err != nil || len(profiles) != 0 {
		t.Fatalf("unauthorized profiles: %v %v", profiles, err)
	}

	amount := ledger.Cents(12000)

	input := accounts.AccountInput{
		Name:           "Bank",
		Kind:           accounts.Bank,
		Owner:          "Personal",
		Institution:    "Synthetic Bank",
		Currency:       "BRL",
		OpeningBalance: &amount,
		ReferenceDate:  "2026-12-21",
	}

	if _, err := repo.CreateAccount(ctx, common, p.ID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("unauthorized account creation: %v", err)
	}

	a, err := repo.CreateAccount(ctx, admin, p.ID, input)
	if err != nil {
		t.Fatal(err)
	}

	balance, err := NewLedgerRepository(db).Balance(ctx, p.ID, a.ID)
	if err != nil || balance != amount {
		t.Fatalf("opening balance: %v %v", balance, err)
	}

	input.Name = "Unknown wallet"
	input.Kind = accounts.Cash
	input.Institution = ""
	input.OpeningBalance = nil

	unknown, err := repo.CreateAccount(ctx, admin, p.ID, input)
	if err != nil {
		t.Fatal(err)
	}

	zero := ledger.Cents(0)
	input.Name = "Empty wallet"
	input.OpeningBalance = &zero

	empty, err := repo.CreateAccount(ctx, admin, p.ID, input)
	if err != nil {
		t.Fatal(err)
	}

	negative := ledger.Cents(-7000)
	input.Name = "Negative balance"
	input.OpeningBalance = &negative

	debt, err := repo.CreateAccount(ctx, admin, p.ID, input)
	if err != nil {
		t.Fatal(err)
	}

	balance, err = NewLedgerRepository(db).Balance(ctx, p.ID, debt.ID)
	if err != nil || balance != negative {
		t.Fatalf("negative opening: %v %v", balance, err)
	}

	err = identities.SetPermissions(ctx, admin,
		commonUser.ID, p.ID, identity.Permissions{View: true})
	if err != nil {
		t.Fatal(err)
	}

	list, err := repo.ListAccounts(ctx, common, p.ID, false)
	if err != nil || len(list) != 4 {
		t.Fatalf("account listing: %v %v", list, err)
	}

	for _, item := range list {
		if item.ID == unknown.ID && item.OpeningBalance != nil {
			t.Fatal("unknown balance converted to zero")
		}
		if item.ID == empty.ID &&
			(item.OpeningBalance == nil || *item.OpeningBalance != 0) {
			t.Fatal("zero balance converted to unknown")
		}
	}

	if _, err := repo.ListAccounts(ctx, common, p2.ID, false); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-profile access: %v", err)
	}

	update := accounts.AccountUpdate{
		Name:        "Updated bank",
		Owner:       "Personal",
		Institution: "Synthetic Bank",
	}

	if err := repo.UpdateAccount(ctx, common, p.ID, a.ID, update); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("view-only update: %v", err)
	}

	err = identities.SetPermissions(ctx, admin,
		commonUser.ID, p.ID,
		identity.Permissions{View: true, Edit: true})
	if err != nil {
		t.Fatal(err)
	}

	if err := repo.UpdateAccount(ctx, common, p.ID, a.ID, update); err != nil {
		t.Fatal(err)
	}

	if err := repo.ArchiveAccount(ctx, common, p.ID, a.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("edit permission allowed archive: %v", err)
	}

	if err := repo.ArchiveAccount(ctx, admin, p.ID, a.ID); err != nil {
		t.Fatal(err)
	}

	list, err = repo.ListAccounts(ctx, admin, p.ID, false)
	if err != nil || len(list) != 3 {
		t.Fatalf("archive filtering: %v %v", list, err)
	}

	balance, err = NewLedgerRepository(db).Balance(ctx, p.ID, a.ID)
	if err != nil || balance != amount {
		t.Fatalf("archive changed ledger: %v %v", balance, err)
	}

	err = identities.SetPermissions(ctx, admin,
		commonUser.ID, p.ID, identity.Permissions{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.ListAccounts(ctx, common, p.ID, false); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("permission revocation: %v", err)
	}

	if err := repo.ArchiveProfile(ctx, admin, p.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.CreateAccount(ctx, admin, p.ID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("archived profile accepted account: %v", err)
	}

	list, err = repo.ListAccounts(ctx, admin, p.ID, true)
	if err != nil || len(list) != 4 {
		t.Fatalf("archived history: %v %v", list, err)
	}

	var auditCount int
	err = db.QueryRowContext(ctx, `
        SELECT count(*) FROM financial_management_audit
    `).Scan(&auditCount)

	if err != nil || auditCount != 9 {
		t.Fatalf("management audit: %d %v", auditCount, err)
	}

	if _, err := db.ExecContext(ctx, `
        DELETE FROM financial_management_audit
    `); err == nil {
		t.Fatal("audit deletion was allowed")
	}
}

func TestUpdateAccountAdjustsBalance(t *testing.T) {
	ctx := context.Background()

	db, err := Open(ctx, filepath.Join(t.TempDir(), "alece.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	identities, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	_, err = identities.Bootstrap(ctx, identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.test",
		Password:    "synthetic-test-password",
	})
	if err != nil {
		t.Fatal(err)
	}

	admin, err := identities.Login(ctx, "admin", "synthetic-test-password")
	if err != nil {
		t.Fatal(err)
	}

	repo := NewAccountsRepository(db)

	p, err := repo.CreateProfile(ctx, admin, accounts.ProfileInput{
		Name:     "Principal",
		Timezone: "America/Fortaleza",
	})
	if err != nil {
		t.Fatal(err)
	}

	initial := ledger.Cents(10000)
	acc, err := repo.CreateAccount(ctx, admin, p.ID, accounts.AccountInput{
		Name:           "Banco Exemplo",
		Kind:           accounts.Bank,
		Owner:          "Titular",
		Institution:    "Banco Exemplo",
		Currency:       "BRL",
		OpeningBalance: &initial,
		ReferenceDate:  "2026-01-10",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Increase balance and rename
	up := ledger.Cents(25050)
	if err := repo.UpdateAccount(ctx, admin, p.ID, acc.ID, accounts.AccountUpdate{
		Name:          "Banco Renomeado",
		Owner:         "Titular",
		Institution:   "Banco Renomeado",
		BalanceCents:  &up,
		ReferenceDate: "2026-01-15",
	}); err != nil {
		t.Fatal(err)
	}
	summary, err := repo.Balances(ctx, admin, p.ID, "2026-01-15")
	if err != nil || summary.Total == nil || *summary.Total != up {
		t.Fatalf("expected balance %d, got %+v err=%v", up, summary, err)
	}

	// Decrease balance (including negative)
	down := ledger.Cents(-4500)
	if err := repo.UpdateAccount(ctx, admin, p.ID, acc.ID, accounts.AccountUpdate{
		Name:          "Banco Renomeado",
		Owner:         "Titular",
		Institution:   "Banco Renomeado",
		BalanceCents:  &down,
		ReferenceDate: "2026-01-20",
	}); err != nil {
		t.Fatal(err)
	}
	summary, err = repo.Balances(ctx, admin, p.ID, "2026-01-20")
	if err != nil || summary.Total == nil || *summary.Total != down {
		t.Fatalf("expected balance %d, got %+v err=%v", down, summary, err)
	}
}
