package expenses

import (
	"fmt"
	"testing"
	"time"

	"alece/internal/ledger"
)

func TestRecurrenceGregorianCycle(t *testing.T) {
	r := Recurrence{
		ID:        "recurrence-regression",
		ProfileID: "profile-regression",
		Name:      "Assinatura",
		Purpose:   "Servicos",
		Amount:    ledger.Cents(3990),
		Day:       31,
		Currency:  "BRL",
		ValidFrom: "2000-01",
		Method:    MethodUndefined,
	}

	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}

	seen := make(map[string]bool)

	for year := 2000; year < 2400; year++ {
		for month := 1; month <= 12; month++ {
			competence := fmt.Sprintf(
				"%04d-%02d", year, month,
			)

			occurrence, err := r.Generate(competence)
			if err != nil {
				t.Fatalf("%s: %v", competence, err)
			}

			expected := time.Date(
				year,
				time.Month(month+1),
				0,
				0, 0, 0, 0,
				time.UTC,
			).Format("2006-01-02")

			if occurrence.DueDate != expected {
				t.Fatalf(
					"%s: due date %s, expected %s",
					competence,
					occurrence.DueDate,
					expected,
				)
			}

			if occurrence.Amount != r.Amount {
				t.Fatalf("%s: amount changed", competence)
			}

			if occurrence.Competence != competence {
				t.Fatalf("%s: competence changed", competence)
			}

			if occurrence.ProfileID != r.ProfileID {
				t.Fatalf("%s: profile changed", competence)
			}

			if occurrence.ID == "" || seen[occurrence.ID] {
				t.Fatalf("%s: missing or duplicate ID", competence)
			}

			seen[occurrence.ID] = true

			repeated, err := r.Generate(competence)
			if err != nil {
				t.Fatal(err)
			}

			if repeated.ID != occurrence.ID {
				t.Fatalf("%s: non-deterministic ID", competence)
			}

			expense, err := occurrence.Expense()
			if err != nil {
				t.Fatalf(
					"%s: expense conversion failed: %v",
					competence, err,
				)
			}

			if err := expense.Validate(); err != nil {
				t.Fatalf(
					"%s: invalid expense: %v",
					competence, err,
				)
			}

			if expense.Amount != occurrence.Amount ||
				expense.ProfileID != occurrence.ProfileID ||
				expense.Competence != competence ||
				expense.Kind != Predictable {
				t.Fatalf(
					"%s: inconsistent generated expense",
					competence,
				)
			}
		}
	}

	if len(seen) != 4800 {
		t.Fatalf(
			"expected 4800 occurrences, got %d",
			len(seen),
		)
	}
}
