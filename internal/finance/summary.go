package finance

import "alece/internal/ledger"

// MonthlySummary keeps obligations, consumption and cash
// movements separate. These dimensions must not be added
// together as if they represented independent expenses.
type MonthlySummary struct {
	ProfileID  string `json:"profile_id"`
	Competence string `json:"competence"`
	Currency   string `json:"currency"`

	DirectExpenses    ledger.Cents `json:"direct_expenses_cents"`
	DirectSettled     ledger.Cents `json:"direct_settled_cents"`
	DirectOutstanding ledger.Cents `json:"direct_outstanding_cents"`

	CardForecast         ledger.Cents `json:"card_forecast_cents"`
	CardPurchases        ledger.Cents `json:"card_purchases_cents"`
	CardInvoiceAmount    ledger.Cents `json:"card_invoice_amount_cents"`
	CardInvoicePaid      ledger.Cents `json:"card_invoice_paid_cents"`
	CardInvoiceRemaining ledger.Cents `json:"card_invoice_remaining_cents"`

	PlannedIncomeReceived ledger.Cents `json:"income_by_competence_cents"`
	CashIncome            ledger.Cents `json:"cash_income_cents"`
	CashExpensePayments   ledger.Cents `json:"cash_expense_payments_cents"`
	CashInvoicePayments   ledger.Cents `json:"cash_invoice_payments_cents"`
	CashOutflow           ledger.Cents `json:"cash_outflow_cents"`
	NetCashFlow           ledger.Cents `json:"net_cash_flow_cents"`
}

// Calculate derives totals using checked integer arithmetic.
func (s MonthlySummary) Calculate() (MonthlySummary, error) {
	var err error

	s.DirectOutstanding, err = s.DirectExpenses.Sub(s.DirectSettled)
	if err != nil {
		return MonthlySummary{}, err
	}

	s.CardInvoiceRemaining, err = s.CardInvoiceAmount.Sub(s.CardInvoicePaid)
	if err != nil {
		return MonthlySummary{}, err
	}

	s.CashOutflow, err = s.CashExpensePayments.Add(s.CashInvoicePayments)
	if err != nil {
		return MonthlySummary{}, err
	}

	s.NetCashFlow, err = s.CashIncome.Sub(s.CashOutflow)
	if err != nil {
		return MonthlySummary{}, err
	}

	return s, nil
}
