package expenses

import (
	"time"

	"alece/internal/ledger"
)

type PaymentRecord struct {
	EventID     string       `json:"event_id"`
	Date        string       `json:"date"`
	Description string       `json:"description"`
	Account     string       `json:"account"`
	Amount      ledger.Cents `json:"amount_cents"`
}

type Entry struct {
	Expense  Expense         `json:"expense"`
	Position Position        `json:"position"`
	Payments []PaymentRecord `json:"payments,omitempty"`
}

type Totals struct {
	Count       int          `json:"count"`
	Amount      ledger.Cents `json:"amount_cents"`
	Settled     ledger.Cents `json:"settled_cents"`
	Outstanding ledger.Cents `json:"outstanding_cents"`
	Pending     int          `json:"pending_count"`
	Partial     int          `json:"partial_count"`
	Paid        int          `json:"paid_count"`
}

type MonthlySummary struct {
	ProfileID   string  `json:"profile_id"`
	Competence  string  `json:"competence"`
	Currency    string  `json:"currency"`
	Total       Totals  `json:"total"`
	Predictable Totals  `json:"predictable"`
	Unexpected  Totals  `json:"unexpected"`
	Entries     []Entry `json:"entries"`
}

func ValidCompetence(value string) bool {
	parsed, err := time.Parse("2006-01", value)
	return err == nil && parsed.Format("2006-01") == value
}

func (t *Totals) add(position Position) error {
	amount, err := t.Amount.Add(position.Amount)
	if err != nil {
		return err
	}

	settled, err := t.Settled.Add(position.Settled)
	if err != nil {
		return err
	}

	outstanding, err := t.Outstanding.Add(position.Outstanding)
	if err != nil {
		return err
	}

	switch position.Status {
	case Pending:
		t.Pending++
	case Partial:
		t.Partial++
	case Paid:
		t.Paid++
	default:
		return ErrInvalidExpense
	}

	t.Amount = amount
	t.Settled = settled
	t.Outstanding = outstanding
	t.Count++

	return nil
}

func Summarize(
	profileID string,
	competence string,
	entries []Entry,
) (MonthlySummary, error) {
	var empty MonthlySummary

	if profileID == "" || !ValidCompetence(competence) {
		return empty, ErrInvalidExpense
	}

	result := MonthlySummary{
		ProfileID:  profileID,
		Competence: competence,
		Currency:   "BRL",
		Entries:    make([]Entry, 0, len(entries)),
	}

	seen := make(map[string]struct{}, len(entries))

	for _, entry := range entries {
		expense := entry.Expense

		if err := expense.Validate(); err != nil {
			return empty, err
		}

		if expense.ProfileID != profileID ||
			expense.Competence != competence {
			return empty, ErrInvalidExpense
		}

		if _, exists := seen[expense.ID]; exists {
			return empty, ErrInvalidExpense
		}

		seen[expense.ID] = struct{}{}

		expected, err := expense.Position(entry.Position.Settled)
		if err != nil {
			return empty, err
		}

		if expected != entry.Position {
			return empty, ErrInvalidExpense
		}

		if err := result.Total.add(expected); err != nil {
			return empty, err
		}

		switch expense.Kind {
		case Predictable:
			err = result.Predictable.add(expected)
		case Unexpected:
			err = result.Unexpected.add(expected)
		default:
			return empty, ErrInvalidExpense
		}

		if err != nil {
			return empty, err
		}

		result.Entries = append(result.Entries, entry)
	}

	return result, nil
}
