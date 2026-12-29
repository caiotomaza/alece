package accounts

import "alece/internal/ledger"

type Balance struct {
	AccountID string        `json:"account_id"`
	Currency  string        `json:"currency"`
	AsOf      string        `json:"as_of"`
	Amount    *ledger.Cents `json:"amount_cents"`
}

type BalanceSummary struct {
	ProfileID       string        `json:"profile_id"`
	Currency        string        `json:"currency"`
	AsOf            string        `json:"as_of"`
	KnownSubtotal   ledger.Cents  `json:"known_subtotal_cents"`
	Total           *ledger.Cents `json:"total_cents"`
	UnknownAccounts int           `json:"unknown_accounts"`
	Accounts        []Balance     `json:"accounts"`
}

func Summarize(
	profileID, date string,
	balances []Balance,
) (BalanceSummary, error) {
	result := BalanceSummary{
		ProfileID: profileID,
		Currency:  "BRL",
		AsOf:      date,
		Accounts:  make([]Balance, 0, len(balances)),
	}

	seen := make(map[string]bool)

	for _, balance := range balances {
		if balance.Currency != "BRL" ||
			balance.AsOf != date ||
			balance.AccountID == "" ||
			seen[balance.AccountID] {
			return BalanceSummary{}, ErrInvalidInput
		}

		seen[balance.AccountID] = true

		if balance.Amount == nil {
			result.UnknownAccounts++
		} else {
			var err error
			result.KnownSubtotal, err =
				result.KnownSubtotal.Add(*balance.Amount)

			if err != nil {
				return BalanceSummary{}, err
			}
		}

		result.Accounts = append(result.Accounts, balance)
	}

	if result.UnknownAccounts == 0 {
		total := result.KnownSubtotal
		result.Total = &total
	}

	return result, nil
}
