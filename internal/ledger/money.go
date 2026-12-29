package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrInvalidAmount = errors.New("invalid monetary amount")
	ErrOverflow      = errors.New("monetary overflow")
)

var centsPattern = regexp.MustCompile(
	`^-?(0|[1-9][0-9]*)$`,
)

var decimalPattern = regexp.MustCompile(
	`^-?(0|[1-9][0-9]*)(\.[0-9]{1,2})?$`,
)

// Cents represents an exact monetary amount in minor units.
type Cents int64

func ParseCents(value string) (Cents, error) {
	if len(value) > 20 || !centsPattern.MatchString(value) {
		return 0, ErrInvalidAmount
	}

	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, ErrOverflow
	}

	return Cents(n), nil
}

// ParseDecimal accepts a canonical decimal amount.
// Localized input must be normalized by the caller.
func ParseDecimal(value string) (Cents, error) {
	if len(value) > 22 || !decimalPattern.MatchString(value) {
		return 0, ErrInvalidAmount
	}

	negative := strings.HasPrefix(value, "-")
	value = strings.TrimPrefix(value, "-")

	parts := strings.SplitN(value, ".", 2)
	fraction := "00"

	if len(parts) == 2 {
		fraction = parts[1]
		if len(fraction) == 1 {
			fraction += "0"
		}
	}

	digits := parts[0] + fraction

	n, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return 0, ErrInvalidAmount
	}

	if negative {
		n.Neg(n)
	}

	if !n.IsInt64() {
		return 0, ErrOverflow
	}

	return Cents(n.Int64()), nil
}

func (c Cents) String() string {
	return strconv.FormatInt(int64(c), 10)
}

func (c Cents) Decimal() string {
	value := c.String()
	sign := ""

	if strings.HasPrefix(value, "-") {
		sign = "-"
		value = value[1:]
	}

	for len(value) < 3 {
		value = "0" + value
	}

	position := len(value) - 2

	return sign + value[:position] + "." + value[position:]
}

func (c Cents) Add(other Cents) (Cents, error) {
	a, b := int64(c), int64(other)

	if b > 0 && a > math.MaxInt64-b {
		return 0, ErrOverflow
	}

	if b < 0 && a < math.MinInt64-b {
		return 0, ErrOverflow
	}

	return Cents(a + b), nil
}

func (c Cents) Sub(other Cents) (Cents, error) {
	a, b := int64(c), int64(other)

	if b > 0 && a < math.MinInt64+b {
		return 0, ErrOverflow
	}

	if b < 0 && a > math.MaxInt64+b {
		return 0, ErrOverflow
	}

	return Cents(a - b), nil
}

func (c Cents) Negate() (Cents, error) {
	if int64(c) == math.MinInt64 {
		return 0, ErrOverflow
	}

	return -c, nil
}

func (c Cents) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.String())
}

func (c *Cents) UnmarshalJSON(data []byte) error {
	if c == nil {
		return ErrInvalidAmount
	}

	if len(data) == 0 || data[0] != '"' {
		return fmt.Errorf(
			"%w: expected integer string",
			ErrInvalidAmount,
		)
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return ErrInvalidAmount
	}

	parsed, err := ParseCents(value)
	if err != nil {
		return err
	}

	*c = parsed
	return nil
}
