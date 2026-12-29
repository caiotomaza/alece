package imports

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"alece/internal/ledger"
)

const ProtocolVersion = 1
const MaxResponseBytes = 128 * 1024 * 1024
const MaxRows = 100000
const MaxColumns = 128
const MaxFieldLength = 16384

var ErrInvalidPreview = errors.New("invalid import preview")

type Layout struct {
	DateColumn         string  `json:"date_column"`
	DescriptionColumn  string  `json:"description_column"`
	AmountColumn       string  `json:"amount_column"`
	Delimiter          string  `json:"delimiter"`
	Encoding           string  `json:"encoding"`
	DateFormat         string  `json:"date_format"`
	DecimalSeparator   string  `json:"decimal_separator"`
	ThousandsSeparator string  `json:"thousands_separator"`
	InvertSign         bool    `json:"invert_sign"`
	ExternalIDColumn   *string `json:"external_id_column"`
}

func DefaultLayout(date, description, amount string) Layout {
	return Layout{
		DateColumn:         date,
		DescriptionColumn:  description,
		AmountColumn:       amount,
		Delimiter:          ";",
		Encoding:           "utf-8-sig",
		DateFormat:         "%d/%m/%Y",
		DecimalSeparator:   ",",
		ThousandsSeparator: ".",
	}
}

type Request struct {
	ProtocolVersion int    `json:"protocol_version"`
	Layout          Layout `json:"layout"`
}

type Row struct {
	RecordNumber    int          `json:"record_number"`
	SourceLineStart int          `json:"source_line_start"`
	SourceLineEnd   int          `json:"source_line_end"`
	EffectiveDate   string       `json:"effective_date"`
	Description     string       `json:"description"`
	Amount          ledger.Cents `json:"amount_cents"`
	ExternalID      *string      `json:"external_id"`
	EvidenceID      string       `json:"evidence_id"`
	RawFields       []string     `json:"raw_fields"`
}

type Preview struct {
	ProtocolVersion int          `json:"protocol_version"`
	FileSHA256      string       `json:"file_sha256"`
	Headers         []string     `json:"headers"`
	RecordCount     int          `json:"record_count"`
	Credits         ledger.Cents `json:"credits_cents"`
	Debits          ledger.Cents `json:"debits_cents"`
	Net             ledger.Cents `json:"net_cents"`
	Rows            []Row        `json:"rows"`
}

func validDigest(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}

	_, err := hex.DecodeString(value)
	return err == nil
}

func validText(value string) bool {
	return utf8.ValidString(value) &&
		utf8.RuneCountInString(value) <= MaxFieldLength &&
		!strings.ContainsRune(value, 0)
}

func EvidenceID(fileHash string, record int) string {
	digest := sha256.Sum256(
		[]byte(fmt.Sprintf("%s:%d", fileHash, record)),
	)
	return hex.EncodeToString(digest[:])
}

func (p Preview) Validate() error {
	if p.ProtocolVersion != ProtocolVersion ||
		!validDigest(p.FileSHA256) ||
		p.RecordCount != len(p.Rows) ||
		p.RecordCount < 1 || p.RecordCount > MaxRows ||
		len(p.Headers) < 3 || len(p.Headers) > MaxColumns {
		return ErrInvalidPreview
	}

	headers := make(map[string]bool, len(p.Headers))

	for _, header := range p.Headers {
		if !validText(header) ||
			strings.TrimSpace(header) == "" ||
			headers[header] {
			return ErrInvalidPreview
		}
		headers[header] = true
	}

	var credits, debits ledger.Cents
	previousRecord := 0
	previousLine := 1

	for _, row := range p.Rows {
		if row.RecordNumber <= previousRecord ||
			row.RecordNumber > MaxRows ||
			row.SourceLineStart <= previousLine ||
			row.SourceLineEnd < row.SourceLineStart ||
			!validText(row.Description) ||
			strings.TrimSpace(row.Description) == "" ||
			len(row.RawFields) != len(p.Headers) ||
			row.EvidenceID != EvidenceID(
				p.FileSHA256, row.RecordNumber,
			) {
			return ErrInvalidPreview
		}

		parsed, err := time.Parse("2006-01-02", row.EffectiveDate)

		if err != nil ||
			parsed.Year() < 1 ||
			parsed.Format("2006-01-02") != row.EffectiveDate {
			return ErrInvalidPreview
		}

		for _, field := range row.RawFields {
			if !validText(field) {
				return ErrInvalidPreview
			}
		}

		if row.ExternalID != nil &&
			(!validText(*row.ExternalID) ||
				strings.TrimSpace(*row.ExternalID) == "") {
			return ErrInvalidPreview
		}

		if row.Amount > 0 {
			credits, err = credits.Add(row.Amount)
		} else if row.Amount < 0 {
			debits, err = debits.Add(row.Amount)
		}

		if err != nil {
			return ErrInvalidPreview
		}

		previousRecord = row.RecordNumber
		previousLine = row.SourceLineEnd
	}

	net, err := credits.Add(debits)

	if err != nil ||
		credits != p.Credits ||
		debits != p.Debits ||
		net != p.Net {
		return ErrInvalidPreview
	}

	return nil
}

