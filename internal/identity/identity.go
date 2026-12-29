package identity

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidInput       = errors.New("invalid identity input")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrForbidden          = errors.New("access denied")
	ErrInitialized        = errors.New("installation already initialized")
)

type Role string

const (
	Admin  Role = "admin"
	Common Role = "common"
)

type Action string

const (
	View   Action = "view"
	Edit   Action = "edit"
	Delete Action = "delete"
)

type Permissions struct {
	View   bool
	Edit   bool
	Delete bool
}

func (p Permissions) Validate() error {
	if !p.View && (p.Edit || p.Delete) {
		return ErrInvalidInput
	}
	return nil
}

func (p Permissions) Allows(action Action) bool {
	if !p.View {
		return false
	}
	switch action {
	case View:
		return true
	case Edit:
		return p.Edit
	case Delete:
		return p.Delete
	default:
		return false
	}
}

type User struct {
	ID              string
	DisplayName     string
	Username        string
	Email           string
	Role            Role
	AvatarPath      string
	AvatarUpdatedAt string
}

type Registration struct {
	DisplayName string
	Username    string
	Email       string
	Password    string
}

func (r Registration) NormalizeProfile() (Registration, error) {
	r.DisplayName = strings.TrimSpace(r.DisplayName)
	r.Username = strings.ToLower(strings.TrimSpace(r.Username))
	r.Email = strings.ToLower(strings.TrimSpace(r.Email))

	if r.DisplayName == "" ||
		len(r.DisplayName) > 512 ||
		r.Username == "" ||
		len(r.Username) > 128 ||
		len(r.Email) > 254 ||
		!utf8.ValidString(r.DisplayName) {
		return Registration{}, ErrInvalidInput
	}

	for _, c := range r.Username {
		if !((c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' || c == '.') {
			return Registration{}, ErrInvalidInput
		}
	}

	address, err := mail.ParseAddress(r.Email)
	if err != nil || address.Address != r.Email {
		return Registration{}, ErrInvalidInput
	}

	return r, nil
}

func (r Registration) Normalize() (Registration, error) {
	r, err := r.NormalizeProfile()
	if err != nil {
		return Registration{}, err
	}

	if err := ValidatePassword(r.Password); err != nil {
		return Registration{}, err
	}

	return r, nil
}

func ValidatePassword(password string) error {
	if len(password) == 0 ||
		len(password) > 1024 ||
		!utf8.ValidString(password) {
		return ErrInvalidInput
	}
	return nil
}
