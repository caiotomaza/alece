package income

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alece/internal/ledger"
)

var ErrInvalidInput = errors.New("invalid income")

type Receipt struct {
	Source         string       `json:"source"`
	AccountID      string       `json:"account_id"`
	Competence     string       `json:"competence"`
	EffectiveDate  string       `json:"effective_date"`
	Amount         ledger.Cents `json:"amount_cents"`
	IdempotencyKey string       `json:"idempotency_key"`
}

func (r Receipt) Normalize() (Receipt, error) {
	r.Source = strings.TrimSpace(r.Source)
	r.AccountID = strings.TrimSpace(r.AccountID)
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)

	if r.Source == "" || len(r.Source) > 512 ||
		!utf8.ValidString(r.Source) ||
		r.AccountID == "" ||
		r.IdempotencyKey == "" ||
		len(r.IdempotencyKey) > 128 ||
		r.Amount <= 0 {
		return Receipt{}, ErrInvalidInput
	}

	month, err := time.Parse("2006-01", r.Competence)
	if err != nil || month.Format("2006-01") != r.Competence {
		return Receipt{}, ErrInvalidInput
	}

	date, err := time.Parse("2006-01-02", r.EffectiveDate)
	if err != nil || date.Format("2006-01-02") != r.EffectiveDate {
		return Receipt{}, ErrInvalidInput
	}

	return r, nil
}

func (r Receipt) Event(
	id, profileID, authorID, originID, incomeAccountID string,
	recordedAt time.Time,
) (ledger.Event, error) {
	normalized, err := r.Normalize()
	if err != nil {
		return ledger.Event{}, err
	}

	r = normalized

	if incomeAccountID == r.AccountID {
		return ledger.Event{}, ErrInvalidInput
	}

	event := ledger.Event{
		ID:             id,
		ProfileID:      profileID,
		AuthorID:       authorID,
		OriginID:       originID,
		IdempotencyKey: "income:" + r.IdempotencyKey,
		EffectiveDate:  r.EffectiveDate,
		RecordedAt:     recordedAt,
		Postings: []ledger.Posting{
			{
				AccountID: r.AccountID,
				Currency:  "BRL",
				Side:      ledger.Debit,
				Amount:    r.Amount,
			},
			{
				AccountID: incomeAccountID,
				Currency:  "BRL",
				Side:      ledger.Credit,
				Amount:    r.Amount,
			},
		},
	}

	if err := event.Validate(); err != nil {
		return ledger.Event{}, err
	}

	return event, nil
}
