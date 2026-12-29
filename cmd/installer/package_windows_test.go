//go:build windows && installer_payload

package main

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Exercita o mesmo ZIP incorporado ao instalador sem tocar no registro ou nos atalhos.
func TestPackagedLifecycle(t *testing.T) {
	dir := t.TempDir()
	apply := func() {
		t.Helper()
		stage := t.TempDir()
		if err := extractPayload(stage); err != nil {
			t.Fatal(err)
		}
		if err := replaceProgram(stage, dir, os.Rename); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"LICENSE", "THIRD-PARTY.txt", "alece.exe", "alece-importador/alece-importador.exe"} {
			if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Size() == 0 {
				t.Fatal(name, err)
			}
		}
	}
	check := func() {
		t.Helper()
		db, err := sql.Open("sqlite", filepath.Join(dir, "data", "alece.db")+"?mode=ro")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var count int
		if err := db.QueryRow("SELECT count(*) FROM profiles").Scan(&count); err != nil || count != 1 {
			t.Fatal(count, err)
		}
		var result string
		if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil || result != "ok" {
			t.Fatal(result, err)
		}
	}
	apply()
	if err := os.WriteFile(filepath.Join(dir, ".fixture-alece"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	python := os.Getenv("ALECE_TEST_PYTHON")
	if python == "" {
		python = "python"
	}
	cmd := exec.Command(python, "-B", "../../tools/smoke_package.py", filepath.Join(dir, "alece.exe"), "--fixture")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	check()
	if err := preventiveBackup(dir, filepath.Join(dir, "preventivo.zip"), runHidden); err != nil {
		t.Fatal(err)
	}
	apply()
	check()
	if err := removeComponents(dir, false); err != nil {
		t.Fatal(err)
	}
	check()
	apply()
	check()
}
