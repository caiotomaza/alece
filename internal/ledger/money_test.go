package ledger

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
)

func TestDecimalExactness(t *testing.T) {
	a, err := ParseDecimal("0.10")
	if err != nil {
		t.Fatal(err)
	}

	b, err := ParseDecimal("0.20")
	if err != nil {
		t.Fatal(err)
	}

	sum, err := a.Add(b)
	if err != nil {
		t.Fatal(err)
	}

	if sum != 30 || sum.Decimal() != "0.30" {
		t.Fatal("inexact monetary calculation")
	}
}

func TestDecimalParsing(t *testing.T) {
	tests := map[string]Cents{
		"0":                     0,
		"0.01":                  1,
		"1.2":                   120,
		"120.00":                12000,
		"-12.50":                -1250,
		"92233720368547758.07":  math.MaxInt64,
		"-92233720368547758.08": math.MinInt64,
	}

	for input, expected := range tests {
		got, err := ParseDecimal(input)

		if err != nil || got != expected {
			t.Fatalf("parse failed: %q", input)
		}

		roundtrip, err := ParseDecimal(got.Decimal())
		if err != nil || roundtrip != got {
			t.Fatalf("roundtrip failed: %q", input)
		}
	}
}

func TestInvalidAmounts(t *testing.T) {
	inputs := []string{
		"",
		" ",
		"1.001",
		"1,25",
		"1e3",
		"NaN",
		"Infinity",
		"+1",
		"01",
		"1.",
		".5",
		"92233720368547758.08",
		"-92233720368547758.09",
	}

	for _, input := range inputs {
		if _, err := ParseDecimal(input); err == nil {
			t.Fatalf("accepted invalid amount: %q", input)
		}
	}
}

func TestOverflow(t *testing.T) {
	max := Cents(math.MaxInt64)
	min := Cents(math.MinInt64)

	if _, err := max.Add(1); !errors.Is(err, ErrOverflow) {
		t.Fatal("positive overflow not detected")
	}

	if _, err := min.Add(-1); !errors.Is(err, ErrOverflow) {
		t.Fatal("negative overflow not detected")
	}

	if _, err := min.Sub(1); !errors.Is(err, ErrOverflow) {
		t.Fatal("subtraction underflow not detected")
	}

	if _, err := max.Sub(-1); !errors.Is(err, ErrOverflow) {
		t.Fatal("subtraction overflow not detected")
	}

	if _, err := min.Negate(); !errors.Is(err, ErrOverflow) {
		t.Fatal("negation overflow not detected")
	}

	got, err := min.Sub(min)
	if err != nil || got != 0 {
		t.Fatal("valid subtraction rejected")
	}
}

func TestJSONMoney(t *testing.T) {
	value := Cents(12000)

	data, err := json.Marshal(value)
	if err != nil || string(data) != `"12000"` {
		t.Fatal("money must be serialized as a string")
	}

	var parsed Cents

	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}

	if parsed != value {
		t.Fatal("JSON roundtrip failed")
	}

	for _, input := range []string{
		`12000`,
		`null`,
		`"12.5"`,
		`"1e3"`,
		`true`,
	} {
		if err := json.Unmarshal(
			[]byte(input), &parsed,
		); err == nil {
			t.Fatalf("invalid JSON accepted: %s", input)
		}
	}
}

func TestUnknownIsNotZero(t *testing.T) {
	type payload struct {
		Amount *Cents `json:"amount_cents"`
	}

	var unknown payload
	if err := json.Unmarshal(
		[]byte(`{"amount_cents":null}`),
		&unknown,
	); err != nil {
		t.Fatal(err)
	}

	var zero payload
	if err := json.Unmarshal(
		[]byte(`{"amount_cents":"0"}`),
		&zero,
	); err != nil {
		t.Fatal(err)
	}

	if unknown.Amount != nil ||
		zero.Amount == nil ||
		*zero.Amount != 0 {
		t.Fatal("unknown and zero were confused")
	}
}

func FuzzCentsRoundtrip(f *testing.F) {
	f.Add(int64(0))
	f.Add(int64(12000))
	f.Add(int64(-1250))
	f.Add(int64(math.MaxInt64))
	f.Add(int64(math.MinInt64))

	f.Fuzz(func(t *testing.T, value int64) {
		original := Cents(value)

		parsed, err := ParseCents(original.String())
		if err != nil || parsed != original {
			t.Fatal("integer roundtrip failed")
		}

		parsed, err = ParseDecimal(original.Decimal())
		if err != nil || parsed != original {
			t.Fatal("decimal roundtrip failed")
		}
	})
}
