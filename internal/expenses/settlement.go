package expenses

import (
	"strings"
	"time"

	"alece/internal/ledger"
)

type PaymentMode string

const (
	FullPayment    PaymentMode = "full"
	PartialPayment PaymentMode = "partial"
)

type Funding struct {
	AccountID string       `json:"account_id"`
	Amount    ledger.Cents `json:"amount_cents"`
}

type FundingAccount struct {
	ID        string
	ProfileID string
	Currency  string
	Archived  bool
	Balance   *ledger.Cents
}

type PaymentRequest struct {
	ID             string      `json:"id"`
	AuthorID       string      `json:"author_id"`
	IdempotencyKey string      `json:"idempotency_key"`
	Date           string      `json:"date"`
	Mode           PaymentMode `json:"mode"`
	Sources        []Funding   `json:"sources"`
	Description    string      `json:"description,omitempty"`
	AccountName    string      `json:"account_name,omitempty"`
	External       bool        `json:"external,omitempty"`
}

type Settlement struct {
	ExpenseID string
	Event     ledger.Event
	Before    Position
	After     Position
}

// Settle is a pure domain operation.
// Authorization, account snapshots, idempotency and persistence
// must be handled atomically by the application/storage layer.
func Settle(
	expense Expense,
	alreadySettled ledger.Cents,
	expenseAccountID string,
	request PaymentRequest,
	accounts map[string]FundingAccount,
	recordedAt time.Time,
) (Settlement, error) {
	before, err := expense.Position(alreadySettled)
	if err != nil {
		return Settlement{}, err
	}

	if before.Status == Paid {
		return Settlement{}, ErrAlreadyPaid
	}

	if strings.TrimSpace(expenseAccountID) == "" ||
		strings.TrimSpace(request.ID) == "" ||
		strings.TrimSpace(request.AuthorID) == "" ||
		strings.TrimSpace(request.IdempotencyKey) == "" ||
		!validDate(request.Date) ||
		recordedAt.IsZero() ||
		len(request.Sources) == 0 {
		return Settlement{}, ErrInvalidPayment
	}

	var total ledger.Cents
	seen := make(map[string]bool)

	postings := make([]ledger.Posting, 1, len(request.Sources)+1)

	for _, source := range request.Sources {
		if strings.TrimSpace(source.AccountID) == "" ||
			source.AccountID == expenseAccountID ||
			source.Amount <= 0 ||
			seen[source.AccountID] {
			return Settlement{}, ErrInvalidPayment
		}

		seen[source.AccountID] = true

		account, exists := accounts[source.AccountID]

		if !exists ||
			account.ID != source.AccountID ||
			account.ProfileID != expense.ProfileID ||
			account.Currency != expense.Currency ||
			account.Archived {
			return Settlement{}, ErrAccountUnavailable
		}

		if account.Balance == nil {
			return Settlement{}, ErrUnknownBalance
		}

		if *account.Balance < source.Amount {
			return Settlement{}, ErrInsufficientBalance
		}

		total, err = total.Add(source.Amount)
		if err != nil {
			return Settlement{}, err
		}

		postings = append(postings, ledger.Posting{
			AccountID: source.AccountID,
			Currency:  expense.Currency,
			Side:      ledger.Credit,
			Amount:    source.Amount,
		})
	}

	switch request.Mode {
	case FullPayment:
		if total != before.Outstanding {
			return Settlement{}, ErrInvalidPayment
		}
	case PartialPayment:
		if total >= before.Outstanding {
			return Settlement{}, ErrInvalidPayment
		}
	default:
		return Settlement{}, ErrInvalidPayment
	}

	postings[0] = ledger.Posting{
		AccountID: expenseAccountID,
		Currency:  expense.Currency,
		Side:      ledger.Debit,
		Amount:    total,
	}

	event := ledger.Event{
		ID:             request.ID,
		ProfileID:      expense.ProfileID,
		AuthorID:       request.AuthorID,
		OriginID:       expense.ID,
		IdempotencyKey: request.IdempotencyKey,
		EffectiveDate:  request.Date,
		RecordedAt:     recordedAt.UTC(),
		Postings:       postings,
	}

	if err := event.Validate(); err != nil {
		return Settlement{}, err
	}

	settled, err := alreadySettled.Add(total)
	if err != nil {
		return Settlement{}, err
	}

	after, err := expense.Position(settled)
	if err != nil {
		return Settlement{}, err
	}

	return Settlement{
		ExpenseID: expense.ID,
		Event:     event,
		Before:    before,
		After:     after,
	}, nil
}
