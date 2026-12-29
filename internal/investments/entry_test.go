package investments

import "testing"

func TestNormalize(t *testing.T) {
	e := Entry{Kind: "goal", ID: "00000000-0000-0000-0000-000000000001", Name: " Meta ", Amount: 1, Priority: 1, Category: "Reserve"}
	if e.Normalize() {
		t.Fatal("reserved goal")
	}
	e.Category = "Assets"
	if !e.Normalize() || e.Name != "Meta" {
		t.Fatal("valid goal")
	}
	e.Kind = "deposit"
	e.Date = "2026-02-29"
	e.Institution = "Banco"
	if e.Normalize() {
		t.Fatal("invalid date")
	}
	e.Date = "2028-02-29"
	if !e.Normalize() {
		t.Fatal("leap day")
	}
}
