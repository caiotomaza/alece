package ledger

import (
	"errors"
	"math"
	"testing"
	"time"
)

func sampleEvent() Event {
	return Event{
		ID:             "event-1",
		ProfileID:      "profile-1",
		AuthorID:       "user-1",
		OriginID:       "expense-1",
		IdempotencyKey: "key-1",
		EffectiveDate:  "2026-12-21",
		RecordedAt: time.Date(
			2026, 12, 21, 12, 0, 0, 0, time.UTC,
		),
		Postings: []Posting{
			{"expense", "BRL", Debit, 12000},
			{"bank", "BRL", Credit, 7000},
			{"wallet", "BRL", Credit, 5000},
		},
	}
}

func TestBalancedSettlement(t *testing.T) {
	if err := sampleEvent().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestUnbalancedSettlement(t *testing.T) {
	event := sampleEvent()
	event.Postings[2].Amount = 4999

	if err := event.Validate(); !errors.Is(
		err, ErrUnbalanced,
	) {
		t.Fatal("unbalanced settlement accepted")
	}
}

func TestCurrencyIsolation(t *testing.T) {
	event := sampleEvent()
	event.Postings[2].Currency = "USD"

	if err := event.Validate(); !errors.Is(
		err, ErrUnbalanced,
	) {
		t.Fatal("different currencies were combined")
	}
}

func TestInvalidPosting(t *testing.T) {
	tests := []Posting{
		{"", "BRL", Debit, 100},
		{"bank", "brl", Debit, 100},
		{"bank", "BRL", "unknown", 100},
		{"bank", "BRL", Debit, 0},
		{"bank", "BRL", Debit, -100},
	}

	for _, posting := range tests {
		if err := posting.Validate(); err == nil {
			t.Fatal("invalid posting accepted")
		}
	}
}

func TestEventOverflow(t *testing.T) {
	event := sampleEvent()

	event.Postings = []Posting{
		{"a", "BRL", Debit, math.MaxInt64},
		{"b", "BRL", Debit, 1},
		{"c", "BRL", Credit, math.MaxInt64},
	}

	if err := event.Validate(); !errors.Is(
		err, ErrOverflow,
	) {
		t.Fatal("posting overflow accepted")
	}
}

func TestInvalidEvent(t *testing.T) {
	event := sampleEvent()
	event.ProfileID = ""

	if err := event.Validate(); err == nil {
		t.Fatal("event without profile accepted")
	}

	event = sampleEvent()
	event.EffectiveDate = "2026-02-30"

	if err := event.Validate(); err == nil {
		t.Fatal("invalid date accepted")
	}

	event = sampleEvent()
	event.Postings = nil

	if err := event.Validate(); err == nil {
		t.Fatal("event without postings accepted")
	}
}

func TestReversal(t *testing.T) {
	original := sampleEvent()

	request := ReversalRequest{
		ID:             "event-2",
		AuthorID:       "user-2",
		IdempotencyKey: "key-2",
		EffectiveDate:  "2026-12-22",
		RecordedAt:     original.RecordedAt.Add(time.Hour),
	}

	reversed, err := Reverse(original, request)
	if err != nil {
		t.Fatal(err)
	}

	if reversed.ReversalOf != original.ID ||
		reversed.ProfileID != original.ProfileID {
		t.Fatal("reversal lost original event linkage")
	}

	for i, posting := range original.Postings {
		inverse := reversed.Postings[i]

		if inverse.Side == posting.Side ||
			inverse.Amount != posting.Amount ||
			inverse.AccountID != posting.AccountID ||
			inverse.Currency != posting.Currency {
			t.Fatal("incorrect reversal posting")
		}
	}

	reversed.Postings[0].Amount = 1

	if original.Postings[0].Amount != 12000 {
		t.Fatal("reversal mutated original event")
	}
}

func TestInvalidReversal(t *testing.T) {
	original := sampleEvent()

	request := ReversalRequest{
		ID:             original.ID,
		AuthorID:       original.AuthorID,
		IdempotencyKey: "key-2",
		EffectiveDate:  original.EffectiveDate,
		RecordedAt:     original.RecordedAt,
	}

	if _, err := Reverse(original, request); err == nil {
		t.Fatal("self-reversal accepted")
	}
}
