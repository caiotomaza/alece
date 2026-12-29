package ledger

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalidPosting = errors.New("invalid posting")
	ErrInvalidEvent   = errors.New("invalid event")
	ErrUnbalanced     = errors.New("unbalanced event")
)

type Side string

const (
	Debit  Side = "debit"
	Credit Side = "credit"
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

type Posting struct {
	AccountID string `json:"account_id"`
	Currency  string `json:"currency"`
	Side      Side   `json:"side"`
	Amount    Cents  `json:"amount_cents"`
}

func (p Posting) Validate() error {
	if strings.TrimSpace(p.AccountID) == "" {
		return ErrInvalidPosting
	}

	if !currencyPattern.MatchString(p.Currency) {
		return ErrInvalidPosting
	}

	if p.Side != Debit && p.Side != Credit {
		return ErrInvalidPosting
	}

	if p.Amount <= 0 {
		return ErrInvalidPosting
	}

	return nil
}

type Event struct {
	ID             string    `json:"id"`
	ProfileID      string    `json:"profile_id"`
	AuthorID       string    `json:"author_id"`
	OriginID       string    `json:"origin_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	EffectiveDate  string    `json:"effective_date"`
	RecordedAt     time.Time `json:"recorded_at"`
	ReversalOf     string    `json:"reversal_of,omitempty"`
	Postings       []Posting `json:"postings"`
}

type Totals struct {
	Debits  Cents
	Credits Cents
}

func (e Event) Validate() error {
	required := []string{
		e.ID,
		e.ProfileID,
		e.AuthorID,
		e.OriginID,
		e.IdempotencyKey,
	}

	for _, value := range required {
		if strings.TrimSpace(value) == "" {
			return ErrInvalidEvent
		}
	}

	if e.ReversalOf == e.ID {
		return ErrInvalidEvent
	}

	if e.RecordedAt.IsZero() {
		return ErrInvalidEvent
	}

	date, err := time.Parse(
		"2006-01-02",
		e.EffectiveDate,
	)

	if err != nil ||
		date.Format("2006-01-02") != e.EffectiveDate {
		return ErrInvalidEvent
	}

	if len(e.Postings) < 2 {
		return ErrInvalidEvent
	}

	totals := make(map[string]Totals)

	for i, posting := range e.Postings {
		if err := posting.Validate(); err != nil {
			return fmt.Errorf(
				"posting %d: %w",
				i,
				err,
			)
		}

		current := totals[posting.Currency]

		switch posting.Side {
		case Debit:
			current.Debits, err =
				current.Debits.Add(posting.Amount)

		case Credit:
			current.Credits, err =
				current.Credits.Add(posting.Amount)
		}

		if err != nil {
			return err
		}

		totals[posting.Currency] = current
	}

	for currency, total := range totals {
		if total.Debits != total.Credits {
			return fmt.Errorf(
				"%w: %s",
				ErrUnbalanced,
				currency,
			)
		}
	}

	return nil
}
