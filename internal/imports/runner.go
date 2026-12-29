package imports

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const MaxInputBytes int64 = 32 * 1024 * 1024
const DefaultTimeout = 30 * time.Second
const MaxRequestBytes = 16 * 1024

var (
	ErrInvalidRunner  = errors.New("invalid importer configuration")
	ErrInvalidFile    = errors.New("invalid import file")
	ErrInputLimit     = errors.New("import input limit exceeded")
	ErrOutputLimit    = errors.New("import output limit exceeded")
	ErrImporterFailed = errors.New("importer execution failed")
	ErrFileIntegrity  = errors.New("import file integrity mismatch")
)

type RunnerConfig struct {
	Executable string
	Arguments  []string
	TempDir    string
	Timeout    time.Duration
}

type Runner struct {
	executable string
	arguments  []string
	tempDir    string
	timeout    time.Duration
	gate       chan struct{}
}

// Configuration must originate from trusted application settings,
// never from an HTTP request or an imported document.
func NewRunner(config RunnerConfig) (*Runner, error) {
	if !filepath.IsAbs(config.Executable) ||
		!filepath.IsAbs(config.TempDir) {
		return nil, ErrInvalidRunner
	}

	info, err := os.Stat(config.Executable)

	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrInvalidRunner
	}

	info, err = os.Stat(config.TempDir)

	if err != nil || !info.IsDir() {
		return nil, ErrInvalidRunner
	}

	if config.Timeout == 0 {
		config.Timeout = DefaultTimeout
	}

	if config.Timeout < 0 ||
		config.Timeout > 5*time.Minute {
		return nil, ErrInvalidRunner
	}

	return &Runner{
		executable: config.Executable,
		arguments:  append([]string(nil), config.Arguments...),
		tempDir:    config.TempDir,
		timeout:    config.Timeout,
		gate:       make(chan struct{}, 1),
	}, nil
}

type boundedOutput struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
	cancel   context.CancelFunc
}

func (w *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > w.limit-w.buffer.Len() {
		w.exceeded = true

		if w.cancel != nil {
			w.cancel()
		}

		return 0, ErrOutputLimit
	}

	return w.buffer.Write(p)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.reader.Read(p)
}

// Snapshot the source once, hash exactly the copied bytes,
// and pass only the private temporary copy to the importer.
func snapshot(
	ctx context.Context,
	source string,
	directory string,
) (string, string, error) {
	info, err := os.Lstat(source)

	if err != nil || !info.Mode().IsRegular() {
		return "", "", ErrInvalidFile
	}

	if info.Size() <= 0 {
		return "", "", ErrInvalidFile
	}

	if info.Size() > MaxInputBytes {
		return "", "", ErrInputLimit
	}

	input, err := os.Open(source)

	if err != nil {
		return "", "", ErrInvalidFile
	}
	defer input.Close()

	opened, err := input.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		!os.SameFile(info, opened) {
		return "", "", ErrInvalidFile
	}

	output, err := os.OpenFile(
		filepath.Join(directory, "source.csv"),
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0600,
	)

	if err != nil {
		return "", "", ErrImporterFailed
	}

	hash := sha256.New()

	copied, copyErr := io.Copy(
		io.MultiWriter(output, hash),
		io.LimitReader(
			contextReader{ctx: ctx, reader: input},
			MaxInputBytes+1,
		),
	)

	closeErr := output.Close()

	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}

	if copyErr != nil || closeErr != nil {
		return "", "", ErrImporterFailed
	}

	if copied > MaxInputBytes {
		return "", "", ErrInputLimit
	}

	after, err := input.Stat()

	if err != nil ||
		copied == 0 ||
		copied != opened.Size() ||
		copied != after.Size() ||
		!opened.ModTime().Equal(after.ModTime()) {
		return "", "", ErrFileIntegrity
	}

	return output.Name(),
		hex.EncodeToString(hash.Sum(nil)), nil
}

func (r *Runner) Preview(
	ctx context.Context,
	source string,
	layout Layout,
) (result Preview, resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	// Only one importer process per shared Runner instance.
	select {
	case r.gate <- struct{}{}:
		defer func() { <-r.gate }()
	case <-ctx.Done():
		return Preview{}, ctx.Err()
	}

	if err := ctx.Err(); err != nil {
		return Preview{}, err
	}

	request, err := json.Marshal(Request{
		ProtocolVersion: ProtocolVersion,
		Layout:          layout,
	})

	if err != nil || len(request) > MaxRequestBytes {
		return Preview{}, ErrInvalidPreview
	}

	directory, err := os.MkdirTemp(r.tempDir, "alece-import-")

	if err != nil {
		return Preview{}, ErrImporterFailed
	}

	defer func() {
		if err := os.RemoveAll(directory); err != nil &&
			resultErr == nil {
			result = Preview{}
			resultErr = ErrImporterFailed
		}
	}()

	path, expectedHash, err := snapshot(
		ctx, source, directory,
	)

	if err != nil {
		return Preview{}, err
	}

	arguments := append([]string(nil), r.arguments...)
	arguments = append(arguments, path)

	command := exec.CommandContext(
		ctx, r.executable, arguments...,
	)
	hideWindow(command)

	command.Dir = directory
	command.Env = importerEnv()
	command.Stdin = bytes.NewReader(request)
	command.Stderr = io.Discard
	command.WaitDelay = 2 * time.Second

	output := &boundedOutput{
		limit:  MaxResponseBytes,
		cancel: cancel,
	}

	command.Stdout = output

	err = command.Run()

	if output.exceeded {
		return Preview{}, ErrOutputLimit
	}

	if ctx.Err() != nil {
		return Preview{}, ctx.Err()
	}

	if err != nil {
		return Preview{}, ErrImporterFailed
	}

	preview, err := DecodePreview(
		bytes.NewReader(output.buffer.Bytes()),
	)

	if err != nil {
		return Preview{}, ErrInvalidPreview
	}

	if preview.FileSHA256 != expectedHash {
		return Preview{}, ErrFileIntegrity
	}

	if err := ctx.Err(); err != nil {
		return Preview{}, err
	}

	return preview, nil
}
