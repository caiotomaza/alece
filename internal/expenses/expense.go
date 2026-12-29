package expenses

import (
	"errors"
	"strings"
	"time"

	"alece/internal/ledger"
)

var (
	ErrInvalidExpense      = errors.New("invalid expense")
	ErrInvalidPayment      = errors.New("invalid payment")
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrUnknownBalance      = errors.New("unknown balance")
	ErrAccountUnavailable  = errors.New("account unavailable")
	ErrAlreadyPaid         = errors.New("expense already paid")
)

type Status string

const (
	Pending Status = "pending"
	Partial Status = "partial"
	Paid    Status = "paid"
)

type Kind string

const (
	Predictable Kind = "predictable"
	Unexpected  Kind = "unexpected"
)

type Expense struct {
	FundingID   string       `json:"funding_id,omitempty"`
	Frequency   string       `json:"frequency,omitempty"`
	Installment string       `json:"installment,omitempty"`
	Category    string       `json:"category"`
	ID          string       `json:"id"`
	ProfileID   string       `json:"profile_id"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Kind        Kind         `json:"kind"`
	Amount      ledger.Cents `json:"amount_cents"`
	Date        string       `json:"date"`
	Competence  string       `json:"competence"`
	Currency    string       `json:"currency"`
	OneOff      bool         `json:"-"`
}

func validDate(value string) bool {
	date, err := time.Parse("2006-01-02", value)
	return err == nil &&
		date.Format("2006-01-02") == value
}

func validCompetence(value string) bool {
	date, err := time.Parse("2006-01", value)
	return err == nil &&
		date.Format("2006-01") == value
}

func (e Expense) Validate() error {
	if strings.TrimSpace(e.ID) == "" ||
		strings.TrimSpace(e.ProfileID) == "" ||
		strings.TrimSpace(e.Name) == "" ||
		e.Amount <= 0 ||
		e.Currency != "BRL" ||
		!validDate(e.Date) ||
		!validCompetence(e.Competence) {
		return ErrInvalidExpense
	}

	switch e.Kind {
	case Predictable, Unexpected:
		return nil
	default:
		return ErrInvalidExpense
	}
}

type Position struct {
	Amount      ledger.Cents `json:"amount_cents"`
	Settled     ledger.Cents `json:"settled_cents"`
	Outstanding ledger.Cents `json:"outstanding_cents"`
	Status      Status       `json:"status"`
}

// settled is the sum of valid payments, net of reversals.
func (e Expense) Position(settled ledger.Cents) (Position, error) {
	if err := e.Validate(); err != nil {
		return Position{}, err
	}

	if settled < 0 || settled > e.Amount {
		return Position{}, ErrInvalidPayment
	}

	outstanding, err := e.Amount.Sub(settled)
	if err != nil {
		return Position{}, err
	}

	status := Pending

	if outstanding == 0 {
		status = Paid
	} else if settled > 0 {
		status = Partial
	}

	return Position{
		Amount:      e.Amount,
		Settled:     settled,
		Outstanding: outstanding,
		Status:      status,
	}, nil
}
