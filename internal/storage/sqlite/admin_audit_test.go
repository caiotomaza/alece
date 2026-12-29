package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"alece/internal/identity"
)

func TestAdminUsersSelfEditAndAuditImmutability(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "alece.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users, err := NewIdentityRepository(db)
	if err != nil {
		t.Fatalf("identity repo: %v", err)
	}

	admin1, err := users.Bootstrap(ctx, identity.Registration{
		DisplayName: "Admin Um",
		Username:    "admin1",
		Email:       "admin1@example.com",
		Password:    "SenhaForte123!",
	})
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	token1, err := users.Login(ctx, "admin1", "SenhaForte123!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	// Inline profile update must keep current session valid.
	updated, err := users.UpdateSelfProfile(ctx, token1, identity.Registration{
		DisplayName: "Admin Atualizado",
		Username:    "admin1",
		Email:       "admin1@example.com",
	})
	if err != nil || updated.DisplayName != "Admin Atualizado" {
		t.Fatalf("update self profile: %v", err)
	}
	if _, err := users.Authenticate(ctx, token1); err != nil {
		t.Fatalf("session should remain valid after profile update: %v", err)
	}

	// Self-edit or self-disable via admin endpoints must be rejected.
	if _, err := users.AdminUpdateUser(ctx, token1, admin1.ID, identity.Registration{
		DisplayName: "Hack",
		Username:    "admin1",
		Email:       "admin1@example.com",
	}, identity.Common); err != identity.ErrForbidden {
		t.Fatalf("expected ErrForbidden on self admin edit, got %v", err)
	}
	if _, err := users.AdminDisableUser(ctx, token1, admin1.ID); err != identity.ErrForbidden {
		t.Fatalf("expected ErrForbidden on self disable, got %v", err)
	}

	// Create common user, edit via admin, then disable (soft-delete).
	commonUser, err := users.CreateUser(ctx, token1, identity.Registration{
		DisplayName: "Usuario Comum",
		Username:    "comum1",
		Email:       "comum1@example.com",
		Password:    "SenhaComum123!",
	}, identity.Common)
	if err != nil {
		t.Fatalf("create common user: %v", err)
	}

	editedCommon, err := users.AdminUpdateUser(ctx, token1, commonUser.ID, identity.Registration{
		DisplayName: "Usuario Editado",
		Username:    "comum1",
		Email:       "comum1@example.com",
	}, identity.Common)
	if err != nil || editedCommon.DisplayName != "Usuario Editado" {
		t.Fatalf("admin update user failed: %v", err)
	}

	commonToken, err := users.Login(ctx, "comum1", "SenhaComum123!")
	if err != nil {
		t.Fatalf("common login: %v", err)
	}
	if _, err := users.AdminDisableUser(ctx, token1, commonUser.ID); err != nil {
		t.Fatalf("disable common user: %v", err)
	}
	if _, err := users.Authenticate(ctx, commonToken); err == nil {
		t.Fatalf("disabled user session should be invalidated")
	}

	// Audit log append-only, secret sanitization, chain integrity, and .log export.
	audit := NewAuditRepository(db)
	if err := audit.Record(ctx, AuditEntry{
		ActorID:    admin1.ID,
		ActorName:  "Admin Atualizado",
		ActorRole:  "admin",
		Action:     "user.updated",
		EntityType: "user",
		EntityID:   commonUser.ID,
		Summary:    "Conta atualizada",
		Outcome:    "success",
	}, map[string]any{"password": "SECRET", "username": "comum1"}); err != nil {
		t.Fatalf("record audit: %v", err)
	}

	page, err := audit.List(ctx, AuditFilter{Page: 1, PageSize: 20})
	if err != nil || page.Total != 1 || !page.ChainValid {
		t.Fatalf("audit list failed: total=%d valid=%v err=%v", page.Total, page.ChainValid, err)
	}
	if strings.Contains(page.Items[0].DetailsJSON, "SECRET") {
		t.Fatalf("audit details leaked secret: %s", page.Items[0].DetailsJSON)
	}

	// Direct UPDATE/DELETE on audit_logs must be blocked by SQLite triggers.
	if _, err := db.ExecContext(ctx, "UPDATE audit_logs SET summary='tampered' WHERE id=1"); err == nil {
		t.Fatalf("expected trigger to block UPDATE on audit_logs")
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM audit_logs WHERE id=1"); err == nil {
		t.Fatalf("expected trigger to block DELETE on audit_logs")
	}

	exported, err := audit.ExportLog(ctx, AuditFilter{})
	if err != nil || !strings.Contains(exported, "action=user.updated") {
		t.Fatalf("unexpected export output: %v %s", err, exported)
	}
}
