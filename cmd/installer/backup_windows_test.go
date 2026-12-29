package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreventiveBackupRequired(t *testing.T) {
	dir := t.TempDir()
	for _, e := range []error{os.ErrPermission, nil} {
		if err := preventiveBackup(dir, filepath.Join(dir, "missing.zip"), func(string, ...string) error { return e }); err == nil {
			t.Fatal("invalid backup accepted")
		}
	}
}

func TestProgramRollback(t *testing.T) {
	dir, stage := t.TempDir(), t.TempDir()
	for _, name := range []string{"alece.exe", "alece.ico"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stage, name), []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	err := replaceProgram(stage, dir, func(from, to string) error {
		n++
		if n == 4 {
			return os.ErrPermission
		}
		return os.Rename(from, to)
	})
	if err == nil || n < 4 {
		t.Fatal("missing failure")
	}
	for _, name := range []string{"alece.exe", "alece.ico"} {
		old, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(old) != "original" {
			t.Fatal(name, err)
		}
	}
}

func TestUninstallPreservesData(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"alece.exe", "outro.txt", "alece.db"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeComponents(dir, false); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"outro.txt", "alece.db"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "alece.exe")); !os.IsNotExist(err) {
		t.Fatal("program not removed")
	}
}