// Validate the exact set of required JSON fields before typed decoding.
// Duplicate keys, missing fields and unexpected fields are rejected.
func readObject(
	decoder *json.Decoder,
	required []string,
	readField func(string) error,
) error {
	token, err := decoder.Token()

	if err != nil || token != json.Delim('{') {
		return ErrInvalidPreview
	}

	remaining := make(map[string]bool, len(required))

	for _, field := range required {
		remaining[field] = true
	}

	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)

		if err != nil || !ok || !remaining[key] {
			return ErrInvalidPreview
		}

		delete(remaining, key)

		if err := readField(key); err != nil {
			return ErrInvalidPreview
		}
	}

	token, err = decoder.Token()

	if err != nil ||
		token != json.Delim('}') ||
		len(remaining) != 0 {
		return ErrInvalidPreview
	}

	return nil
}

func readRow(decoder *json.Decoder, row *Row) error {
	fields := []string{
		"record_number", "source_line_start", "source_line_end",
		"effective_date", "description", "amount_cents",
		"external_id", "evidence_id", "raw_fields",
	}

	return readObject(decoder, fields, func(key string) error {
		switch key {
		case "record_number":
			return decoder.Decode(&row.RecordNumber)
		case "source_line_start":
			return decoder.Decode(&row.SourceLineStart)
		case "source_line_end":
			return decoder.Decode(&row.SourceLineEnd)
		case "effective_date":
			return decoder.Decode(&row.EffectiveDate)
		case "description":
			return decoder.Decode(&row.Description)
		case "amount_cents":
			return decoder.Decode(&row.Amount)
		case "external_id":
			return decoder.Decode(&row.ExternalID)
		case "evidence_id":
			return decoder.Decode(&row.EvidenceID)
		case "raw_fields":
			return decoder.Decode(&row.RawFields)
		}
		return ErrInvalidPreview
	})
}

func readRows(decoder *json.Decoder, p *Preview) error {
	token, err := decoder.Token()

	if err != nil || token != json.Delim('[') {
		return ErrInvalidPreview
	}

	for decoder.More() {
		if len(p.Rows) >= MaxRows {
			return ErrInvalidPreview
		}

		var row Row

		if err := readRow(decoder, &row); err != nil {
			return err
		}

		p.Rows = append(p.Rows, row)
	}

	token, err = decoder.Token()

	if err != nil || token != json.Delim(']') {
		return ErrInvalidPreview
	}

	return nil
}

func DecodePreview(reader io.Reader) (Preview, error) {
	var p Preview

	data, err := io.ReadAll(
		io.LimitReader(reader, MaxResponseBytes+1),
	)

	if err != nil {
		return p, err
	}

	if len(data) > MaxResponseBytes || !utf8.Valid(data) {
		return p, ErrInvalidPreview
	}

	decoder := json.NewDecoder(bytes.NewReader(data))

	fields := []string{
		"protocol_version", "file_sha256", "headers",
		"record_count", "credits_cents", "debits_cents",
		"net_cents", "rows",
	}

	err = readObject(decoder, fields, func(key string) error {
		switch key {
		case "protocol_version":
			return decoder.Decode(&p.ProtocolVersion)
		case "file_sha256":
			return decoder.Decode(&p.FileSHA256)
		case "headers":
			return decoder.Decode(&p.Headers)
		case "record_count":
			return decoder.Decode(&p.RecordCount)
		case "credits_cents":
			return decoder.Decode(&p.Credits)
		case "debits_cents":
			return decoder.Decode(&p.Debits)
		case "net_cents":
			return decoder.Decode(&p.Net)
		case "rows":
			return readRows(decoder, &p)
		}
		return ErrInvalidPreview
	})

	if err != nil {
		return Preview{}, err
	}

	if _, err := decoder.Token(); err != io.EOF {
		return Preview{}, ErrInvalidPreview
	}

	if err := p.Validate(); err != nil {
		return Preview{}, err
	}

	return p, nil
}
