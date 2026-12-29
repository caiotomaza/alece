package income

import (
	"testing"
	"time"

	"alece/internal/ledger"
)

func TestReceiptEvent(t *testing.T) {
	r := Receipt{
		Source:         "Salario",
		AccountID:      "bank",
		Competence:     "2026-12",
		EffectiveDate:  "2027-01-05",
		Amount:         ledger.Cents(350000),
		IdempotencyKey: "receipt-1",
	}

	event, err := r.Event(
		"event-1", "profile-1", "user-1",
		"receipt-1", "system:income:BRL", time.Now().UTC(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(event.Postings) != 2 ||
		event.Postings[0].Side != ledger.Debit ||
		event.Postings[0].AccountID != "bank" ||
		event.Postings[0].Amount != 350000 ||
		event.Postings[1].Side != ledger.Credit {
		t.Fatalf("unexpected event: %+v", event)
	}

	if event.EffectiveDate != "2027-01-05" {
		t.Fatal("effective date was not preserved")
	}
}

func TestReceiptValidation(t *testing.T) {
	valid := Receipt{
		Source:         "Salario",
		AccountID:      "bank",
		Competence:     "2026-12",
		EffectiveDate:  "2026-12-05",
		Amount:         10000,
		IdempotencyKey: "receipt-1",
	}

	cases := map[string]func(*Receipt){
		"zero":       func(r *Receipt) { r.Amount = 0 },
		"negative":   func(r *Receipt) { r.Amount = -1 },
		"source":     func(r *Receipt) { r.Source = "" },
		"account":    func(r *Receipt) { r.AccountID = "" },
		"competence": func(r *Receipt) { r.Competence = "2026-13" },
		"date":       func(r *Receipt) { r.EffectiveDate = "2026-02-30" },
		"key":        func(r *Receipt) { r.IdempotencyKey = "" },
	}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			input := valid
			change(&input)
			if _, err := input.Normalize(); err == nil {
				t.Fatal("expected invalid receipt")
			}
		})
	}
}
