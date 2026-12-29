package smoke

import (
    "database/sql"
    "testing"

    _ "modernc.org/sqlite"
)

func TestSQLite(t *testing.T) {
    db, err := sql.Open("sqlite", ":memory:")
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()

    var result int
    if err := db.QueryRow("SELECT 1").Scan(&result); err != nil {
        t.Fatal(err)
    }
    if result != 1 {
        t.Fatalf("unexpected result: %d", result)
    }
}