package accounts

import (
	"testing"

	"alece/internal/ledger"
)

func TestBalanceSummaryKnown(t *testing.T) {
	bank := ledger.Cents(7000)
	wallet := ledger.Cents(5000)
	date := "2026-12-21"

	result, err := Summarize("profile", date, []Balance{
		{
			AccountID: "bank",
			Currency:  "BRL",
			AsOf:      date,
			Amount:    &bank,
		},
		{
			AccountID: "wallet",
			Currency:  "BRL",
			AsOf:      date,
			Amount:    &wallet,
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if result.Total == nil ||
		*result.Total != 12000 ||
		result.UnknownAccounts != 0 {
		t.Fatalf("unexpected summary: %+v", result)
	}
}

func TestBalanceSummaryUnknown(t *testing.T) {
	zero := ledger.Cents(0)
	date := "2026-12-21"

	result, err := Summarize("profile", date, []Balance{
		{
			AccountID: "known",
			Currency:  "BRL",
			AsOf:      date,
			Amount:    &zero,
		},
		{
			AccountID: "unknown",
			Currency:  "BRL",
			AsOf:      date,
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if result.Total != nil ||
		result.UnknownAccounts != 1 ||
		result.KnownSubtotal != 0 {
		t.Fatalf("unknown balance lost: %+v", result)
	}
}

func TestBalanceSummaryOverflow(t *testing.T) {
	maximum := ledger.Cents(9223372036854775807)
	one := ledger.Cents(1)
	date := "2026-12-21"

	_, err := Summarize("profile", date, []Balance{
		{"a", "BRL", date, &maximum},
		{"b", "BRL", date, &one},
	})

	if err == nil {
		t.Fatal("expected overflow")
	}
}

func TestBalanceSummaryDuplicate(t *testing.T) {
	zero := ledger.Cents(0)
	date := "2026-12-21"
	balance := Balance{"a", "BRL", date, &zero}

	_, err := Summarize(
		"profile", date, []Balance{balance, balance},
	)

	if err == nil {
		t.Fatal("duplicate account accepted")
	}
}
