package investments

import (
	"alece/internal/ledger"
	"strings"
	"time"
)

type Entry struct {
	ID, Kind, Name, Institution, Category, Date string
	Amount                                      ledger.Cents
	Priority, Months                            int
	Completed, Focused                          bool
}

func (e *Entry) Normalize() bool {
	e.Name = strings.TrimSpace(e.Name)
	e.Institution = strings.TrimSpace(e.Institution)
	if e.Kind != "goal" || e.Completed {
		e.Focused = false
	}
	if e.Kind == "reserve" {
		return e.Months >= 1 && e.Months <= 1200
	}
	if e.Name == "" || len(e.Name) > 320 || len(e.Institution) > 320 || len(e.ID) != 36 || e.Amount < 0 {
		return false
	}
	switch e.Category {
	case "Assets", "Consumption", "Development", "Reserve":
	default:
		return false
	}
	switch e.Kind {
	case "goal":
		return e.Category != "Reserve" && e.Priority >= 1 && e.Priority <= 3 && e.Amount > 0
	case "deposit", "withdraw", "net":
		_, err := time.Parse("2006-01-02", e.Date)
		return err == nil && e.Institution != "" && (e.Kind == "net" || e.Amount > 0)
	}
	return false
}
