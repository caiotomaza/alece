package identity

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
)

const (
	RecoveryCount    = 6
	RecoveryLength   = 6
	RecoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

var (
	ErrInvalidRecovery = errors.New("invalid email or recovery code")
	ErrRateLimited     = errors.New("authentication temporarily unavailable")
)

func GenerateRecoveryCodes() ([]string, error) {
	codes := make([]string, 0, RecoveryCount)
	seen := make(map[string]bool)

	limit := big.NewInt(int64(len(RecoveryAlphabet)))

	for len(codes) < RecoveryCount {
		data := make([]byte, RecoveryLength)

		for i := range data {
			index, err := rand.Int(rand.Reader, limit)
			if err != nil {
				return nil, err
			}

			data[i] = RecoveryAlphabet[index.Int64()]
		}

		code := string(data)

		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}

	return codes, nil
}

func NormalizeRecoveryCode(code string) (string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))

	if len(code) != RecoveryLength {
		return "", ErrInvalidRecovery
	}

	for _, c := range code {
		if !strings.ContainsRune(RecoveryAlphabet, c) {
			return "", ErrInvalidRecovery
		}
	}

	return code, nil
}

func RecoverySecret(userID, code string) string {
	return "alece-recovery-v1:" + userID + ":" + code
}
