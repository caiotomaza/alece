package cards

import (
	"strings"
	"time"

	"alece/internal/ledger"
)

type Purchase struct {
	ID           string       `json:"id"`
	ProfileID    string       `json:"profile_id"`
	CardID       string       `json:"card_id"`
	Name         string       `json:"name"`
	Date         string       `json:"date"`
	Currency     string       `json:"currency"`
	Amount       ledger.Cents `json:"amount_cents"`
	Installments int          `json:"installments"`
}

type Installment struct {
	Number     int          `json:"number"`
	Total      int          `json:"total"`
	PurchaseID string       `json:"purchase_id"`
	CardID     string       `json:"card_id"`
	ProfileID  string       `json:"profile_id"`
	Amount     ledger.Cents `json:"amount_cents"`
	Cycle      Cycle        `json:"cycle"`
}

func (p Purchase) Validate(card Card) error {
	if err := card.Validate(); err != nil {
		return err
	}

	if card.Archived ||
		strings.TrimSpace(p.ID) == "" ||
		strings.TrimSpace(p.Name) == "" ||
		p.CardID != card.ID ||
		p.ProfileID != card.ProfileID ||
		p.Currency != card.Currency ||
		p.Amount <= 0 ||
		p.Installments < 1 ||
		p.Installments > 120 ||
		int64(p.Amount) < int64(p.Installments) {
		return ErrInvalidPurchase
	}

	_, err := parseDate(p.Date)
	return err
}

func (p Purchase) Schedule(
	card Card,
) ([]Installment, error) {
	if err := p.Validate(card); err != nil {
		return nil, err
	}

	first, err := card.CycleFor(p.Date)
	if err != nil {
		return nil, err
	}

	closing, err := parseDate(first.ClosingDate)
	if err != nil {
		return nil, err
	}

	weights := make([]int64, p.Installments)

	for i := range weights {
		weights[i] = 1
	}

	amounts, err := ledger.Allocate(p.Amount, weights)
	if err != nil {
		return nil, err
	}

	result := make([]Installment, 0, p.Installments)
	start := monthStart(closing)

	for i, amount := range amounts {
		result = append(result, Installment{
			Number:     i + 1,
			Total:      p.Installments,
			PurchaseID: p.ID,
			CardID:     p.CardID,
			ProfileID:  p.ProfileID,
			Amount:     amount,
			Cycle: card.cycleAt(
				start.AddDate(0, i, 0),
			),
		})
	}

	return result, nil
}

type PurchasePosting struct {
	EventID            string
	AuthorID           string
	IdempotencyKey     string
	ExpenseAccountID   string
	LiabilityAccountID string
	RecordedAt         time.Time
}

func (p Purchase) Event(
	card Card,
	input PurchasePosting,
) (ledger.Event, error) {
	if err := p.Validate(card); err != nil {
		return ledger.Event{}, err
	}

	if input.ExpenseAccountID == input.LiabilityAccountID {
		return ledger.Event{}, ErrInvalidPurchase
	}

	event := ledger.Event{
		ID:             input.EventID,
		ProfileID:      p.ProfileID,
		AuthorID:       input.AuthorID,
		OriginID:       p.ID,
		IdempotencyKey: input.IdempotencyKey,
		EffectiveDate:  p.Date,
		RecordedAt:     input.RecordedAt.UTC(),
		Postings: []ledger.Posting{
			{
				AccountID: input.ExpenseAccountID,
				Currency:  p.Currency,
				Side:      ledger.Debit,
				Amount:    p.Amount,
			},
			{
				AccountID: input.LiabilityAccountID,
				Currency:  p.Currency,
				Side:      ledger.Credit,
				Amount:    p.Amount,
			},
		},
	}

	if err := event.Validate(); err != nil {
		return ledger.Event{}, err
	}

	return event, nil
}
