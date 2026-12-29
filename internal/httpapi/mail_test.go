package httpapi

import (
	"context"
	"strings"
	"testing"
)

func TestMailDisabled(t *testing.T) {
	calls := 0
	m := mailer{send: func(ctx context.Context, from, pass, to string) error {
		calls++
		if to != "admin@example.test" {
			t.Fatal("destino")
		}
		return nil
	}}
	ctx := context.Background()
	m.test(ctx, "admin@example.test")
	if calls != 0 {
		t.Fatal("ativado")
	}
	if m.configure("test@example.test", "") == nil {
		t.Fatal("sem senha")
	}
	if err := m.configure("test@example.test", strings.Repeat("a", 16)); err != nil {
		t.Fatal(err)
	}
	m.test(ctx, "admin@example.test")
	m.test(ctx, "admin@example.test")
	if calls != 1 {
		t.Fatal("limite")
	}
	if err := m.configure("", ""); err != nil || m.status() != "" || m.secret != "" {
		t.Fatal("desligar")
	}
}
