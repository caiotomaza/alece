package cards

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidCard         = errors.New("invalid credit card")
	ErrInvalidPurchase     = errors.New("invalid card purchase")
	ErrInvalidInvoice      = errors.New("invalid card invoice")
	ErrInvalidPayment      = errors.New("invalid invoice payment")
	ErrInsufficientBalance = errors.New("insufficient balance")
)

type Card struct {
	ID               string `json:"id"`
	ProfileID        string `json:"profile_id"`
	Name             string `json:"name"`
	Issuer           string `json:"issuer"`
	Currency         string `json:"currency"`
	ClosingDay       int    `json:"closing_day"`
	DueDay           int    `json:"due_day"`
	PaymentAccountID string `json:"payment_account_id"`
	Archived         bool   `json:"archived"`
}

func (c Card) Validate() error {
	for _, value := range []string{
		c.ID, c.ProfileID, c.Name, c.Issuer,
	} {
		if strings.TrimSpace(value) == "" {
			return ErrInvalidCard
		}
	}

	if c.Currency != "BRL" ||
		c.ClosingDay < 1 || c.ClosingDay > 31 ||
		c.DueDay < 1 || c.DueDay > 31 ||
		c.ClosingDay == c.DueDay {
		return ErrInvalidCard
	}

	return nil
}

func parseDate(value string) (time.Time, error) {
	date, err := time.Parse("2006-01-02", value)

	if err != nil || date.Format("2006-01-02") != value {
		return time.Time{}, ErrInvalidPurchase
	}

	return date, nil
}

func monthStart(date time.Time) time.Time {
	return time.Date(
		date.Year(), date.Month(), 1,
		0, 0, 0, 0, time.UTC,
	)
}

func calendarDay(month time.Time, day int) time.Time {
	start := monthStart(month)
	last := start.AddDate(0, 1, -1).Day()

	if day > last {
		day = last
	}

	return start.AddDate(0, 0, day-1)
}

type Cycle struct {
	Competence  string `json:"competence"`
	ClosingDate string `json:"closing_date"`
	DueDate     string `json:"due_date"`
}

func (c Card) CycleFor(purchaseDate string) (Cycle, error) {
	if err := c.Validate(); err != nil {
		return Cycle{}, err
	}

	date, err := parseDate(purchaseDate)
	if err != nil {
		return Cycle{}, err
	}

	month := monthStart(date)
	closing := calendarDay(month, c.ClosingDay)

	// Closing-day purchases enter the next cycle.
	if !date.Before(closing) {
		month = month.AddDate(0, 1, 0)
	}

	return c.cycleAt(month), nil
}

func (c Card) cycleAt(month time.Time) Cycle {
	closing := calendarDay(month, c.ClosingDay)
	due := calendarDay(month, c.DueDay)

	if c.DueDay <= c.ClosingDay {
		due = calendarDay(
			month.AddDate(0, 1, 0), c.DueDay,
		)
	} else if !due.After(closing) {
		closing = due.AddDate(0, 0, -1)
	}

	return Cycle{
		Competence:  due.Format("2006-01"),
		ClosingDate: closing.Format("2006-01-02"),
		DueDate:     due.Format("2006-01-02"),
	}
}
