package accounts

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alece/internal/ledger"
	_ "time/tzdata"
)

var (
	ErrInvalidInput = errors.New("invalid financial account input")
	ErrUnavailable  = errors.New("financial account unavailable")
	ErrLastProfile  = errors.New("last active profile")
)

type Kind string

const (
	Bank  Kind = "bank"
	Cash  Kind = "cash"
	Other Kind = "other"
)

type Profile struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Emoji      string  `json:"emoji"`
	Timezone   string  `json:"timezone"`
	CreatedAt  string  `json:"created_at"`
	ArchivedAt *string `json:"archived_at"`
}

type ProfileInput struct {
	Name     string `json:"name"`
	Emoji    string `json:"emoji"`
	Timezone string `json:"timezone"`
}

func validText(s string) bool {
	return s != "" && len(s) <= 512 && utf8.ValidString(s)
}

func (p ProfileInput) Normalize() (ProfileInput, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Emoji = strings.TrimSpace(p.Emoji)
	p.Timezone = strings.TrimSpace(p.Timezone)

	if !validText(p.Name) || p.Timezone == "" ||
		p.Timezone == "Local" || len(p.Emoji) > 32 || !utf8.ValidString(p.Emoji) {
		return ProfileInput{}, ErrInvalidInput
	}

	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return ProfileInput{}, ErrInvalidInput
	}

	return p, nil
}

type AccountInput struct {
	Name           string        `json:"name"`
	Kind           Kind          `json:"kind"`
	Owner          string        `json:"owner"`
	Institution    string        `json:"institution"`
	Currency       string        `json:"currency"`
	OpeningBalance *ledger.Cents `json:"opening_balance_cents"`
	ReferenceDate  string        `json:"reference_date"`
}

type Account struct {
	ID        string `json:"id"`
	ProfileID string `json:"profile_id"`
	AccountInput
	CreatedAt  string  `json:"created_at"`
	ArchivedAt *string `json:"archived_at"`
}

type AccountUpdate struct {
	Name          string        `json:"name"`
	Owner         string        `json:"owner"`
	Institution   string        `json:"institution"`
	BalanceCents  *ledger.Cents `json:"balance_cents,omitempty"`
	ReferenceDate string        `json:"reference_date,omitempty"`
}

func (a AccountInput) Normalize() (AccountInput, error) {
	a.Name = strings.TrimSpace(a.Name)
	a.Owner = strings.TrimSpace(a.Owner)
	a.Institution = strings.TrimSpace(a.Institution)
	a.Currency = strings.ToUpper(strings.TrimSpace(a.Currency))

	if !validText(a.Name) || !validText(a.Owner) {
		return AccountInput{}, ErrInvalidInput
	}

	if a.Kind != Bank && a.Kind != Cash && a.Kind != Other {
		return AccountInput{}, ErrInvalidInput
	}

	if a.Kind == Bank && !validText(a.Institution) {
		return AccountInput{}, ErrInvalidInput
	}

	if a.Institution != "" && !validText(a.Institution) {
		return AccountInput{}, ErrInvalidInput
	}

	if a.Currency != "BRL" {
		return AccountInput{}, ErrInvalidInput
	}

	date, err := time.Parse("2006-01-02", a.ReferenceDate)
	if err != nil || date.Format("2006-01-02") != a.ReferenceDate {
		return AccountInput{}, ErrInvalidInput
	}

	if a.OpeningBalance != nil && *a.OpeningBalance < 0 {
		if _, err := a.OpeningBalance.Negate(); err != nil {
			return AccountInput{}, err
		}
	}

	return a, nil
}
