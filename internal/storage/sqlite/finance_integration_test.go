package sqlite

import (
	"context"
	"testing"
	"time"

	"alece/internal/accounts"
	"alece/internal/cards"
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/income"
	"alece/internal/ledger"
)

func TestFinanceIntegratedLifecycle(t *testing.T) {
	ctx := context.Background()
	db := migrationTestDB(t)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	equal := func(name string, got, want ledger.Cents) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %s, want %s",
				name, got.String(), want.String())
		}
	}

	must(Migrate(ctx, db))

	users, err := NewIdentityRepository(db)
	must(err)

	_, err = users.Bootstrap(ctx, identity.Registration{
		DisplayName: "Integration Admin",
		Username:    "integrationadmin",
		Email:       "integration@example.test",
		Password:    "integration-test",
	})
	must(err)

	token, err := users.Login(
		ctx, "integrationadmin", "integration-test",
	)
	must(err)

	accountRepo := NewAccountsRepository(db)
	expenseRepo := NewExpensesRepository(db)
	movementRepo := NewMovementsRepository(db)
	cardRepo := NewCardsRepository(db)
	financeRepo := NewFinanceRepository(db)

	profile, err := accountRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Integration profile",
			Timezone: "America/Fortaleza",
		},
	)
	must(err)

	now := time.Now().UTC()
	month := time.Date(
		now.Year(), now.Month(), 1,
		12, 0, 0, 0, time.UTC,
	).AddDate(0, -2, 0)

	date := month.Format("2006-01-02")
	competence := month.Format("2006-01")
	nextDate := month.AddDate(0, 1, 0).Format("2006-01-02")
	nextCompetence := month.AddDate(0, 1, 0).Format("2006-01")

	opening := ledger.Cents(100000)

	bank, err := accountRepo.CreateAccount(
		ctx, token, profile.ID, accounts.AccountInput{
			Name:           "Bank",
			Kind:           accounts.Bank,
			Owner:          "Integration",
			Institution:    "Test Bank",
			Currency:       "BRL",
			OpeningBalance: &opening,
			ReferenceDate:  date,
		},
	)
	must(err)

	zero := ledger.Cents(0)

	wallet, err := accountRepo.CreateAccount(
		ctx, token, profile.ID, accounts.AccountInput{
			Name:           "Wallet",
			Kind:           accounts.Cash,
			Owner:          "Integration",
			Currency:       "BRL",
			OpeningBalance: &zero,
			ReferenceDate:  date,
		},
	)
	must(err)

	_, err = movementRepo.RecordIncome(
		ctx, token, profile.ID, income.Receipt{
			Source:         "Salary",
			AccountID:      bank.ID,
			Competence:     competence,
			EffectiveDate:  date,
			Amount:         200000,
			IdempotencyKey: "integration-income",
		},
	)
	must(err)

	_, err = movementRepo.Transfer(
		ctx, token, profile.ID, accounts.Transfer{
			FromAccountID:  bank.ID,
			ToAccountID:    wallet.ID,
			Amount:         20000,
			EffectiveDate:  date,
			IdempotencyKey: "integration-transfer",
		},
	)
	must(err)

	expense, err := expenseRepo.CreateExpense(
		ctx, token, profile.ID, expenses.Expense{
			Name:       "Direct expense",
			Kind:       expenses.Unexpected,
			Amount:     12000,
			Date:       date,
			Competence: competence,
			Currency:   "BRL",
		},
	)
	must(err)

	payment, err := expenseRepo.Settle(
		ctx, token, profile.ID, expense.ID,
		expenses.PaymentRequest{
			Date:           date,
			Mode:           expenses.PartialPayment,
			IdempotencyKey: "integration-expense",
			Sources: []expenses.Funding{
				{AccountID: bank.ID, Amount: 5000},
				{AccountID: wallet.ID, Amount: 2000},
			},
		},
	)
	must(err)

	card, err := cardRepo.CreateCard(
		ctx, token, profile.ID, cards.Card{
			Name:             "Integration card",
			Issuer:           "Test Bank",
			Currency:         "BRL",
			ClosingDay:       10,
			DueDay:           20,
			PaymentAccountID: bank.ID,
		},
	)
	must(err)

	_, err = cardRepo.CreatePurchase(
		ctx, token, profile.ID, card.ID,
		"integration-purchase",
		cards.Purchase{
			Name:         "Installment purchase",
			Date:         date,
			Currency:     "BRL",
			Amount:       15000,
			Installments: 3,
		},
	)
	must(err)

	invoices, err := cardRepo.ListInvoices(
		ctx, token, profile.ID, card.ID,
	)
	must(err)

	if len(invoices) != 3 {
		t.Fatalf("expected three invoices, got %d", len(invoices))
	}

	for _, invoice := range invoices {
		equal("installment", invoice.Amount, 5000)
	}

	_, err = cardRepo.PayInvoice(
		ctx, token, profile.ID, invoices[0].ID,
		cards.PaymentRequest{
			Date:           date,
			Partial:        true,
			IdempotencyKey: "integration-invoice",
			Sources: []cards.Funding{
				{AccountID: bank.ID, Amount: 3000},
			},
		},
	)
	must(err)

	summary, err := financeRepo.MonthlySummary(
		ctx, token, profile.ID, competence,
	)
	must(err)

	equal("direct expenses", summary.DirectExpenses, 12000)
	equal("direct settled", summary.DirectSettled, 7000)
	equal("direct outstanding", summary.DirectOutstanding, 5000)
	equal("card purchases", summary.CardPurchases, 15000)
	equal("invoice amount", summary.CardInvoiceAmount, 5000)
	equal("invoice paid", summary.CardInvoicePaid, 3000)
	equal("invoice remaining", summary.CardInvoiceRemaining, 2000)
	equal("income competence", summary.PlannedIncomeReceived, 200000)
	equal("cash income", summary.CashIncome, 200000)
	equal("cash expense payments", summary.CashExpensePayments, 7000)
	equal("cash invoice payments", summary.CashInvoicePayments, 3000)
	equal("cash outflow", summary.CashOutflow, 10000)
	equal("net cash flow", summary.NetCashFlow, 190000)

	balance, err := accountRepo.Balances(
		ctx, token, profile.ID, date,
	)
	must(err)

	if balance.Total == nil {
		t.Fatal("known balance became unknown")
	}

	equal("total balance", *balance.Total, 290000)

	t.Log("Consumption, installments, transfers and cash: OK")

	_, err = movementRepo.ReverseMovement(
		ctx, token, profile.ID,
		payment.EventID, "integration-reversal", nextDate,
	)
	must(err)

	originalMonth, err := financeRepo.MonthlySummary(
		ctx, token, profile.ID, competence,
	)
	must(err)

	equal("reversed expense position", originalMonth.DirectSettled, 0)
	equal("restored outstanding", originalMonth.DirectOutstanding, 12000)
	equal("historical cash outflow", originalMonth.CashOutflow, 10000)

	followingMonth, err := financeRepo.MonthlySummary(
		ctx, token, profile.ID, nextCompetence,
	)
	must(err)

	equal("following invoice", followingMonth.CardInvoiceAmount, 5000)
	equal("no repeated consumption", followingMonth.CardPurchases, 0)
	equal("reversal cash", followingMonth.CashExpensePayments, -7000)
	equal("reversal net cash", followingMonth.NetCashFlow, 7000)

	balance, err = accountRepo.Balances(
		ctx, token, profile.ID, nextDate,
	)
	must(err)

	if balance.Total == nil {
		t.Fatal("unknown balance after reversal")
	}

	equal("balance after reversal", *balance.Total, 297000)

	t.Log("Cross-month reversal and historical cash: OK")

	other, err := accountRepo.CreateProfile(
		ctx, token, accounts.ProfileInput{
			Name:     "Isolated profile",
			Timezone: "America/Fortaleza",
		},
	)
	must(err)

	isolated, err := financeRepo.MonthlySummary(
		ctx, token, other.ID, competence,
	)
	must(err)

	equal("isolated expenses", isolated.DirectExpenses, 0)
	equal("isolated income", isolated.CashIncome, 0)
	equal("isolated purchases", isolated.CardPurchases, 0)
	equal("isolated cash", isolated.CashOutflow, 0)

	common, err := users.CreateUser(
		ctx, token, identity.Registration{
			DisplayName: "Common user",
			Username:    "integrationcommon",
			Email:       "common-integration@example.test",
			Password:    "common-test",
		},
		identity.Common,
	)
	must(err)

	commonToken, err := users.Login(
		ctx, "integrationcommon", "common-test",
	)
	must(err)

	if _, err := financeRepo.MonthlySummary(
		ctx, commonToken, profile.ID, competence,
	); err == nil {
		t.Fatal("unauthorized profile access")
	}

	must(users.SetPermissions(
		ctx, token, common.ID, profile.ID,
		identity.Permissions{View: true},
	))

	permitted, err := financeRepo.MonthlySummary(
		ctx, commonToken, profile.ID, competence,
	)
	must(err)

	equal("authorized summary", permitted.DirectExpenses, 12000)

	must(users.SetPermissions(
		ctx, token, common.ID, profile.ID,
		identity.Permissions{},
	))

	if _, err := financeRepo.MonthlySummary(
		ctx, commonToken, profile.ID, competence,
	); err == nil {
		t.Fatal("revoked permission remained active")
	}

	t.Log("Profile isolation and immediate permission revocation: OK")
}
