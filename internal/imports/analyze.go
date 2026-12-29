package imports

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"time"
)

func importerEnv() []string {
	allow := []string{
		"PATH", "SYSTEMROOT", "WINDIR", "COMSPEC",
		"TEMP", "TMP", "TMPDIR",
		"HOME", "USERPROFILE", "LOCALAPPDATA",
		"LANG", "LC_ALL", "LC_CTYPE", "TZ",
		"PYTHONPATH", "PYTHONHOME",
	}
	env := make([]string, 0, len(allow)+2)
	for _, key := range allow {
		if val, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+val)
		}
	}
	env = append(env, "PYTHONUTF8=1", "PYTHONDONTWRITEBYTECODE=1")
	return env
}

type ContextAccount struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Institution   string `json:"institution,omitempty"`
	BalanceCents  int64  `json:"balance_cents"`
	MovementCount int    `json:"movement_count"`
}

type ContextExpense struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Kind        string `json:"kind"`
	AmountCents int64  `json:"amount_cents"`
}

type ContextIncome struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amount_cents"`
}

type ContextInvestment struct {
	Name        string `json:"name"`
	Institution string `json:"institution"`
	Category    string `json:"category"`
}

type LearnedRule struct {
	Pattern    string `json:"pattern"`
	TargetType string `json:"target_type"`
	TargetName string `json:"target_name"`
	Category   string `json:"category"`
	AccountID  string `json:"account_id"`
}

type AnalyzeContext struct {
	HolderName   string              `json:"holder_name"`
	Accounts     []ContextAccount    `json:"accounts"`
	Expenses     []ContextExpense    `json:"expenses"`
	Incomes      []ContextIncome     `json:"incomes"`
	Investments  []ContextInvestment `json:"investments"`
	LearnedRules []LearnedRule       `json:"learned_rules"`
}

type AnalyzeFileInput struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	SourceKind string `json:"source_kind,omitempty"`
}

type AnalyzeRequest struct {
	ProtocolVersion int                `json:"protocol_version"`
	Files           []AnalyzeFileInput `json:"files"`
	Password        string             `json:"password,omitempty"`
	Context         AnalyzeContext     `json:"context"`
}

type AnalyzeFileResult struct {
	FileName    string `json:"file_name"`
	FileSHA256  string `json:"file_sha256"`
	Status      string `json:"status"`
	Bank        string `json:"bank"`
	RecordCount int    `json:"record_count"`
	Error       string `json:"error,omitempty"`
}

type AnalyzeItem struct {
	ID              string `json:"id"`
	FileName        string `json:"file_name"`
	FileSHA256      string `json:"file_sha256"`
	RecordNumber    int    `json:"record_number"`
	Bank            string `json:"bank"`
	EffectiveDate   string `json:"effective_date"`
	Month           string `json:"month"`
	Description     string `json:"description"`
	PaymentMethod   string `json:"payment_method,omitempty"`
	AmountCents     string `json:"amount_cents"`
	MerchantKey     string `json:"merchant_key"`
	TargetType      string `json:"target_type"`
	TargetName      string `json:"target_name"`
	Category        string `json:"category"`
	AccountID       string `json:"account_id"`
	Confidence      string `json:"confidence"`
	Reason          string `json:"reason"`
	AlreadyImported bool   `json:"already_imported"`
	Selected        bool   `json:"selected"`
}

type ImportedMovement struct {
	ID            string `json:"id"`
	Date          string `json:"date"`
	Name          string `json:"name"`
	PaymentMethod string `json:"payment_method"`
	Source        string `json:"source"`
	AmountCents   string `json:"amount_cents"`
	TargetType    string `json:"target_type"`
	TargetName    string `json:"target_name"`
}

type AnalyzeResponse struct {
	ProtocolVersion int                 `json:"protocol_version"`
	Files           []AnalyzeFileResult `json:"files"`
	Items           []AnalyzeItem       `json:"items"`
}

// Analyze runs the local Python importer in smart multi-file analysis mode without artificial size caps.
func (r *Runner) Analyze(ctx context.Context, req AnalyzeRequest) (*AnalyzeResponse, error) {
	select {
	case r.gate <- struct{}{}:
		defer func() { <-r.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	req.ProtocolVersion = 2
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	timeout := r.timeout
	if timeout < 3*time.Minute {
		timeout = 3 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	workDir, err := os.MkdirTemp("", "alece-analyze-wd-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)

	args := append([]string(nil), r.arguments...)
	args = append(args, "--analyze")

	cmd := exec.CommandContext(runCtx, r.executable, args...)
	hideWindow(cmd)
	cmd.Dir = workDir
	cmd.Env = importerEnv()
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 2 * time.Second

	output := &boundedOutput{
		limit:  MaxResponseBytes,
		cancel: cancel,
	}
	cmd.Stdout = output

	if err := cmd.Run(); err != nil {
		if output.exceeded {
			return nil, ErrOutputLimit
		}
		if runCtx.Err() != nil {
			return nil, runCtx.Err()
		}
		return nil, ErrImporterFailed
	}
	if output.exceeded {
		return nil, ErrOutputLimit
	}

	var out AnalyzeResponse
	if err := json.Unmarshal(output.buffer.Bytes(), &out); err != nil {
		return nil, ErrInvalidPreview
	}
	return &out, nil
}
