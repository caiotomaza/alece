package ledger

import (
	"errors"
	"math/big"
	"sort"
)

var ErrInvalidAllocation = errors.New("invalid allocation")

// Allocate distributes a nonnegative amount proportionally.
// Remaining cents are assigned by largest remainder.
// Equal remainders preserve the original input order.
func Allocate(total Cents, weights []int64) ([]Cents, error) {
	if total < 0 || len(weights) == 0 {
		return nil, ErrInvalidAllocation
	}

	denominator := new(big.Int)

	for _, weight := range weights {
		if weight < 0 {
			return nil, ErrInvalidAllocation
		}

		denominator.Add(
			denominator,
			big.NewInt(weight),
		)
	}

	if denominator.Sign() == 0 {
		return nil, ErrInvalidAllocation
	}

	type remainder struct {
		index int
		value *big.Int
	}

	result := make([]Cents, len(weights))
	remainders := make([]remainder, 0, len(weights))
	var allocated Cents

	for i, weight := range weights {
		product := new(big.Int).Mul(
			big.NewInt(int64(total)),
			big.NewInt(weight),
		)

		quotient := new(big.Int)
		rest := new(big.Int)

		quotient.QuoRem(
			product,
			denominator,
			rest,
		)

		if !quotient.IsInt64() {
			return nil, ErrOverflow
		}

		result[i] = Cents(quotient.Int64())

		var err error
		allocated, err = allocated.Add(result[i])
		if err != nil {
			return nil, err
		}

		remainders = append(
			remainders,
			remainder{i, rest},
		)
	}

	sort.SliceStable(
		remainders,
		func(i, j int) bool {
			return remainders[i].value.Cmp(
				remainders[j].value,
			) > 0
		},
	)

	remaining := total - allocated

	if remaining < 0 || remaining >= Cents(len(weights)) {
		return nil, ErrInvalidAllocation
	}

	for i := Cents(0); i < remaining; i++ {
		index := remainders[int(i)].index
		result[index]++
	}

	return result, nil
}
