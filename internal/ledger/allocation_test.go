package ledger

import (
	"math"
	"reflect"
	"testing"
)

func TestAllocate(t *testing.T) {
	tests := []struct {
		total   Cents
		weights []int64
		want    []Cents
	}{
		{12000, []int64{7, 5}, []Cents{7000, 5000}},
		{100, []int64{1, 1, 1}, []Cents{34, 33, 33}},
		{1, []int64{0, 1}, []Cents{0, 1}},
		{0, []int64{1, 1}, []Cents{0, 0}},
		{math.MaxInt64, []int64{math.MaxInt64}, []Cents{math.MaxInt64}},
	}

	for _, tc := range tests {
		got, err := Allocate(tc.total, tc.weights)

		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("allocation mismatch: %v", got)
		}

		var sum Cents
		for _, amount := range got {
			sum, err = sum.Add(amount)
			if err != nil {
				t.Fatal(err)
			}
		}

		if sum != tc.total {
			t.Fatal("allocation lost monetary units")
		}
	}
}

func TestInvalidAllocation(t *testing.T) {
	tests := []struct {
		total   Cents
		weights []int64
	}{
		{-1, []int64{1}},
		{100, nil},
		{100, []int64{0, 0}},
		{100, []int64{1, -1}},
	}

	for _, tc := range tests {
		if _, err := Allocate(
			tc.total, tc.weights,
		); err == nil {
			t.Fatal("invalid allocation accepted")
		}
	}
}
