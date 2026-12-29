package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func installedDatabase(dir string) (string, error) {
	var found string
	for _, sub := range []string{"", "dados", "data"} {
		p := filepath.Join(dir, sub, "alece.db")
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		if found != "" {
			return "", errors.New("mais de uma base encontrada. Confira a instalação antes de continuar")
		}
		found = p
	}
	return found, nil
}

// Substitui apenas os componentes do programa. Em caso de falha, mantém
// os arquivos anteriores até que todos tenham voltado aos seus destinos.
func replaceProgram(stage, dir string, rename func(string, string) error) error {
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		switch strings.ToLower(entry.Name()) {
		case "alece.exe", "alece.ico", "alece-importador", "license", "inter-license.txt", "lucide-license.txt", "third-party.txt":
		default:
			return fmt.Errorf("componente inesperado: %s", entry.Name())
		}
	}
	prev, err := os.MkdirTemp(dir, ".previous-")
	if err != nil {
		return err
	}
	type move struct{ from, to string }
	var moved []move
	transfer := func(from, to string) error {
		if err := rename(from, to); err != nil {
			return err
		}
		moved = append(moved, move{from, to})
		return nil
	}
	rollback := func(cause error) error {
		for i := len(moved) - 1; i >= 0; i-- {
			m := moved[i]
			if err := rename(m.to, m.from); err != nil {
				return errors.Join(cause, fmt.Errorf("preserve %s para recuperação: %w", prev, err))
			}
		}
		_ = os.Remove(prev)
		return cause
	}
	for _, entry := range entries {
		target := filepath.Join(dir, entry.Name())
		if _, err := os.Lstat(target); err == nil {
			if err = transfer(target, filepath.Join(prev, entry.Name())); err != nil {
				return rollback(err)
			}
		} else if !os.IsNotExist(err) {
			return rollback(err)
		}
		if err = transfer(filepath.Join(stage, entry.Name()), target); err != nil {
			return rollback(err)
		}
	}
	for attempt := 0; attempt < 5; attempt++ {
		if err = os.RemoveAll(prev); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	// Não falhar a instalação/reparo se o antivírus/Windows mantiver trava temporária na pasta antiga.
	return nil
}

func removeComponents(dir string, purge bool) error {
	if !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
		return errors.New("diretório de instalação inválido")
	}
	if _, err := os.Stat(filepath.Join(dir, "alece.exe")); err != nil {
		return err
	}
	names := []string{"alece.exe", "alece.ico", "alece-importador", "LICENSE", "inter-license.txt", "lucide-license.txt", "THIRD-PARTY.txt"}
	if purge {
		names = append(names, "data", "dados", "uploads", "config", "logs", "temp", "backups", "alece.db", "alece.db-wal", "alece.db-shm", "alece.db-journal")
	}
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
