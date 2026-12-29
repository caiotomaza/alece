package finance

import (
	"math"
	"testing"

	"alece/internal/ledger"
)

func TestMonthlySummaryCalculation(t *testing.T) {
	input := MonthlySummary{
		DirectExpenses:      12000,
		DirectSettled:       7000,
		CardForecast:        3990,
		CardPurchases:       15000,
		CardInvoiceAmount:   5000,
		CardInvoicePaid:     3000,
		CashIncome:          200000,
		CashExpensePayments: 7000,
		CashInvoicePayments: 3000,
	}

	got, err := input.Calculate()
	if err != nil {
		t.Fatal(err)
	}

	if got.DirectOutstanding != 5000 {
		t.Fatal("incorrect direct outstanding")
	}

	if got.CardInvoiceRemaining != 2000 {
		t.Fatal("incorrect invoice outstanding")
	}

	if got.CashOutflow != 10000 {
		t.Fatal("double counted cash outflow")
	}

	if got.NetCashFlow != 190000 {
		t.Fatal("incorrect cash flow")
	}

	if got.CardForecast != 3990 ||
		got.CardPurchases != 15000 {
		t.Fatal("consumption and forecast were changed")
	}
}

func TestMonthlySummaryReversalCashFlow(t *testing.T) {
	input := MonthlySummary{
		CashExpensePayments: -7000,
		CashInvoicePayments: 2000,
	}

	got, err := input.Calculate()
	if err != nil {
		t.Fatal(err)
	}

	if got.CashOutflow != -5000 ||
		got.NetCashFlow != 5000 {
		t.Fatal("incorrect reversal cash flow")
	}
}

func TestMonthlySummaryOverflow(t *testing.T) {
	input := MonthlySummary{
		CashExpensePayments: ledger.Cents(math.MaxInt64),
		CashInvoicePayments: 1,
	}

	if _, err := input.Calculate(); err == nil {
		t.Fatal("overflow was not rejected")
	}
}
