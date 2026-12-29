package app

import (
	"alece/internal/accounts"
	"alece/internal/identity"
	"alece/internal/storage/sqlite"
	"context"
	"path/filepath"
	"testing"
)

func TestSnapshot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	src := filepath.Join(dir, "live.db")
	dest := filepath.Join(dir, "backup.db")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := Open(ctx, src)
	check(err)
	defer a.Close()
	u, err := sqlite.NewIdentityRepository(a.db)
	check(err)
	_, err = u.Bootstrap(ctx, identity.Registration{DisplayName: "Ana", Username: "ana", Email: "ana@example.test", Password: "test-password"})
	check(err)
	token, err := u.Login(ctx, "ana", "test-password")
	check(err)
	_, err = sqlite.NewAccountsRepository(a.db).CreateProfile(ctx, token, accounts.ProfileInput{Name: "Casa", Timezone: "UTC"})
	check(err)
	check(a.Backup(ctx, dest))
	if Restore(ctx, dest, src) == nil {
		t.Fatal("sobrescrita")
	}
	copy := filepath.Join(dir, "restore", "alece.db")
	check(Restore(ctx, dest, copy))
	b, err := Open(ctx, copy)
	check(err)
	defer b.Close()
	v, err := sqlite.NewIdentityRepository(b.db)
	check(err)
	if _, err = v.Authenticate(ctx, token); err == nil {
		t.Fatal("sessão restaurada")
	}
	token, err = v.Login(ctx, "ana", "test-password")
	check(err)
	profiles, err := sqlite.NewAccountsRepository(b.db).ListProfiles(ctx, token, false)
	check(err)
	if len(profiles) != 1 || profiles[0].Name != "Casa" {
		t.Fatal("perfil ausente")
	}
}
