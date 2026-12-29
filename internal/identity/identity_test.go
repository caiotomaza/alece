package identity

import "testing"

func TestPasswordHash(t *testing.T) {
	password := "synthetic test password"

	first, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}

	second, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("salt reused")
	}

	if !VerifyPassword(password, first) {
		t.Fatal("valid password rejected")
	}

	if VerifyPassword("wrong", first) ||
		VerifyPassword(password, "invalid hash") {
		t.Fatal("invalid password accepted")
	}
}

func TestPermissions(t *testing.T) {
	invalid := Permissions{Edit: true}

	if invalid.Validate() == nil {
		t.Fatal("edit without view accepted")
	}

	valid := Permissions{View: true, Edit: true}

	if !valid.Allows(View) ||
		!valid.Allows(Edit) ||
		valid.Allows(Delete) {
		t.Fatal("incorrect permission matrix")
	}
}

func TestRandomTokens(t *testing.T) {
	a, err := RandomToken()
	if err != nil {
		t.Fatal(err)
	}

	b, err := RandomToken()
	if err != nil {
		t.Fatal(err)
	}

	if a == b || len(a) != 43 || len(TokenHash(a)) != 64 {
		t.Fatal("invalid random token")
	}
}
