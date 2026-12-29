package ledger

import (
	"errors"
	"time"
)

var ErrInvalidReversal = errors.New("invalid reversal")

type ReversalRequest struct {
	ID             string
	AuthorID       string
	IdempotencyKey string
	EffectiveDate  string
	RecordedAt     time.Time
}

// Reverse creates an inverse event without mutating the original.
// Authorization and duplicate reversal prevention belong to
// the transactional application service.
func Reverse(
	original Event,
	request ReversalRequest,
) (Event, error) {
	if err := original.Validate(); err != nil {
		return Event{}, err
	}

	if request.ID == original.ID ||
		request.IdempotencyKey == original.IdempotencyKey ||
		request.RecordedAt.Before(original.RecordedAt) {
		return Event{}, ErrInvalidReversal
	}

	result := Event{
		ID:             request.ID,
		ProfileID:      original.ProfileID,
		AuthorID:       request.AuthorID,
		OriginID:       original.OriginID,
		IdempotencyKey: request.IdempotencyKey,
		EffectiveDate:  request.EffectiveDate,
		RecordedAt:     request.RecordedAt,
		ReversalOf:     original.ID,
		Postings:       make([]Posting, len(original.Postings)),
	}

	for i, posting := range original.Postings {
		if posting.Side == Debit {
			posting.Side = Credit
		} else {
			posting.Side = Debit
		}

		result.Postings[i] = posting
	}

	if err := result.Validate(); err != nil {
		return Event{}, err
	}

	return result, nil
}
