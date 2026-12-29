package cards

import (
	"strings"
	"time"

	"alece/internal/ledger"
)

type Invoice struct {
	ID        string       `json:"id"`
	ProfileID string       `json:"profile_id"`
	CardID    string       `json:"card_id"`
	Currency  string       `json:"currency"`
	Cycle     Cycle        `json:"cycle"`
	Amount    ledger.Cents `json:"amount_cents"`
}

type InvoicePosition struct {
	Amount      ledger.Cents `json:"amount_cents"`
	Paid        ledger.Cents `json:"paid_cents"`
	Outstanding ledger.Cents `json:"outstanding_cents"`
	Status      string       `json:"status"`
}

func (i Invoice) Validate() error {
	if strings.TrimSpace(i.ID) == "" ||
		strings.TrimSpace(i.ProfileID) == "" ||
		strings.TrimSpace(i.CardID) == "" ||
		i.Currency != "BRL" ||
		i.Amount <= 0 {
		return ErrInvalidInvoice
	}

	closing, err := parseDate(i.Cycle.ClosingDate)
	if err != nil {
		return ErrInvalidInvoice
	}

	due, err := parseDate(i.Cycle.DueDate)
	if err != nil ||
		!due.After(closing) ||
		due.Format("2006-01") != i.Cycle.Competence {
		return ErrInvalidInvoice
	}

	return nil
}

func (i Invoice) Position(
	paid ledger.Cents,
) (InvoicePosition, error) {
	if err := i.Validate(); err != nil {
		return InvoicePosition{}, err
	}

	if paid < 0 || paid > i.Amount {
		return InvoicePosition{}, ErrInvalidPayment
	}

	outstanding, err := i.Amount.Sub(paid)
	if err != nil {
		return InvoicePosition{}, err
	}

	status := "pending"

	if outstanding == 0 {
		status = "paid"
	} else if paid > 0 {
		status = "partial"
	}

	return InvoicePosition{
		Amount:      i.Amount,
		Paid:        paid,
		Outstanding: outstanding,
		Status:      status,
	}, nil
}

type FundingAccount struct {
	ID        string
	ProfileID string
	Currency  string
	Archived  bool
	Balance   *ledger.Cents
}

type Funding struct {
	AccountID string       `json:"account_id"`
	Amount    ledger.Cents `json:"amount_cents"`
}

type PaymentRequest struct {
	ID             string
	AuthorID       string
	IdempotencyKey string
	Date           string
	Partial        bool
	Sources        []Funding
}

type Payment struct {
	Event  ledger.Event
	Before InvoicePosition
	After  InvoicePosition
}

func Pay(
	invoice Invoice,
	paid ledger.Cents,
	liabilityAccountID string,
	request PaymentRequest,
	accounts map[string]FundingAccount,
	recordedAt time.Time,
) (Payment, error) {
	var empty Payment

	before, err := invoice.Position(paid)
	if err != nil {
		return empty, err
	}

	if before.Outstanding == 0 ||
		strings.TrimSpace(liabilityAccountID) == "" ||
		len(request.Sources) == 0 ||
		recordedAt.IsZero() {
		return empty, ErrInvalidPayment
	}

	if _, err := parseDate(request.Date); err != nil {
		return empty, ErrInvalidPayment
	}

	seen := make(map[string]bool)
	postings := make([]ledger.Posting, 1)
	var total ledger.Cents

	for _, source := range request.Sources {
		if source.Amount <= 0 ||
			seen[source.AccountID] ||
			source.AccountID == liabilityAccountID {
			return empty, ErrInvalidPayment
		}

		seen[source.AccountID] = true
		account, ok := accounts[source.AccountID]

		if !ok ||
			account.ID != source.AccountID ||
			account.ProfileID != invoice.ProfileID ||
			account.Currency != invoice.Currency ||
			account.Archived ||
			account.Balance == nil {
			return empty, ErrInvalidPayment
		}

		if *account.Balance < source.Amount {
			return empty, ErrInsufficientBalance
		}

		total, err = total.Add(source.Amount)
		if err != nil {
			return empty, err
		}

		postings = append(postings, ledger.Posting{
			AccountID: source.AccountID,
			Currency:  invoice.Currency,
			Side:      ledger.Credit,
			Amount:    source.Amount,
		})
	}

	if total > before.Outstanding ||
		(request.Partial && total >= before.Outstanding) ||
		(!request.Partial && total != before.Outstanding) {
		return empty, ErrInvalidPayment
	}

	postings[0] = ledger.Posting{
		AccountID: liabilityAccountID,
		Currency:  invoice.Currency,
		Side:      ledger.Debit,
		Amount:    total,
	}

	event := ledger.Event{
		ID:             request.ID,
		ProfileID:      invoice.ProfileID,
		AuthorID:       request.AuthorID,
		OriginID:       invoice.ID,
		IdempotencyKey: request.IdempotencyKey,
		EffectiveDate:  request.Date,
		RecordedAt:     recordedAt.UTC(),
		Postings:       postings,
	}

	if err := event.Validate(); err != nil {
		return empty, err
	}

	nextPaid, err := paid.Add(total)
	if err != nil {
		return empty, err
	}

	after, err := invoice.Position(nextPaid)
	if err != nil {
		return empty, err
	}

	return Payment{
		Event:  event,
		Before: before,
		After:  after,
	}, nil
}
