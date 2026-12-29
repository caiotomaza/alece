package expenses

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alece/internal/ledger"
)

var (
	ErrInvalidRecurrence  = errors.New("invalid recurrence")
	ErrRecurrenceOverlap  = errors.New("overlapping recurrence versions")
	ErrRecurrenceInactive = errors.New("recurrence inactive")
)

type PaymentMethod string

const (
	MethodAccount   PaymentMethod = "account"
	MethodCard      PaymentMethod = "card"
	MethodUndefined PaymentMethod = "undefined"
)

type Recurrence struct {
	ID               string        `json:"id"`
	ProfileID        string        `json:"profile_id"`
	Name             string        `json:"name"`
	Purpose          string        `json:"purpose"`
	Amount           ledger.Cents  `json:"amount_cents"`
	Day              int           `json:"day"`
	Currency         string        `json:"currency"`
	ValidFrom        string        `json:"valid_from"`
	ValidUntil       string        `json:"valid_until,omitempty"`
	Method           PaymentMethod `json:"payment_method"`
	PaymentReference string        `json:"payment_reference,omitempty"`
}

type Occurrence struct {
	ID               string        `json:"id"`
	RecurrenceID     string        `json:"recurrence_id"`
	ProfileID        string        `json:"profile_id"`
	Name             string        `json:"name"`
	Purpose          string        `json:"purpose"`
	Amount           ledger.Cents  `json:"amount_cents"`
	Currency         string        `json:"currency"`
	Competence       string        `json:"competence"`
	DueDate          string        `json:"due_date"`
	Method           PaymentMethod `json:"payment_method"`
	PaymentReference string        `json:"payment_reference,omitempty"`
	VersionFrom      string        `json:"version_from"`
}

func recurrenceText(value string, limit int) bool {
	return strings.TrimSpace(value) != "" &&
		len(value) <= limit &&
		utf8.ValidString(value)
}

func (r Recurrence) Validate() error {
	if !recurrenceText(r.ID, 128) ||
		!recurrenceText(r.ProfileID, 128) ||
		!recurrenceText(r.Name, 512) ||
		!recurrenceText(r.Purpose, 2048) ||
		r.Amount <= 0 ||
		r.Day < 1 || r.Day > 31 ||
		r.Currency != "BRL" ||
		!validCompetence(r.ValidFrom) {
		return ErrInvalidRecurrence
	}

	if r.ValidUntil != "" &&
		(!validCompetence(r.ValidUntil) ||
			r.ValidUntil < r.ValidFrom) {
		return ErrInvalidRecurrence
	}

	switch r.Method {
	case MethodAccount, MethodCard:
		if !recurrenceText(r.PaymentReference, 128) {
			return ErrInvalidRecurrence
		}
	case MethodUndefined:
		if r.PaymentReference != "" {
			return ErrInvalidRecurrence
		}
	default:
		return ErrInvalidRecurrence
	}

	return nil
}

func (r Recurrence) Active(competence string) bool {
	return r.Validate() == nil &&
		validCompetence(competence) &&
		competence >= r.ValidFrom &&
		(r.ValidUntil == "" ||
			competence <= r.ValidUntil)
}

func (r Recurrence) Generate(
	competence string,
) (Occurrence, error) {
	var empty Occurrence

	if err := r.Validate(); err != nil {
		return empty, err
	}

	if !validCompetence(competence) {
		return empty, ErrInvalidRecurrence
	}

	if !r.Active(competence) {
		return empty, ErrRecurrenceInactive
	}

	month, err := time.Parse("2006-01", competence)
	if err != nil {
		return empty, ErrInvalidRecurrence
	}

	lastDay := time.Date(
		month.Year(), month.Month()+1, 0,
		0, 0, 0, 0, time.UTC,
	).Day()

	day := r.Day
	if day > lastDay {
		day = lastDay
	}

	due := time.Date(
		month.Year(), month.Month(), day,
		0, 0, 0, 0, time.UTC,
	)

	hash := sha256.Sum256([]byte(
		"alece:recurrence:v1:" +
			r.ProfileID + "\x00" +
			r.ID + "\x00" + competence,
	))

	return Occurrence{
		ID:               hex.EncodeToString(hash[:]),
		RecurrenceID:     r.ID,
		ProfileID:        r.ProfileID,
		Name:             r.Name,
		Purpose:          r.Purpose,
		Amount:           r.Amount,
		Currency:         r.Currency,
		Competence:       competence,
		DueDate:          due.Format("2006-01-02"),
		Method:           r.Method,
		PaymentReference: r.PaymentReference,
		VersionFrom:      r.ValidFrom,
	}, nil
}

func ValidateRecurrenceVersions(
	versions []Recurrence,
) error {
	for i, current := range versions {
		if err := current.Validate(); err != nil {
			return err
		}

		for j := 0; j < i; j++ {
			previous := versions[j]

			if previous.ID != current.ID ||
				previous.ProfileID != current.ProfileID {
				continue
			}

			previousBefore :=
				previous.ValidUntil != "" &&
					previous.ValidUntil < current.ValidFrom

			currentBefore :=
				current.ValidUntil != "" &&
					current.ValidUntil < previous.ValidFrom

			if !previousBefore && !currentBefore {
				return ErrRecurrenceOverlap
			}
		}
	}

	return nil
}

func GenerateOccurrences(
	versions []Recurrence,
	competence string,
) ([]Occurrence, error) {
	if !validCompetence(competence) {
		return nil, ErrInvalidRecurrence
	}

	if err := ValidateRecurrenceVersions(versions); err != nil {
		return nil, err
	}

	result := make([]Occurrence, 0)

	for _, version := range versions {
		if !version.Active(competence) {
			continue
		}

		occurrence, err := version.Generate(competence)
		if err != nil {
			return nil, err
		}

		result = append(result, occurrence)
	}

	return result, nil
}

func (o Occurrence) Expense() (Expense, error) {
	expense := Expense{
		ID:         o.ID,
		ProfileID:  o.ProfileID,
		Name:       o.Name,
		Kind:       Predictable,
		Amount:     o.Amount,
		Date:       o.DueDate,
		Competence: o.Competence,
		Currency:   o.Currency,
	}

	if err := expense.Validate(); err != nil {
		return Expense{}, err
	}

	return expense, nil
}
