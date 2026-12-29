package identity

import "testing"

func TestRecoveryGeneration(t *testing.T) {
	codes, err := GenerateRecoveryCodes()
	if err != nil {
		t.Fatal(err)
	}

	if len(codes) != RecoveryCount {
		t.Fatal("incorrect code count")
	}

	seen := make(map[string]bool)

	for _, code := range codes {
		normalized, err := NormalizeRecoveryCode(code)

		if err != nil || normalized != code {
			t.Fatal("invalid generated code")
		}

		if seen[code] {
			t.Fatal("duplicate recovery code")
		}

		seen[code] = true
	}
}
