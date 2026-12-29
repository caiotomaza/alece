package planning

import (
	"math"
	"testing"
)

func TestValidate(t *testing.T) {
	p := Plan{Essential: 150000, Months: 9, Sources: []Source{{Name: "Fonte", Day: 5, Working: true}}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Assets = math.MaxInt64
	if p.Validate() == nil {
		t.Fatal("sum overflow")
	}
	p.Assets = 0
	p.Sources[0].Day = 31
	if p.Validate() == nil {
		t.Fatal("invalid business day")
	}
}
