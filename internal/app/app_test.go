package app

import (
	"context"
	"path/filepath"
	"testing"
)

func TestApplicationStartup(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "alece.db")

	for i := 0; i < 2; i++ {
		application, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}

		var count int
		err = application.db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM schema_migrations",
		).Scan(&count)

		closeErr := application.Close()

		if err != nil {
			t.Fatal(err)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		if count != 27 {
			t.Fatalf("unexpected migration count: got %d, want 27", count)
		}
	}
}
