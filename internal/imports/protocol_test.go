package imports

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"alece/internal/ledger"
)

func fixture() Preview {
	hash := strings.Repeat("a", 64)

	return Preview{
		ProtocolVersion: 1,
		FileSHA256:      hash,
		Headers:         []string{"Data", "Descricao", "Valor"},
		RecordCount:     2,
		Credits:         15000,
		Debits:          -12000,
		Net:             3000,
		Rows: []Row{
			{
				RecordNumber:    1,
				SourceLineStart: 2,
				SourceLineEnd:   2,
				EffectiveDate:   "2026-12-01",
				Description:     "Compra",
				Amount:          -12000,
				EvidenceID:      EvidenceID(hash, 1),
				RawFields: []string{
					"01/12/2026", "Compra", "-120,00",
				},
			},
			{
				RecordNumber:    2,
				SourceLineStart: 3,
				SourceLineEnd:   3,
				EffectiveDate:   "2026-12-02",
				Description:     "Receita",
				Amount:          15000,
				EvidenceID:      EvidenceID(hash, 2),
				RawFields: []string{
					"02/12/2026", "Receita", "150,00",
				},
			},
		},
	}
}

func TestProtocolRoundTrip(t *testing.T) {
	original := fixture()

	data, err := json.Marshal(original)

	if err != nil {
		t.Fatal(err)
	}

	result, err := DecodePreview(bytes.NewReader(data))

	if err != nil {
		t.Fatal(err)
	}

	if result.Net != 3000 ||
		result.RecordCount != 2 ||
		result.Rows[0].Amount != -12000 {
		t.Fatal("unexpected preview")
	}
}

func TestProtocolRejectsInvalidPreview(t *testing.T) {
	cases := map[string]func(*Preview){
		"version": func(p *Preview) {
			p.ProtocolVersion = 2
		},
		"hash": func(p *Preview) {
			p.FileSHA256 = "invalid"
		},
		"total": func(p *Preview) {
			p.Net++
		},
		"count": func(p *Preview) {
			p.RecordCount++
		},
		"evidence": func(p *Preview) {
			p.Rows[0].EvidenceID = strings.Repeat("b", 64)
		},
		"duplicate": func(p *Preview) {
			p.Rows[1] = p.Rows[0]
		},
		"date": func(p *Preview) {
			p.Rows[0].EffectiveDate = "2026-02-30"
		},
		"raw fields": func(p *Preview) {
			p.Rows[0].RawFields = nil
		},
		"line overlap": func(p *Preview) {
			p.Rows[1].SourceLineStart = 2
		},
		"empty description": func(p *Preview) {
			p.Rows[0].Description = " "
		},
		"duplicate header": func(p *Preview) {
			p.Headers[1] = p.Headers[0]
		},
		"overflow": func(p *Preview) {
			p.Rows[0].Amount = ledger.Cents(1<<63 - 1)
			p.Rows[1].Amount = 1
		},
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := fixture()
			mutate(&p)

			if err := p.Validate(); err == nil {
				t.Fatal("invalid preview accepted")
			}
		})
	}
}

func TestProtocolRejectsInvalidJSON(t *testing.T) {
	data, err := json.Marshal(fixture())

	if err != nil {
		t.Fatal(err)
	}

	original := string(data)

	cases := []string{
		strings.Replace(original,
			`"amount_cents":"-12000"`,
			`"amount_cents":-12000`, 1),
		strings.Replace(original,
			`"amount_cents":"-12000"`,
			`"amount_cents":null`, 1),
		strings.Replace(original,
			`"amount_cents":"-12000",`, "", 1),
		strings.Replace(original,
			`"protocol_version":1`,
			`"protocol_version":1,"protocol_version":1`, 1),
		strings.Replace(original,
			`"protocol_version":1`,
			`"protocol_version":1,"unexpected":true`, 1),
		strings.Replace(original,
			`"description":"Compra"`,
			`"description":"Compra","description":"Compra"`, 1),
		original + "{}",
		original[:len(original)-1],
	}

	for i, input := range cases {
		if _, err := DecodePreview(strings.NewReader(input)); err == nil {
			t.Fatalf("invalid JSON accepted: case %d", i)
		}
	}
}

func TestPythonIntegration(t *testing.T) {
	if os.Getenv("ALECE_IMPORTER_INTEGRATION") != "1" {
		t.Skip("Python integration not enabled")
	}

	data := []byte(
		"Data;Descricao;Valor\n" +
			"01/12/2026;Compra;-120,00\n" +
			"02/12/2026;Receita;150,00\n" +
			"02/12/2026;Receita;150,00\n",
	)

	path := filepath.Join(t.TempDir(), "extrato teste.csv")

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	request, err := json.Marshal(Request{
		ProtocolVersion: ProtocolVersion,
		Layout:          DefaultLayout("Data", "Descricao", "Valor"),
	})

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 15*time.Second,
	)
	defer cancel()

	command := exec.CommandContext(
		ctx, "python", "-m", "alece_importador", path,
	)

	command.Stdin = bytes.NewReader(request)

	output, err := command.Output()

	if err != nil {
		t.Fatal(err)
	}

	preview, err := DecodePreview(bytes.NewReader(output))

	if err != nil {
		t.Fatal(err)
	}

	hash := sha256.Sum256(data)

	if preview.FileSHA256 != hex.EncodeToString(hash[:]) ||
		preview.RecordCount != 3 ||
		preview.Credits != 30000 ||
		preview.Debits != -12000 ||
		preview.Net != 18000 ||
		preview.Rows[1].EvidenceID == preview.Rows[2].EvidenceID {
		t.Fatal("Python/Go contract mismatch")
	}

	unchanged, err := os.ReadFile(path)

	if err != nil || !bytes.Equal(unchanged, data) {
		t.Fatal("original file modified")
	}

	invalid := exec.CommandContext(
		ctx, "python", "-m", "alece_importador", path,
	)

	invalid.Stdin = strings.NewReader(
		`{"protocol_version":2,"layout":{}}`,
	)

	invalidOutput, err := invalid.Output()

	if err == nil || len(invalidOutput) != 0 {
		t.Fatal("invalid request produced a preview")
	}

	exit, ok := err.(*exec.ExitError)

	if !ok || exit.ExitCode() != 2 {
		t.Fatal("unexpected error protocol")
	}
}
