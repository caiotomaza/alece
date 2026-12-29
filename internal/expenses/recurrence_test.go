package expenses

import (
	"errors"
	"testing"
)

func recurrenceFixture() Recurrence {
	return Recurrence{
		ID:               "internet",
		ProfileID:        "personal",
		Name:             "Internet",
		Purpose:          "Home connection",
		Amount:           12000,
		Day:              31,
		Currency:         "BRL",
		ValidFrom:        "2026-01",
		Method:           MethodAccount,
		PaymentReference: "bank",
	}
}

func TestRecurrenceCalendar(t *testing.T) {
	recurrence := recurrenceFixture()

	cases := map[string]string{
		"2026-01": "2026-01-31",
		"2026-02": "2026-02-28",
		"2026-04": "2026-04-30",
		"2028-02": "2028-02-29",
		"2028-12": "2028-12-31",
	}

	for competence, expected := range cases {
		occurrence, err := recurrence.Generate(competence)

		if err != nil {
			t.Fatal(err)
		}

		if occurrence.DueDate != expected {
			t.Fatalf(
				"%s: got %s, want %s",
				competence, occurrence.DueDate, expected,
			)
		}
	}
}

func TestRecurrenceIdempotency(t *testing.T) {
	recurrence := recurrenceFixture()

	first, err := recurrence.Generate("2026-01")
	if err != nil {
		t.Fatal(err)
	}

	second, err := recurrence.Generate("2026-01")
	if err != nil || first != second {
		t.Fatalf("unstable occurrence: %v", err)
	}

	next, err := recurrence.Generate("2026-02")
	if err != nil || first.ID == next.ID {
		t.Fatal("different months share occurrence ID")
	}

	recurrence.ProfileID = "family"

	other, err := recurrence.Generate("2026-01")
	if err != nil || first.ID == other.ID {
		t.Fatal("different profiles share occurrence ID")
	}
}

func TestRecurrenceVersions(t *testing.T) {
	old := recurrenceFixture()
	old.ValidUntil = "2026-12"

	next := old
	next.ValidFrom = "2027-01"
	next.ValidUntil = ""
	next.Amount = 15000

	versions := []Recurrence{old, next}

	december, err := GenerateOccurrences(
		versions, "2026-12",
	)

	if err != nil || len(december) != 1 ||
		december[0].Amount != 12000 {
		t.Fatalf("invalid December: %v", err)
	}

	january, err := GenerateOccurrences(
		versions, "2027-01",
	)

	if err != nil || len(january) != 1 ||
		january[0].Amount != 15000 {
		t.Fatalf("invalid January: %v", err)
	}

	next.ValidFrom = "2026-12"

	if err := ValidateRecurrenceVersions(
		[]Recurrence{old, next},
	); !errors.Is(err, ErrRecurrenceOverlap) {
		t.Fatalf("expected overlap rejection: %v", err)
	}
}

func TestRecurrenceInactive(t *testing.T) {
	recurrence := recurrenceFixture()
	recurrence.ValidUntil = "2026-06"

	for _, month := range []string{
		"2025-12", "2026-07",
	} {
		if _, err := recurrence.Generate(month); !errors.Is(err, ErrRecurrenceInactive) {
			t.Fatalf("expected inactive: %v", err)
		}
	}

	occurrences, err := GenerateOccurrences(
		[]Recurrence{recurrence}, "2026-07",
	)

	if err != nil || len(occurrences) != 0 {
		t.Fatalf("inactive occurrence generated: %v", err)
	}
}

func TestRecurrenceCardOccurrence(t *testing.T) {
	recurrence := recurrenceFixture()
	recurrence.Method = MethodCard
	recurrence.PaymentReference = "credit-card"

	result, err := GenerateOccurrences(
		[]Recurrence{recurrence}, "2026-05",
	)

	if err != nil || len(result) != 1 {
		t.Fatalf("expected one occurrence: %v", err)
	}

	if result[0].Method != MethodCard ||
		result[0].PaymentReference != "credit-card" {
		t.Fatal("payment reference lost")
	}

	expense, err := result[0].Expense()

	if err != nil ||
		expense.Kind != Predictable ||
		expense.Amount != recurrence.Amount {
		t.Fatalf("invalid expense conversion: %v", err)
	}

	position, err := expense.Position(0)

	if err != nil ||
		position.Status != Pending ||
		position.Outstanding != recurrence.Amount {
		t.Fatal("occurrence incorrectly treated as paid")
	}
}

func TestRecurrenceValidation(t *testing.T) {
	cases := map[string]func(*Recurrence){
		"id": func(r *Recurrence) {
			r.ID = ""
		},
		"profile": func(r *Recurrence) {
			r.ProfileID = ""
		},
		"name": func(r *Recurrence) {
			r.Name = ""
		},
		"purpose": func(r *Recurrence) {
			r.Purpose = ""
		},
		"zero": func(r *Recurrence) {
			r.Amount = 0
		},
		"negative": func(r *Recurrence) {
			r.Amount = -1
		},
		"day_zero": func(r *Recurrence) {
			r.Day = 0
		},
		"day_32": func(r *Recurrence) {
			r.Day = 32
		},
		"currency": func(r *Recurrence) {
			r.Currency = "USD"
		},
		"month": func(r *Recurrence) {
			r.ValidFrom = "2026-13"
		},
		"period": func(r *Recurrence) {
			r.ValidUntil = "2025-12"
		},
		"method": func(r *Recurrence) {
			r.Method = "invalid"
		},
		"reference": func(r *Recurrence) {
			r.PaymentReference = ""
		},
		"undefined_reference": func(r *Recurrence) {
			r.Method = MethodUndefined
		},
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			recurrence := recurrenceFixture()
			mutate(&recurrence)

			if err := recurrence.Validate(); !errors.Is(err, ErrInvalidRecurrence) {
				t.Fatalf("expected rejection: %v", err)
			}
		})
	}
}
