package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	memory      uint32 = 64 * 1024
	iterations  uint32 = 3
	parallelism uint8  = 1
	keyLength   uint32 = 32
)

var encoding = base64.RawStdEncoding

func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}

	key := argon2.IDKey(
		[]byte(password), salt,
		iterations, memory, parallelism, keyLength,
	)

	return fmt.Sprintf(
		"$argon2id$v=19$m=65536,t=3,p=1$%s$%s",
		encoding.EncodeToString(salt),
		encoding.EncodeToString(key),
	), nil
}

func VerifyPassword(password, encoded string) bool {
	if ValidatePassword(password) != nil {
		return false
	}

	parts := strings.Split(encoded, "$")

	if len(parts) != 6 ||
		parts[0] != "" ||
		parts[1] != "argon2id" ||
		parts[2] != "v=19" ||
		parts[3] != "m=65536,t=3,p=1" {
		return false
	}

	salt, err := encoding.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		return false
	}

	expected, err := encoding.DecodeString(parts[5])
	if err != nil || len(expected) != int(keyLength) {
		return false
	}

	actual := argon2.IDKey(
		[]byte(password), salt,
		iterations, memory, parallelism, keyLength,
	)

	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func RandomToken() (string, error) {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func TokenHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
