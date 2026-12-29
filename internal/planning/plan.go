package planning

import (
	"alece/internal/expenses"
	"alece/internal/ledger"
	"strings"
)

type Plan struct {
	Consumption                                                  ledger.Cents
	DevelopmentAccount, AssetsAccount, ConsumptionAccount        string
	Revision                                                     int
	Essential, Strategic, Optional, Development, Assets, Reserve ledger.Cents
	Months                                                       int
	ReserveAccount                                               string
	Sources                                                      []Source
}
type Source struct {
	Holidays []int
	Name     string
	Day      int
	Working  bool
	Expected ledger.Cents
}

func (next Plan) Validate() error {
	if next.Months < 0 || next.Months > 1200 || len(next.Sources) > 100 {
		return expenses.ErrInvalidExpense
	}
	var total ledger.Cents
	var err error
	for _, v := range []ledger.Cents{next.Essential, next.Strategic, next.Optional, next.Development, next.Assets, next.Consumption, next.Reserve} {
		if v < 0 {
			return expenses.ErrInvalidExpense
		}
		total, err = total.Add(v)
		if err != nil {
			return err
		}
	}
	for _, s := range next.Sources {
		for _, d := range s.Holidays {
			if d < 1 || d > 31 {
				return expenses.ErrInvalidExpense
			}
		}
		if strings.TrimSpace(s.Name) == "" || s.Expected < 0 || s.Day < 1 || s.Day > 31 || s.Working && s.Day > 20 {
			return expenses.ErrInvalidExpense
		}
	}
	return nil
}
