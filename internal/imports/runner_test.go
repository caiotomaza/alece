package imports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBoundedOutput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	output := &boundedOutput{
		limit:  8,
		cancel: cancel,
	}

	if n, err := output.Write([]byte("12345678")); err != nil || n != 8 {
		t.Fatal("valid output rejected")
	}

	if _, err := output.Write([]byte("9")); !errors.Is(err, ErrOutputLimit) {
		t.Fatal("output limit not enforced")
	}

	if !output.exceeded || output.buffer.Len() != 8 {
		t.Fatal("invalid output state")
	}

	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("execution not canceled")
	}
}

func TestRunnerInvalidConfiguration(t *testing.T) {
	_, err := NewRunner(RunnerConfig{
		Executable: "python",
		TempDir:    t.TempDir(),
	})

	if !errors.Is(err, ErrInvalidRunner) {
		t.Fatal("relative executable accepted")
	}
}

func TestSnapshotIntegrity(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "original.csv")
	target := t.TempDir()

	original := []byte("Data;Descricao;Valor\n")

	if err := os.WriteFile(source, original, 0600); err != nil {
		t.Fatal(err)
	}

	path, digest, err := snapshot(
		context.Background(), source, target,
	)

	if err != nil || !validDigest(digest) {
		t.Fatal("snapshot failed", err)
	}

	if path == source {
		t.Fatal("source reused directly")
	}

	data, err := os.ReadFile(path)

	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("snapshot changed content")
	}

	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}

	data, err = os.ReadFile(source)

	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("original file modified")
	}
}

func TestSnapshotInputLimit(t *testing.T) {
	source := filepath.Join(t.TempDir(), "large.csv")

	file, err := os.Create(source)

	if err != nil {
		t.Fatal(err)
	}

	err = file.Truncate(MaxInputBytes + 1)
	closeErr := file.Close()

	if err != nil || closeErr != nil {
		t.Fatal("cannot prepare oversized file")
	}

	_, _, err = snapshot(
		context.Background(), source, t.TempDir(),
	)

	if !errors.Is(err, ErrInputLimit) {
		t.Fatal("oversized file accepted", err)
	}
}

func TestSnapshotRejectsDirectory(t *testing.T) {
	_, _, err := snapshot(
		context.Background(), t.TempDir(), t.TempDir(),
	)

	if !errors.Is(err, ErrInvalidFile) {
		t.Fatal("directory accepted")
	}
}

func pythonRunner(
	t *testing.T,
	timeout time.Duration,
	arguments ...string,
) (*Runner, string) {
	t.Helper()

	if os.Getenv("ALECE_IMPORTER_INTEGRATION") != "1" {
		t.Skip("Python integration not enabled")
	}

	executable, err := exec.LookPath("python")

	if err != nil {
		t.Fatal(err)
	}

	executable, err = filepath.Abs(executable)

	if err != nil {
		t.Fatal(err)
	}

	directory := t.TempDir()

	runner, err := NewRunner(RunnerConfig{
		Executable: executable,
		Arguments:  arguments,
		TempDir:    directory,
		Timeout:    timeout,
	})

	if err != nil {
		t.Fatal(err)
	}

	return runner, directory
}

func runnerSource(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "extrato original.csv")

	err := os.WriteFile(path, []byte(
		"Data;Descricao;Valor\n"+
			"01/12/2026;Compra;-120,00\n"+
			"02/12/2026;Receita;150,00\n",
	), 0600)

	if err != nil {
		t.Fatal(err)
	}

	return path
}

func assertClean(t *testing.T, directory string) {
	t.Helper()

	entries, err := os.ReadDir(directory)

	if err != nil || len(entries) != 0 {
		t.Fatal("temporary data not removed", err)
	}
}

func TestRunnerPython(t *testing.T) {
	runner, directory := pythonRunner(
		t, 15*time.Second, "-m", "alece_importador",
	)

	source := runnerSource(t)

	before, err := os.ReadFile(source)

	if err != nil {
		t.Fatal(err)
	}

	preview, err := runner.Preview(
		context.Background(),
		source,
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if preview.RecordCount != 2 ||
		preview.Credits != 15000 ||
		preview.Debits != -12000 ||
		preview.Net != 3000 {
		t.Fatal("unexpected financial totals")
	}

	after, err := os.ReadFile(source)

	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("source file modified")
	}

	assertClean(t, directory)
}

func TestRunnerTimeout(t *testing.T) {
	runner, directory := pythonRunner(
		t, 500*time.Millisecond,
		"-c", "import time; time.sleep(30)",
	)

	_, err := runner.Preview(
		context.Background(),
		runnerSource(t),
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("timeout not enforced", err)
	}

	assertClean(t, directory)
}

func TestRunnerCanceled(t *testing.T) {
	runner, directory := pythonRunner(
		t, 15*time.Second,
		"-m", "alece_importador",
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := runner.Preview(
		ctx,
		runnerSource(t),
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation ignored", err)
	}

	assertClean(t, directory)
}

func TestRunnerConcurrencyGate(t *testing.T) {
	runner, directory := pythonRunner(
		t, 15*time.Second,
		"-m", "alece_importador",
	)

	runner.gate <- struct{}{}
	defer func() { <-runner.gate }()

	ctx, cancel := context.WithTimeout(
		context.Background(), 100*time.Millisecond,
	)
	defer cancel()

	_, err := runner.Preview(
		ctx,
		runnerSource(t),
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("concurrency gate ignored", err)
	}

	assertClean(t, directory)
}

func TestRunnerProcessFailure(t *testing.T) {
	runner, directory := pythonRunner(
		t, 15*time.Second,
		"-c", "import sys; sys.exit(2)",
	)

	_, err := runner.Preview(
		context.Background(),
		runnerSource(t),
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if !errors.Is(err, ErrImporterFailed) {
		t.Fatal("process failure ignored", err)
	}

	assertClean(t, directory)
}

func TestRunnerInvalidResponse(t *testing.T) {
	runner, directory := pythonRunner(
		t, 15*time.Second,
		"-c", "print('invalid response')",
	)

	_, err := runner.Preview(
		context.Background(),
		runnerSource(t),
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if !errors.Is(err, ErrInvalidPreview) {
		t.Fatal("invalid response accepted", err)
	}

	assertClean(t, directory)
}

func TestRunnerRejectsWrongHash(t *testing.T) {
	data, err := json.Marshal(fixture())

	if err != nil {
		t.Fatal(err)
	}

	runner, directory := pythonRunner(
		t, 15*time.Second,
		"-c", "import sys; print(sys.argv[1])",
		string(data),
	)

	_, err = runner.Preview(
		context.Background(),
		runnerSource(t),
		DefaultLayout("Data", "Descricao", "Valor"),
	)

	if !errors.Is(err, ErrFileIntegrity) {
		t.Fatal("incorrect file hash accepted", err)
	}

	assertClean(t, directory)
}
