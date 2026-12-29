package expenses

import (
	"testing"

	"alece/internal/ledger"
)

func TestMonthlyExpenseSummary(t *testing.T) {
	create := func(
		id string,
		kind Kind,
		amount, settled ledger.Cents,
	) Entry {
		t.Helper()

		e := Expense{
			ID:         id,
			ProfileID:  "p1",
			Name:       id,
			Kind:       kind,
			Amount:     amount,
			Date:       "2026-12-21",
			Competence: "2026-12",
			Currency:   "BRL",
		}

		position, err := e.Position(settled)
		if err != nil {
			t.Fatal(err)
		}

		return Entry{Expense: e, Position: position}
	}

	entries := []Entry{
		create("rent", Predictable, 100000, 100000),
		create("internet", Predictable, 10000, 5000),
		create("repair", Unexpected, 20000, 0),
	}

	summary, err := Summarize("p1", "2026-12", entries)
	if err != nil {
		t.Fatal(err)
	}

	if summary.Total.Amount != 130000 ||
		summary.Total.Settled != 105000 ||
		summary.Total.Outstanding != 25000 ||
		summary.Total.Count != 3 ||
		summary.Total.Pending != 1 ||
		summary.Total.Partial != 1 ||
		summary.Total.Paid != 1 {
		t.Fatalf("invalid totals: %+v", summary.Total)
	}

	if summary.Predictable.Amount != 110000 ||
		summary.Unexpected.Amount != 20000 {
		t.Fatalf("invalid categories: %+v", summary)
	}

	if _, err := Summarize("p2", "2026-12", entries); err == nil {
		t.Fatal("foreign profile accepted")
	}

	if _, err := Summarize("p1", "2026-11", entries); err == nil {
		t.Fatal("foreign competence accepted")
	}

	duplicates := append([]Entry{}, entries...)
	duplicates = append(duplicates, entries[0])

	if _, err := Summarize("p1", "2026-12", duplicates); err == nil {
		t.Fatal("duplicate expense accepted")
	}

	invalid := append([]Entry{}, entries...)
	invalid[0].Position.Outstanding = 1

	if _, err := Summarize("p1", "2026-12", invalid); err == nil {
		t.Fatal("inconsistent position accepted")
	}

	empty, err := Summarize("p1", "2026-11", nil)
	if err != nil ||
		empty.Total.Amount != 0 ||
		empty.Entries == nil ||
		len(empty.Entries) != 0 {
		t.Fatalf("invalid empty summary: %+v %v", empty, err)
	}

	overflow := []Entry{
		create("max", Predictable, ledger.Cents(9223372036854775807), 0),
		create("extra", Unexpected, 1, 0),
	}

	if _, err := Summarize("p1", "2026-12", overflow); err == nil {
		t.Fatal("monetary overflow accepted")
	}
}
