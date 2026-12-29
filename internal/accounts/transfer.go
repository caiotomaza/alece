package accounts

import (
	"strings"
	"time"

	"alece/internal/ledger"
)

type Transfer struct {
	FromAccountID  string       `json:"from_account_id"`
	ToAccountID    string       `json:"to_account_id"`
	Amount         ledger.Cents `json:"amount_cents"`
	EffectiveDate  string       `json:"effective_date"`
	IdempotencyKey string       `json:"idempotency_key"`
}

func (r Transfer) Validate() error {
	if strings.TrimSpace(r.FromAccountID) == "" ||
		strings.TrimSpace(r.ToAccountID) == "" ||
		r.FromAccountID == r.ToAccountID ||
		strings.TrimSpace(r.IdempotencyKey) == "" ||
		len(r.IdempotencyKey) > 128 ||
		r.Amount <= 0 {
		return ErrInvalidInput
	}

	date, err := time.Parse("2006-01-02", r.EffectiveDate)
	if err != nil || date.Format("2006-01-02") != r.EffectiveDate {
		return ErrInvalidInput
	}

	return nil
}

func (r Transfer) Event(
	id, profileID, authorID, originID string,
	recordedAt time.Time,
) (ledger.Event, error) {
	if err := r.Validate(); err != nil {
		return ledger.Event{}, err
	}

	event := ledger.Event{
		ID:             id,
		ProfileID:      profileID,
		AuthorID:       authorID,
		OriginID:       originID,
		IdempotencyKey: "transfer:" + r.IdempotencyKey,
		EffectiveDate:  r.EffectiveDate,
		RecordedAt:     recordedAt,
		Postings: []ledger.Posting{
			{
				AccountID: r.ToAccountID,
				Currency:  "BRL",
				Side:      ledger.Debit,
				Amount:    r.Amount,
			},
			{
				AccountID: r.FromAccountID,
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
