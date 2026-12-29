package sqlite

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"alece/internal/identity"
)

func TestRecoveryLifecycle(t *testing.T) {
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
		DisplayName: "Recovery Test",
		Username:    "recovery",
		Email:       "recovery@example.invalid",
		Password:    "synthetic original password",
	}

	user, err := repo.Bootstrap(ctx, input)
	if err != nil {
		t.Fatal(err)
	}

	token, err := repo.Login(
		ctx, input.Username, input.Password,
	)
	if err != nil {
		t.Fatal(err)
	}

	status, err := repo.RecoveryStatus(ctx, token)
	if err != nil || !status.Pending || status.Remaining != 0 {
		t.Fatal("incorrect initial recovery status", err)
	}

	codes, err := repo.IssueRecoveryCodes(ctx, token, "")
	if err != nil || len(codes) != 6 {
		t.Fatal("initial issuance failed", err)
	}

	if _, err := repo.IssueRecoveryCodes(ctx, token, ""); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("replacement without password accepted")
	}

	var verifier string

	err = db.QueryRowContext(ctx, `
        SELECT verifier FROM recovery_codes
        WHERE user_id=? AND slot=1
    `, user.ID).Scan(&verifier)

	if err != nil || verifier == codes[0] {
		t.Fatal("plaintext recovery code stored")
	}

	newPassword := "synthetic replacement password"

	if err := repo.RecoverPassword(
		ctx, input.Email, codes[0], newPassword, "different",
	); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatal("password confirmation ignored")
	}

	// Force a database failure after the code is consumed.
	_, err = db.ExecContext(ctx, `
        CREATE TRIGGER test_recovery_failure
        BEFORE UPDATE OF password_hash ON users
        BEGIN
            SELECT RAISE(ABORT, 'synthetic failure');
        END
    `)
	if err != nil {
		t.Fatal(err)
	}

	if err := repo.RecoverPassword(
		ctx, input.Email, codes[0], newPassword, newPassword,
	); err == nil {
		t.Fatal("forced failure ignored")
	}

	status, err = repo.RecoveryStatus(ctx, token)
	if err != nil || status.Remaining != 6 {
		t.Fatal("rollback consumed recovery code", err)
	}

	if _, err := db.ExecContext(
		ctx, "DROP TRIGGER test_recovery_failure",
	); err != nil {
		t.Fatal(err)
	}

	// Two concurrent requests must not consume the same code.
	results := make(chan error, 2)
	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			results <- repo.RecoverPassword(
				ctx, input.Email, codes[0],
				newPassword, newPassword,
			)
		}()
	}

	wg.Wait()
	close(results)

	successes := 0

	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, identity.ErrInvalidRecovery) {
			t.Fatal(err)
		}
	}

	if successes != 1 {
		t.Fatal("recovery code consumed more than once")
	}

	if _, err := repo.Authenticate(ctx, token); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("old session survived recovery")
	}

	if _, err := repo.Login(ctx, input.Email, input.Password); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("old password accepted")
	}

	token, err = repo.Login(ctx, input.Email, newPassword)
	if err != nil {
		t.Fatal(err)
	}

	current, err := repo.Authenticate(ctx, token)
	if err != nil || current.ID != user.ID ||
		current.Role != identity.Admin {
		t.Fatal("identity changed during recovery")
	}

	status, err = repo.RecoveryStatus(ctx, token)
	if err != nil || status.Remaining != 5 {
		t.Fatal("incorrect remaining recovery count")
	}

	replacement, err := repo.IssueRecoveryCodes(
		ctx, token, newPassword,
	)
	if err != nil || len(replacement) != 6 {
		t.Fatal("replacement failed", err)
	}

	// Select an old code absent from the replacement set.
	fresh := make(map[string]bool)
	for _, code := range replacement {
		fresh[code] = true
	}

	old := ""
	for _, code := range codes {
		if !fresh[code] {
			old = code
			break
		}
	}

	if old == "" {
		t.Fatal("unexpected identical recovery sets")
	}

	if err := repo.RecoverPassword(
		ctx, input.Email, old, newPassword, newPassword,
	); !errors.Is(err, identity.ErrInvalidRecovery) {
		t.Fatal("old recovery set accepted")
	}

	for _, code := range replacement {
		if err := repo.RecoverPassword(
			ctx, input.Email, code, newPassword, newPassword,
		); err != nil {
			t.Fatal("valid replacement code rejected", err)
		}
	}

	token, err = repo.Login(ctx, input.Email, newPassword)
	if err != nil {
		t.Fatal(err)
	}

	status, err = repo.RecoveryStatus(ctx, token)
	if err != nil || !status.Pending || status.Remaining != 0 {
		t.Fatal("exhausted code set not detected")
	}

	_, err = db.ExecContext(ctx, `
        UPDATE sessions SET created_at=?
        WHERE token_hash=?
    `, time.Now().Add(-3*time.Minute).Unix(),
		identity.TokenHash(token))

	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.IssueRecoveryCodes(ctx, token, ""); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("stale session issued codes without password")
	}

	if _, err := repo.IssueRecoveryCodes(
		ctx, token, newPassword,
	); err != nil {
		t.Fatal("authenticated issuance failed", err)
	}
}

func TestAuthenticationRateLimit(t *testing.T) {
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
		DisplayName: "Rate Limit Test",
		Username:    "limit",
		Email:       "limit@example.invalid",
		Password:    "synthetic valid password",
	}

	_, err = repo.Bootstrap(ctx, input)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		identifier := input.Username
		if i%2 == 0 {
			identifier = input.Email
		}

		if _, err := repo.Login(ctx, identifier, "wrong"); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatal("unexpected login response", err)
		}
	}

	if _, err := repo.Login(ctx, input.Email, input.Password); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("login rate limit bypassed")
	}

	_, err = db.ExecContext(ctx, `
        UPDATE auth_attempts SET window_start=?
        WHERE scope='login'
    `, time.Now().Add(-16*time.Minute).Unix())

	if err != nil {
		t.Fatal(err)
	}

	token, err := repo.Login(ctx, input.Email, input.Password)
	if err != nil {
		t.Fatal("expired login window not cleared", err)
	}

	codes, err := repo.IssueRecoveryCodes(ctx, token, "")
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		err := repo.RecoverPassword(
			ctx, input.Email, "INVALID",
			input.Password, input.Password,
		)

		if !errors.Is(err, identity.ErrInvalidRecovery) {
			t.Fatal("unexpected recovery response", err)
		}
	}

	if err := repo.RecoverPassword(
		ctx, input.Email, codes[0],
		input.Password, input.Password,
	); !errors.Is(err, identity.ErrInvalidRecovery) {
		t.Fatal("recovery rate limit bypassed")
	}

	_, err = db.ExecContext(ctx, `
        UPDATE auth_attempts SET window_start=?
        WHERE scope='recovery'
    `, time.Now().Add(-16*time.Minute).Unix())

	if err != nil {
		t.Fatal(err)
	}

	if err := repo.RecoverPassword(
		ctx, input.Email, codes[0],
		input.Password, input.Password,
	); err != nil {
		t.Fatal("expired recovery window not cleared", err)
	}
}
