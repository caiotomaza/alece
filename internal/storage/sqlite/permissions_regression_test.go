package sqlite

import (
	"context"
	"errors"
	"testing"

	"alece/internal/accounts"
	"alece/internal/identity"
)

func TestProfilePermissionMatrix(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(Migrate(ctx, db))

	repo, err := NewIdentityRepository(db)
	must(err)

	adminInput := identity.Registration{
		DisplayName: "Administrator",
		Username:    "admin",
		Email:       "admin@example.test",
		Password:    "synthetic-admin-password",
	}

	admin, err := repo.Bootstrap(ctx, adminInput)
	must(err)

	adminToken, err := repo.Login(
		ctx, adminInput.Username, adminInput.Password,
	)
	must(err)

	createUser := func(name string, role identity.Role) (string, string) {
		t.Helper()

		input := identity.Registration{
			DisplayName: name,
			Username:    name,
			Email:       name + "@example.test",
			Password:    "synthetic-user-password",
		}

		user, err := repo.CreateUser(ctx, adminToken, input, role)
		must(err)

		token, err := repo.Login(ctx, input.Username, input.Password)
		must(err)

		return user.ID, token
	}

	admin2ID, admin2Token := createUser("admin2", identity.Admin)
	commonID, commonToken := createUser("common", identity.Common)

	ar := NewAccountsRepository(db)

	createProfile := func(token, name string) string {
		t.Helper()
		p, err := ar.CreateProfile(ctx, token, accounts.ProfileInput{
			Name:     name,
			Timezone: "UTC",
		})
		must(err)
		return p.ID
	}

	p1 := createProfile(adminToken, "Profile A")
	p2 := createProfile(admin2Token, "Profile B")

	checkProfiles := func(token string, expected ...string) {
		t.Helper()

		profiles, err := ar.ListProfiles(ctx, token, false)
		must(err)

		if len(profiles) != len(expected) {
			t.Fatalf("expected %d visible profiles, got %d",
				len(expected), len(profiles))
		}

		allowed := make(map[string]bool)

		for _, id := range expected {
			allowed[id] = true
		}

		for _, profile := range profiles {
			if !allowed[profile.ID] {
				t.Fatalf("unexpected visible profile: %s", profile.ID)
			}
			delete(allowed, profile.ID)
		}

		if len(allowed) != 0 {
			t.Fatal("authorized profile missing")
		}
	}

	checkRights := func(token, profile string, view, edit, remove bool) {
		t.Helper()

		cases := []struct {
			action  identity.Action
			allowed bool
		}{
			{identity.View, view},
			{identity.Edit, edit},
			{identity.Delete, remove},
		}

		for _, c := range cases {
			err := repo.Authorize(ctx, token, profile, c.action)

			if c.allowed {
				if err != nil {
					t.Fatalf("authorized action rejected: %v", err)
				}
			} else if !errors.Is(err, identity.ErrForbidden) {
				t.Fatalf("unauthorized action not rejected: %v", err)
			}
		}
	}

	// Both administrators have implicit access to all profiles.
	for _, token := range []string{adminToken, admin2Token} {
		checkProfiles(token, p1, p2)
		checkRights(token, p1, true, true, true)
		checkRights(token, p2, true, true, true)
	}

	// Common users have no implicit profile access.
	checkProfiles(commonToken)
	checkRights(commonToken, p1, false, false, false)
	checkRights(commonToken, p2, false, false, false)

	// A common user cannot grant permissions to themselves.
	err = repo.SetPermissions(
		ctx, commonToken, commonID, p1,
		identity.Permissions{View: true, Edit: true, Delete: true},
	)
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("common user managed permissions", err)
	}

	// A common user cannot create profiles.
	_, err = ar.CreateProfile(ctx, commonToken, accounts.ProfileInput{
		Name:     "Unauthorized",
		Timezone: "UTC",
	})
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatal("common user created a profile", err)
	}

	// Administrators cannot have their implicit access restricted.
	for _, id := range []string{admin.ID, admin2ID} {
		err = repo.SetPermissions(
			ctx, adminToken, id, p1, identity.Permissions{},
		)
		if !errors.Is(err, identity.ErrForbidden) {
			t.Fatal("administrator permissions changed", err)
		}
	}

	// Grant read-only access using the second administrator.
	must(repo.SetPermissions(
		ctx, admin2Token, commonID, p1,
		identity.Permissions{View: true},
	))

	checkProfiles(commonToken, p1)
	checkRights(commonToken, p1, true, false, false)
	checkRights(commonToken, p2, false, false, false)

	// Promote to editor without requiring a new login.
	must(repo.SetPermissions(
		ctx, adminToken, commonID, p1,
		identity.Permissions{View: true, Edit: true, Delete: true},
	))

	checkRights(commonToken, p1, true, true, true)
	checkRights(commonToken, p2, false, false, false)

	// Independent permissions for a second profile.
	must(repo.SetPermissions(
		ctx, admin2Token, commonID, p2,
		identity.Permissions{View: true},
	))

	checkProfiles(commonToken, p1, p2)
	checkRights(commonToken, p2, true, false, false)

	// Downgrade editor to read-only in an active session.
	must(repo.SetPermissions(
		ctx, adminToken, commonID, p1,
		identity.Permissions{View: true},
	))

	checkRights(commonToken, p1, true, false, false)

	// Revocation hides the profile and blocks direct access.
	must(repo.SetPermissions(
		ctx, admin2Token, commonID, p1,
		identity.Permissions{},
	))

	checkProfiles(commonToken, p2)
	checkRights(commonToken, p1, false, false, false)
	checkRights(commonToken, p2, true, false, false)

	// Full revocation must affect the same authenticated session.
	must(repo.SetPermissions(
		ctx, adminToken, commonID, p2,
		identity.Permissions{},
	))

	checkProfiles(commonToken)
	checkRights(commonToken, p1, false, false, false)
	checkRights(commonToken, p2, false, false, false)

	// Newly created profiles remain private by default.
	p3 := createProfile(admin2Token, "Profile C")

	checkProfiles(adminToken, p1, p2, p3)
	checkProfiles(admin2Token, p1, p2, p3)
	checkProfiles(commonToken)
	checkRights(commonToken, p3, false, false, false)
}
