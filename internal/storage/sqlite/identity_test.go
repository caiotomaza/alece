package sqlite

import (
	"context"
	"errors"
	"testing"

	"alece/internal/identity"
)

func TestIdentityLifecycle(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	repo, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatal(err)
	}

	input := identity.Registration{
		DisplayName: "Test Administrator",
		Username:    "admin",
		Email:       "admin@example.invalid",
		Password:    "synthetic administrator password",
	}

	admin, err := repo.Bootstrap(ctx, input)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Bootstrap(ctx, input); !errors.Is(err, identity.ErrInitialized) {
		t.Fatalf("bootstrap repeated: %v", err)
	}

	token, err := repo.Login(ctx, "ADMIN", input.Password)
	if err != nil {
		t.Fatal(err)
	}

	emailToken, err := repo.Login(ctx, input.Email, input.Password)
	if err != nil {
		t.Fatal(err)
	}

	user, err := repo.Authenticate(ctx, emailToken)
	if err != nil || user.ID != admin.ID {
		t.Fatal("email and username identities differ")
	}

	if _, err := repo.Login(ctx, "admin", "wrong"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("invalid password accepted")
	}

	if _, err := repo.Login(ctx, "unknown", "wrong"); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("unexpected unknown-user response")
	}

	commonInput := identity.Registration{
		DisplayName: "Test Common",
		Username:    "common",
		Email:       "common@example.invalid",
		Password:    "synthetic common password",
	}

	common, err := repo.CreateUser(
		ctx, token, commonInput, identity.Common,
	)
	if err != nil {
		t.Fatal(err)
	}

	commonToken, err := repo.Login(
		ctx, commonInput.Username, commonInput.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
        INSERT INTO profiles(id,name,timezone,created_at)
        VALUES ('p1','Family','America/Fortaleza',
                '2026-12-21T00:00:00Z'),
               ('p2','Other','America/Fortaleza',
                '2026-12-21T00:00:00Z')
    `)
	if err != nil {
		t.Fatal(err)
	}

	for _, profile := range []string{"p1", "p2"} {
		for _, action := range []identity.Action{
			identity.View, identity.Edit, identity.Delete,
		} {
			if err := repo.Authorize(
				ctx, token, profile, action,
			); err != nil {
				t.Fatal("administrator access denied", err)
			}

			if err := repo.Authorize(
				ctx, commonToken, profile, action,
			); !errors.Is(err, identity.ErrForbidden) {
				t.Fatal("common user has implicit access")
			}
		}
	}

	permission := identity.Permissions{View: true, Edit: true}

	if err := repo.SetPermissions(
		ctx, commonToken, common.ID, "p1", permission,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("common user managed permissions")
	}

	if err := repo.SetPermissions(
		ctx, token, admin.ID, "p1", permission,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("administrator permissions modified")
	}

	if err := repo.SetPermissions(
		ctx, token, common.ID, "p1", permission,
	); err != nil {
		t.Fatal(err)
	}

	if err := repo.Authorize(
		ctx, commonToken, "p1", identity.Edit,
	); err != nil {
		t.Fatal(err)
	}

	if err := repo.Authorize(
		ctx, commonToken, "p1", identity.Delete,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("edit granted delete")
	}

	if err := repo.Authorize(
		ctx, commonToken, "p2", identity.View,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("cross-profile access")
	}

	if err := repo.SetPermissions(
		ctx, token, common.ID, "p1", identity.Permissions{},
	); err != nil {
		t.Fatal(err)
	}

	if err := repo.Authorize(
		ctx, commonToken, "p1", identity.View,
	); !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("revocation did not affect active session")
	}

	if _, err := db.ExecContext(ctx, `
        UPDATE users SET role='common' WHERE id=?
    `, admin.ID); err == nil {
		t.Fatal("last administrator demoted")
	}

	if _, err := db.ExecContext(ctx, `
        UPDATE users SET disabled_at='disabled' WHERE id=?
    `, admin.ID); err == nil {
		t.Fatal("last administrator disabled")
	}

	var storedToken, storedPassword string

	if err := db.QueryRowContext(ctx, `
        SELECT token_hash FROM sessions WHERE user_id=?
        LIMIT 1
    `, admin.ID).Scan(&storedToken); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(ctx, `
        SELECT password_hash FROM users WHERE id=?
    `, admin.ID).Scan(&storedPassword); err != nil {
		t.Fatal(err)
	}

	if storedToken == token ||
		storedToken == emailToken ||
		storedPassword == input.Password {
		t.Fatal("plaintext credential stored")
	}

	if err := repo.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Authenticate(ctx, token); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("logged-out session accepted")
	}

	_, err = db.ExecContext(ctx, `
        UPDATE users
        SET credential_version=credential_version+1
        WHERE id=?
    `, admin.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Authenticate(ctx, emailToken); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("obsolete credential session accepted")
	}
}
