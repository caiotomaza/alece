package accounts

import (
	"testing"
	"time"

	"alece/internal/ledger"
)

func TestTransferEvent(t *testing.T) {
	transfer := Transfer{
		FromAccountID:  "bank",
		ToAccountID:    "wallet",
		Amount:         7000,
		EffectiveDate:  "2026-12-21",
		IdempotencyKey: "transfer-1",
	}

	event, err := transfer.Event(
		"event-1", "profile-1", "user-1",
		"transfer-1", time.Now().UTC(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(event.Postings) != 2 {
		t.Fatal("expected two postings")
	}

	if event.Postings[0].AccountID != "wallet" ||
		event.Postings[0].Side != ledger.Debit ||
		event.Postings[1].AccountID != "bank" ||
		event.Postings[1].Side != ledger.Credit ||
		event.Postings[0].Amount != event.Postings[1].Amount {
		t.Fatalf("unexpected transfer: %+v", event)
	}
}

func TestTransferValidation(t *testing.T) {
	valid := Transfer{
		FromAccountID:  "bank",
		ToAccountID:    "wallet",
		Amount:         7000,
		EffectiveDate:  "2026-12-21",
		IdempotencyKey: "transfer-1",
	}

	cases := map[string]func(*Transfer){
		"same account": func(r *Transfer) {
			r.ToAccountID = r.FromAccountID
		},
		"zero":        func(r *Transfer) { r.Amount = 0 },
		"negative":    func(r *Transfer) { r.Amount = -1 },
		"source":      func(r *Transfer) { r.FromAccountID = "" },
		"destination": func(r *Transfer) { r.ToAccountID = "" },
		"date":        func(r *Transfer) { r.EffectiveDate = "invalid" },
		"key":         func(r *Transfer) { r.IdempotencyKey = "" },
	}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			input := valid
			change(&input)
			if err := input.Validate(); err == nil {
				t.Fatal("expected invalid transfer")
			}
		})
	}
}
