package httpapi

import (
	"alece/internal/expenses"
	"alece/internal/identity"
	"alece/internal/imports"
	"alece/internal/income"
	"alece/internal/investments"
	"alece/internal/ledger"
	"alece/internal/storage/sqlite"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

func importer() *imports.Runner {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	name := "alece-importador"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(exe), "alece-importador", name)
	if custom := os.Getenv("ALECE_IMPORTER"); custom != "" {
		path = custom
	}
	runner, _ := imports.NewRunner(imports.RunnerConfig{Executable: path, TempDir: os.TempDir()})
	return runner
}

func (a *api) preview(w http.ResponseWriter, r *http.Request) {
	token := sessionToken(r)
	profileID := r.URL.Query().Get("profile")
	if token == "" || r.Header.Get("Content-Type") != "application/octet-stream" || a.identityRepo().Authorize(r.Context(), token, profileID, identity.Edit) != nil {
		http.Error(w, "Sem acesso.", 403)
		return
	}
	if a.runner == nil {
		http.Error(w, "Importador indisponível.", 503)
		return
	}
	var l imports.Layout
	if json.Unmarshal([]byte(r.URL.Query().Get("layout")), &l) != nil {
		http.Error(w, "Confira as colunas.", 400)
		return
	}
	file, err := os.CreateTemp("", "alece-upload-*")
	if err != nil {
		http.Error(w, "Falha temporária.", 500)
		return
	}
	defer os.Remove(file.Name())
	_, err = io.Copy(file, http.MaxBytesReader(w, r.Body, imports.MaxInputBytes))
	if file.Close() != nil || err != nil {
		http.Error(w, "Confira o limite de 32 MB.", 400)
		return
	}
	result, err := a.runner.Preview(r.Context(), file.Name(), l)
	if err != nil {
		http.Error(w, "Não foi possível ler a tabela. Verifique cabeçalhos, datas e valores.", 422)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (a *api) auditImport(
	r *http.Request,
	token, profileID, action, outcome, summary string,
	details map[string]any,
) {
	actorID, actorName, actorRole := "", "Usuário", ""
	if user, err := a.identityRepo().Authenticate(r.Context(), token); err == nil {
		actorID = user.ID
		actorName = user.DisplayName
		actorRole = string(user.Role)
	}
	a.recordAudit(r.Context(), sqlite.AuditEntry{
		ActorID:    actorID,
		ActorName:  actorName,
		ActorRole:  actorRole,
		Action:     action,
		EntityType: "import",
		EntityID:   "",
		ProfileID:  profileID,
		Summary:    summary,
		Outcome:    outcome,
	}, details)
}

func normalizeSourceKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "statement", "extrato":
		return "statement"
	case "invoice", "fatura", "cartao", "cartão":
		return "invoice"
	default:
		return "auto"
	}
}

// analyzeImport accepts unlimited files (PDF, OFX, CSV, TXT, XLSX), runs the Python smart analyzer
// against the profile's existing expenses, incomes, investments and learned rules, and returns
// suggested classifications for user review.
func (a *api) analyzeImport(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	token := sessionToken(r)
	if token == "" {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return
	}
	if _, err := a.identityRepo().Authenticate(r.Context(), token); err != nil {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return
	}
	if a.runner == nil {
		slog.Error("import.analyze.unavailable")
		http.Error(w, "Importador indisponível.", 503)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Minute))
	_ = rc.SetReadDeadline(time.Now().Add(5 * time.Minute))

	tempDir, err := os.MkdirTemp("", "alece-smart-import-*")
	if err != nil {
		slog.Error("import.analyze.tempdir_error", "err", err)
		http.Error(w, "Falha temporária.", 500)
		return
	}
	defer os.RemoveAll(tempDir)

	var profileID, password string
	var ignoreLearnedRules bool
	var inputs []imports.AnalyzeFileInput
	var fileNames []string

	const maxAnalyzeFiles = 100
	const maxAnalyzeMultipartBytes = 256 << 20 // 256 MiB

	if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		var payload struct {
			Profile            string `json:"profile"`
			Password           string `json:"password"`
			IgnoreLearnedRules bool   `json:"ignore_learned_rules"`
			Files              []struct {
				Name       string `json:"name"`
				Data       string `json:"data"`
				SourceKind string `json:"source_kind"`
			} `json:"files"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			slog.Error("import.analyze.json_error", "err", err)
			http.Error(w, "Não foi possível ler os arquivos enviados.", 400)
			return
		}
		profileID = strings.TrimSpace(payload.Profile)
		if profileID == "" {
			profileID = strings.TrimSpace(r.URL.Query().Get("profile"))
		}
		if a.identityRepo().Authorize(r.Context(), token, profileID, identity.Edit) != nil {
			http.Error(w, "Sem acesso.", 403)
			return
		}
		password = payload.Password
		ignoreLearnedRules = payload.IgnoreLearnedRules
		if len(payload.Files) == 0 {
			http.Error(w, "Envie ao menos um arquivo.", 400)
			return
		}
		if len(payload.Files) > maxAnalyzeFiles {
			http.Error(w, "Limite máximo de 100 arquivos por análise excedido.", 400)
			return
		}
		for idx, f := range payload.Files {
			raw, err := base64.StdEncoding.DecodeString(f.Data)
			if err != nil {
				slog.Warn("import.analyze.base64_error", "file", f.Name, "err", err)
				continue
			}
			baseName := filepath.Base(strings.TrimSpace(f.Name))
			if baseName == "" || baseName == "." || baseName == string(filepath.Separator) {
				baseName = fmt.Sprintf("arquivo-%d.bin", idx)
			}
			dstPath := filepath.Join(tempDir, strconv.Itoa(idx)+"_"+baseName)
			if err := os.WriteFile(dstPath, raw, 0600); err != nil {
				continue
			}
			inputs = append(inputs, imports.AnalyzeFileInput{
				Path:       dstPath,
				Name:       f.Name,
				SourceKind: normalizeSourceKind(f.SourceKind),
			})
			fileNames = append(fileNames, f.Name)
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, maxAnalyzeMultipartBytes)
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			slog.Error("import.analyze.multipart_error", "err", err)
			http.Error(w, "Não foi possível ler os arquivos enviados (limite de 256 MB).", 400)
			return
		}
		defer func() {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
		}()

		profileID = strings.TrimSpace(r.FormValue("profile"))
		if profileID == "" {
			profileID = strings.TrimSpace(r.URL.Query().Get("profile"))
		}
		if a.identityRepo().Authorize(r.Context(), token, profileID, identity.Edit) != nil {
			http.Error(w, "Sem acesso.", 403)
			return
		}
		password = r.FormValue("password")
		ignoreLearnedRules = strings.EqualFold(strings.TrimSpace(r.FormValue("ignore_learned_rules")), "true")

		fileHeaders := r.MultipartForm.File["files"]
		if len(fileHeaders) == 0 {
			fileHeaders = r.MultipartForm.File["file"]
		}
		if len(fileHeaders) == 0 {
			http.Error(w, "Envie ao menos um arquivo.", 400)
			return
		}
		if len(fileHeaders) > maxAnalyzeFiles {
			http.Error(w, "Limite máximo de 100 arquivos por análise excedido.", 400)
			return
		}
		for idx, fh := range fileHeaders {
			src, err := fh.Open()
			if err != nil {
				continue
			}
			dstPath := filepath.Join(tempDir, strconv.Itoa(idx)+"_"+filepath.Base(fh.Filename))
			dst, err := os.Create(dstPath)
			if err != nil {
				src.Close()
				continue
			}
			_, copyErr := io.Copy(dst, src)
			src.Close()
			closeErr := dst.Close()
			if copyErr != nil || closeErr != nil {
				continue
			}
			srcKind := "auto"
			if kinds := r.MultipartForm.Value["source_kinds"]; idx < len(kinds) {
				srcKind = normalizeSourceKind(kinds[idx])
			}
			inputs = append(inputs, imports.AnalyzeFileInput{
				Path:       dstPath,
				Name:       fh.Filename,
				SourceKind: srcKind,
			})
			fileNames = append(fileNames, fh.Filename)
		}
	}
	if len(inputs) == 0 {
		http.Error(w, "Nenhum arquivo válido pôde ser lido.", 400)
		return
	}

	slog.Info("import.analyze.start",
		"profile", profileID,
		"files", len(inputs),
		"has_password", strings.TrimSpace(password) != "",
	)

	db := a.currentDB()
	finRepo := sqlite.NewFinanceRepository(db)
	ctxData, alreadyImported, err := finRepo.ImportContext(r.Context(), token, profileID)
	if err != nil {
		slog.Error("import.analyze.context_error", "profile", profileID, "err", err)
		a.auditImport(r, token, profileID, "import.analyze_failed", "failure",
			fmt.Sprintf("Falha ao carregar contexto do perfil para análise de %d arquivo(s)", len(inputs)),
			map[string]any{"files": fileNames, "error": err.Error()},
		)
		http.Error(w, "Não foi possível carregar os dados do perfil.", 500)
		return
	}

	if ignoreLearnedRules {
		ctxData.LearnedRules = nil
	}

	res, err := a.runner.Analyze(r.Context(), imports.AnalyzeRequest{
		Files:    inputs,
		Password: password,
		Context:  ctxData,
	})
	elapsedMs := time.Since(started).Milliseconds()
	if err != nil {
		slog.Error("import.analyze.failed",
			"profile", profileID,
			"files", len(inputs),
			"duration_ms", elapsedMs,
			"err", err,
		)
		a.auditImport(r, token, profileID, "import.analyze_failed", "failure",
			fmt.Sprintf("Falha na análise de %d arquivo(s) (%dms)", len(inputs), elapsedMs),
			map[string]any{"files": fileNames, "duration_ms": elapsedMs, "error": err.Error()},
		)
		http.Error(w, "Falha ao analisar os arquivos enviados.", 422)
		return
	}

	okFiles, lockedFiles, errFiles := 0, 0, 0
	fileSummaries := make([]map[string]any, 0, len(res.Files))
	for _, f := range res.Files {
		switch f.Status {
		case "ok":
			okFiles++
		case "password_required":
			lockedFiles++
		default:
			errFiles++
		}
		fileSummaries = append(fileSummaries, map[string]any{
			"name":    f.FileName,
			"status":  f.Status,
			"bank":    f.Bank,
			"records": f.RecordCount,
			"error":   f.Error,
		})
	}

	monthsSet := map[string]bool{}
	for i := range res.Items {
		it := &res.Items[i]
		if it.Month != "" {
			monthsSet[it.Month] = true
		}
		it.AlreadyImported = alreadyImported[it.ID]
		it.Selected = !it.AlreadyImported &&
			it.TargetType != "ignore" &&
			it.TargetType != "transfer" &&
			it.TargetType != "card_payment"
	}
	months := make([]string, 0, len(monthsSet))
	for m := range monthsSet {
		months = append(months, m)
	}
	sort.Strings(months)

	slog.Info("import.analyze.done",
		"profile", profileID,
		"files", len(res.Files),
		"ok_files", okFiles,
		"locked_files", lockedFiles,
		"error_files", errFiles,
		"items", len(res.Items),
		"months", strings.Join(months, ","),
		"duration_ms", elapsedMs,
	)

	summary := fmt.Sprintf(
		"Análise de importação concluída: %d arquivo(s) (%d lidos, %d com senha, %d com erro), %d lançamento(s) identificado(s) em %dms",
		len(res.Files), okFiles, lockedFiles, errFiles, len(res.Items), elapsedMs,
	)
	a.auditImport(r, token, profileID, "import.analyzed", "success", summary, map[string]any{
		"file_count":   len(res.Files),
		"ok_files":     okFiles,
		"locked_files": lockedFiles,
		"error_files":  errFiles,
		"items_count":  len(res.Items),
		"months":       months,
		"duration_ms":  elapsedMs,
		"files":        fileSummaries,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

type applyImportRequest struct {
	Profile string                `json:"profile"`
	Items   []imports.AnalyzeItem `json:"items"`
}

type applyImportResponse struct {
	Applied     int      `json:"applied"`
	Skipped     int      `json:"skipped"`
	Learned     int      `json:"learned"`
	Expenses    int      `json:"expenses"`
	Incomes     int      `json:"incomes"`
	Investments int      `json:"investments"`
	AppliedIDs  []string `json:"applied_ids,omitempty"`
	Errors      []string `json:"errors,omitempty"`
}

func deterministicUUID(hexID string) string {
	h := strings.ToLower(strings.TrimSpace(hexID))
	for len(h) < 32 {
		h += "0"
	}
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

var ptDiacriticsReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c",
)

func normalizePTName(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	clean := ptDiacriticsReplacer.Replace(lower)
	return strings.Join(strings.Fields(clean), " ")
}

type bcbBankAlias struct {
	alias string
	canon string
}

var bcbBankAliases = []bcbBankAlias{
	{"itau unibanco", "Itaú"},
	{"banco itau", "Itaú"},
	{"itaucard", "Itaú"},
	{"unibanco", "Itaú"},
	{"itau", "Itaú"},
	{"banco inter", "Inter"},
	{"intermedium", "Inter"},
	{"nu pagamentos", "Nubank"},
	{"nu financeira", "Nubank"},
	{"nubank", "Nubank"},
	{"caixa economica federal", "Caixa"},
	{"caixa economica", "Caixa"},
	{"banco bradesco", "Bradesco"},
	{"bradescard", "Bradesco"},
	{"bradesco", "Bradesco"},
	{"banco do brasil", "Banco do Brasil"},
	{"banco santander", "Santander"},
	{"santander", "Santander"},
	{"banco c6", "C6 Bank"},
	{"c6 bank", "C6 Bank"},
	{"btg pactual", "BTG Pactual"},
	{"mercado pago", "Mercado Pago"},
	{"picpay", "PicPay"},
	{"pagseguro", "PagBank"},
	{"pagbank", "PagBank"},
	{"banco xp", "XP"},
	{"xp investimentos", "XP"},
	{"banco safra", "Safra"},
	{"safra", "Safra"},
	{"sicredi", "Sicredi"},
	{"sicoob", "Sicoob"},
	{"banrisul", "Banrisul"},
	{"banco original", "Original"},
	{"banco pan", "Banco Pan"},
	{"banco bmg", "BMG"},
	{"daycoval", "Daycoval"},
	{"sofisa", "Sofisa"},
	{"banco votorantim", "BV"},
	{"banco bv", "BV"},
	{"neon pagamentos", "Neon"},
	{"banco neon", "Neon"},
	{"stone instituicao", "Stone"},
	{"stone pagamentos", "Stone"},
	{"cora sociedade", "Cora"},
	{"banco cora", "Cora"},
	{"infinitepay", "InfinitePay"},
	{"cloudwalk", "InfinitePay"},
	{"asaas", "Asaas"},
	{"gerencianet", "Efí"},
	{"efi bank", "Efí"},
	{"will bank", "Will Bank"},
	{"99pay", "99Pay"},
	{"revolut", "Revolut"},
	{"cresol", "Cresol"},
	{"unicred", "Unicred"},
	{"ailos", "Ailos"},
	{"banco de brasilia", "BRB"},
	{"banco do nordeste", "Banco do Nordeste"},
	{"banco da amazonia", "Banco da Amazônia"},
	{"agibank", "Agibank"},
	{"digio", "Digio"},
	{"banco mercantil", "Mercantil"},
}

func shortBCBBankName(raw string) string {
	n := normalizePTName(raw)
	if n == "" {
		return ""
	}
	for _, entry := range bcbBankAliases {
		if strings.Contains(n, entry.alias) {
			return entry.canon
		}
	}
	switch n {
	case "inter":
		return "Inter"
	case "cef", "caixa":
		return "Caixa"
	case "bb":
		return "Banco do Brasil"
	case "xp":
		return "XP"
	case "c6":
		return "C6 Bank"
	}
	return ""
}

func canonicalInstitution(raw string, accounts []imports.ContextAccount) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	short := shortBCBBankName(s)
	norm := func(v string) string {
		if c := shortBCBBankName(v); c != "" {
			return normalizePTName(c)
		}
		n := normalizePTName(v)
		if strings.HasPrefix(n, "banco ") && n != "banco do brasil" {
			n = strings.TrimSpace(strings.TrimPrefix(n, "banco "))
		}
		return n
	}
	want := norm(s)
	for _, acc := range accounts {
		if want != "" && (norm(acc.Name) == want || norm(acc.Institution) == want) {
			if strings.TrimSpace(acc.Name) != "" {
				if c := shortBCBBankName(acc.Name); c != "" {
					return c
				}
				return strings.TrimSpace(acc.Name)
			}
		}
	}
	if short != "" {
		return short
	}
	return s
}

// applyImport persists all user-confirmed classifications into expenses, incomes and investments,
// and saves learned rules so future imports classify the same merchants automatically.
func (a *api) applyImport(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	token := sessionToken(r)
	if token == "" {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return
	}
	if _, err := a.identityRepo().Authenticate(r.Context(), token); err != nil {
		http.Error(w, "Confira suas credenciais ou entre novamente.", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	var req applyImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Dados inválidos.", 400)
		return
	}
	profileID := strings.TrimSpace(req.Profile)
	if a.identityRepo().Authorize(r.Context(), token, profileID, identity.Edit) != nil {
		http.Error(w, "Sem acesso.", 403)
		return
	}

	ctx := r.Context()
	db := a.currentDB()
	finRepo := sqlite.NewFinanceRepository(db)
	expRepo := sqlite.NewExpensesRepository(db)
	movRepo := sqlite.NewMovementsRepository(db)

	// Build account name map and existing investment index (accent/cedilla-insensitive)
	ctxData, _, _ := finRepo.ImportContext(ctx, token, profileID)
	accountNames := map[string]string{}
	defaultAccountID := ""
	for _, acc := range ctxData.Accounts {
		accountNames[acc.ID] = acc.Name
		if defaultAccountID == "" {
			defaultAccountID = acc.ID
		}
	}
	existingInvestments := map[string]imports.ContextInvestment{}
	for _, inv := range ctxData.Investments {
		if k := normalizePTName(inv.Name); k != "" {
			if _, exists := existingInvestments[k]; !exists {
				existingInvestments[k] = inv
			}
		}
	}

	// Sort chronologically: cost_offsets and incomes first so offsets and balances exist before settling expenses.
	items := append([]imports.AnalyzeItem(nil), req.Items...)
	typeOrder := func(t string) int {
		switch t {
		case "cost_offset", "income":
			return 0
		case "expense":
			return 1
		case "investment_deposit", "investment_withdraw":
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		oi, oj := typeOrder(items[i].TargetType), typeOrder(items[j].TargetType)
		if oi != oj {
			return oi < oj
		}
		return items[i].EffectiveDate < items[j].EffectiveDate
	})

	resp := applyImportResponse{}
	learnedPatterns := map[string]bool{}
	monthsSet := map[string]bool{}
	type pendingCostOffset struct {
		month      string
		normName   string
		targetName string
		remaining  int64
	}
	var pendingOffsets []pendingCostOffset

	for _, it := range items {
		// Learn only from explicitly selected/confirmed user classifications (never from
		// unchecked items, already-imported entries, per-transaction cost_offset, or
		// automatic transfer/card_payment reconciliations).
		canLearn := it.Selected &&
			!it.AlreadyImported &&
			it.TargetType != "" &&
			it.TargetType != "cost_offset" &&
			it.TargetType != "transfer" &&
			it.TargetType != "card_payment"
		if canLearn {
			if pat := strings.TrimSpace(it.MerchantKey); pat != "" && !learnedPatterns[pat] {
				if err := finRepo.SaveImportRule(ctx, token, profileID, imports.LearnedRule{
					Pattern:    pat,
					TargetType: it.TargetType,
					TargetName: it.TargetName,
					Category:   it.Category,
					AccountID:  it.AccountID,
				}); err == nil {
					learnedPatterns[pat] = true
					resp.Learned++
				}
			}
		}

		amountVal, err := strconv.ParseInt(strings.TrimSpace(it.AmountCents), 10, 64)
		if err != nil || amountVal == 0 {
			resp.Skipped++
			continue
		}
		accID := strings.TrimSpace(it.AccountID)
		if accID == "" {
			accID = defaultAccountID
		}
		payMethod := strings.TrimSpace(it.PaymentMethod)
		if !strings.HasPrefix(strings.ToLower(payMethod), "cartão") && !strings.HasPrefix(strings.ToLower(payMethod), "cartao") {
			resolvedAcc := canonicalInstitution(accountNames[accID], ctxData.Accounts)
			if resolvedAcc == "" {
				resolvedAcc = canonicalInstitution(it.Bank, ctxData.Accounts)
			}
			if resolvedAcc != "" {
				payMethod = resolvedAcc
			}
		}
		targetName := strings.TrimSpace(it.TargetName)
		if targetName == "" {
			targetName = strings.TrimSpace(it.Description)
		}

		if !it.Selected || it.TargetType == "ignore" || it.TargetType == "transfer" || it.TargetType == "card_payment" {
			// Still record statement/invoice lines for transfer/card_payment in Movimentações
			// without duplicating expenses or incomes.
			if (it.TargetType == "transfer" || it.TargetType == "card_payment") && !it.AlreadyImported {
				_ = finRepo.MarkImportedEntry(
					ctx, token, profileID,
					it.ID, it.FileSHA256, it.FileName, it.EffectiveDate,
					strings.TrimSpace(it.Description), payMethod,
					amountVal, it.TargetType, targetName,
				)
			}
			resp.Skipped++
			continue
		}

		absAmount := amountVal
		if absAmount < 0 {
			absAmount = -absAmount
		}
		month := it.Month
		if len(month) != 7 && len(it.EffectiveDate) >= 7 {
			month = it.EffectiveDate[:7]
		}

		var applyErr error
		switch it.TargetType {
		case "cost_offset":
			if normTarget := normalizePTName(targetName); normTarget != "" && absAmount > 0 {
				pendingOffsets = append(pendingOffsets, pendingCostOffset{
					month:      month,
					normName:   normTarget,
					targetName: targetName,
					remaining:  absAmount,
				})
			}

		case "income":
			if accID == "" {
				applyErr = income.ErrInvalidInput
				break
			}
			receipt := income.Receipt{
				Source:         targetName,
				AccountID:      accID,
				Competence:     month,
				EffectiveDate:  it.EffectiveDate,
				Amount:         ledger.Cents(absAmount),
				IdempotencyKey: "imp:" + it.ID,
			}
			_, applyErr = movRepo.RecordIncome(ctx, token, profileID, receipt)
			if applyErr == sqlite.ErrMovementDate {
				_, applyErr = movRepo.RecordHistoricalIncome(ctx, token, profileID, receipt)
			}
			if applyErr == nil {
				resp.Incomes++
			}

		case "expense":
			// Deduct any matching 'Ajuda de custo' (cost_offset) linked to this expense in the SAME month.
			normTarget := normalizePTName(targetName)
			originalAmount := absAmount
			offsetApplied := int64(0)
			for idx := range pendingOffsets {
				off := &pendingOffsets[idx]
				if off.remaining <= 0 || off.normName != normTarget || off.month != month {
					continue
				}
				take := absAmount
				if off.remaining < take {
					take = off.remaining
				}
				absAmount -= take
				off.remaining -= take
				offsetApplied += take
				if absAmount == 0 {
					break
				}
			}
			if absAmount <= 0 {
				// 100% covered by Ajuda de custo in the same month: still settle any matching
				// registered expense as covered by external funding so it is never left Atrasado.
				pmLowerZero := strings.ToLower(strings.TrimSpace(payMethod))
				isCardZero := strings.HasPrefix(pmLowerZero, "cartão") || strings.HasPrefix(pmLowerZero, "cartao")
				if !isCardZero || month < time.Now().Format("2006-01") {
					expID, existingAmt, _ := finRepo.FindUnpaidExpenseByName(ctx, token, profileID, month, targetName)
					if expID != "" && accID != "" {
						settleZeroAmt := originalAmount
						settleZeroMode := expenses.FullPayment
						if existingAmt > 0 {
							if settleZeroAmt > existingAmt {
								settleZeroAmt = existingAmt
							}
							if settleZeroAmt < existingAmt {
								settleZeroMode = expenses.PartialPayment
							}
						}
						coverDesc := "Coberto por ajuda de custo"
						if d := strings.TrimSpace(it.Description); d != "" {
							coverDesc += " — " + d
						}
						payReq := expenses.PaymentRequest{
							IdempotencyKey: "imp-pay:" + it.ID,
							Date:           it.EffectiveDate,
							Mode:           settleZeroMode,
							Description:    coverDesc,
							AccountName:    "Ajuda de custo",
							Sources: []expenses.Funding{
								{AccountID: accID, Amount: ledger.Cents(settleZeroAmt)},
							},
						}
						_, _ = expRepo.SettleHistoricalExpense(ctx, token, profileID, expID, payReq)
						resp.Expenses++
					}
				}
				break
			}
			_ = offsetApplied
			cat := strings.TrimSpace(it.Category)
			kind := expenses.Unexpected
			if cat == "Essential" || cat == "Strategic" || cat == "Optional" {
				kind = expenses.Predictable
			} else {
				// SQLite expenses.category enforces CHECK(category IN ('','Essential','Strategic','Optional'));
				// unexpected expenses are stored with kind='unexpected' and category=''.
				cat = ""
			}
			// Credit-card invoices are only paid in the following month:
			// - Bank statements (extratos) are already executed -> always settle immediately.
			// - Credit-card invoices for past months (month < currentMonth) -> already paid -> settle.
			// - Credit-card invoices for the current or future month (month >= currentMonth) -> record unpaid.
			pmLower := strings.ToLower(strings.TrimSpace(payMethod))
			isCardInvoice := strings.HasPrefix(pmLower, "cartão") || strings.HasPrefix(pmLower, "cartao")
			currentMonth := time.Now().Format("2006-01")
			deferSettlement := isCardInvoice && month >= currentMonth

			if deferSettlement {
				if _, err := expRepo.CreateExpense(ctx, token, profileID, expenses.Expense{
					Name:       targetName,
					Kind:       kind,
					Category:   cat,
					FundingID:  accID,
					Amount:     ledger.Cents(absAmount),
					Date:       it.EffectiveDate,
					Competence: month,
					Currency:   "BRL",
					Frequency:  "Única",
					OneOff:     true,
				}); err != nil {
					applyErr = err
					break
				}
				resp.Expenses++
				break
			}

			// Try matching an existing unpaid expense in the same month first
			expID, existingAmt, _ := finRepo.FindUnpaidExpenseByName(ctx, token, profileID, month, targetName)
			settleAmt := absAmount
			settleMode := expenses.FullPayment
			if expID == "" {
				created, err := expRepo.CreateExpense(ctx, token, profileID, expenses.Expense{
					Name:       targetName,
					Kind:       kind,
					Category:   cat,
					FundingID:  accID,
					Amount:     ledger.Cents(absAmount),
					Date:       it.EffectiveDate,
					Competence: month,
					Currency:   "BRL",
					Frequency:  "Única",
					OneOff:     true,
				})
				if err != nil {
					applyErr = err
					break
				}
				expID = created.ID
			} else if existingAmt > 0 {
				if settleAmt > existingAmt {
					settleAmt = existingAmt
				}
				if settleAmt < existingAmt {
					settleMode = expenses.PartialPayment
				}
			}
			// Settle on the selected account; for historical months before the account's opening
			// balance (or insufficient historical ledger balance), mark the expense as paid via
			// SettleHistoricalExpense so imported statement items never appear as pending.
			if accID != "" && expID != "" {
				accLabel := payMethod
				if accLabel == "" {
					accLabel = canonicalInstitution(accountNames[accID], ctxData.Accounts)
				}
				if accLabel == "" {
					accLabel = canonicalInstitution(it.Bank, ctxData.Accounts)
				}
				payReq := expenses.PaymentRequest{
					IdempotencyKey: "imp-pay:" + it.ID,
					Date:           it.EffectiveDate,
					Mode:           settleMode,
					Description:    strings.TrimSpace(it.Description),
					AccountName:    accLabel,
					Sources: []expenses.Funding{
						{AccountID: accID, Amount: ledger.Cents(settleAmt)},
					},
				}
				_, settleErr := expRepo.Settle(ctx, token, profileID, expID, payReq)
				if settleErr == sqlite.ErrMovementDate ||
					settleErr == expenses.ErrInsufficientBalance ||
					settleErr == expenses.ErrUnknownBalance {
					if _, histErr := expRepo.SettleHistoricalExpense(ctx, token, profileID, expID, payReq); histErr != nil {
						applyErr = histErr
						break
					}
				} else if settleErr != nil {
					applyErr = settleErr
					break
				}
			}
			resp.Expenses++

		case "investment_deposit", "investment_withdraw":
			invKind := "deposit"
			if it.TargetType == "investment_withdraw" {
				invKind = "withdraw"
			}
			invName := targetName
			invCat := strings.TrimSpace(it.Category)
			if matched, ok := existingInvestments[normalizePTName(targetName)]; ok {
				invName = matched.Name
				if invCat == "" && matched.Category != "" {
					invCat = matched.Category
				}
			}
			switch invCat {
			case "Assets", "Consumption", "Development", "Reserve":
			default:
				invCat = "Reserve"
			}
			inst := canonicalInstitution(it.Bank, ctxData.Accounts)
			if inst == "" {
				inst = accountNames[accID]
			}
			if inst == "" {
				inst = "Instituição"
			}
			entry := investments.Entry{
				ID:          deterministicUUID(it.ID),
				Kind:        invKind,
				Name:        invName,
				Institution: inst,
				Category:    invCat,
				Date:        it.EffectiveDate,
				Amount:      ledger.Cents(absAmount),
				Priority:    1,
			}
			_, applyErr = finRepo.Portfolio(ctx, token, profileID, month, &entry)
			if applyErr == nil {
				resp.Investments++
			}
		}

		if applyErr != nil {
			slog.Warn("import.apply.item_failed", "profile", profileID, "type", it.TargetType, "date", it.EffectiveDate, "err", applyErr)
			resp.Errors = append(resp.Errors, it.EffectiveDate+" "+targetName+": "+friendlyApplyError(applyErr))
			continue
		}
		if month != "" {
			monthsSet[month] = true
		}
		_ = finRepo.MarkImportedEntry(
			ctx, token, profileID,
			it.ID, it.FileSHA256, it.FileName, it.EffectiveDate,
			strings.TrimSpace(it.Description), payMethod,
			amountVal, it.TargetType, targetName,
		)
		resp.AppliedIDs = append(resp.AppliedIDs, it.ID)
		resp.Applied++
	}

	// Any remaining Ajuda de custo not consumed by expenses in this import batch
	// applies directly to matching pre-registered expenses in the database.
	for _, off := range pendingOffsets {
		if off.remaining > 0 {
			_ = finRepo.ApplyExpenseOffset(ctx, token, profileID, off.month, off.targetName, off.remaining)
		}
	}

	// Update recurring predictable expense forecasts using the rolling average of up to
	// the 3 most recent months with actual spending.
	if resp.Expenses > 0 {
		_ = finRepo.RecalculateRecurringForecasts(ctx, token, profileID)
	}

	months := make([]string, 0, len(monthsSet))
	for m := range monthsSet {
		months = append(months, m)
	}
	sort.Strings(months)
	elapsedMs := time.Since(started).Milliseconds()

	slog.Info("import.apply.done",
		"profile", profileID,
		"applied", resp.Applied,
		"expenses", resp.Expenses,
		"incomes", resp.Incomes,
		"investments", resp.Investments,
		"skipped", resp.Skipped,
		"learned", resp.Learned,
		"errors", len(resp.Errors),
		"months", strings.Join(months, ","),
		"duration_ms", elapsedMs,
	)

	outcome := "success"
	if resp.Applied == 0 && len(resp.Errors) > 0 {
		outcome = "failure"
	}
	summary := fmt.Sprintf(
		"Importação aplicada: %d lançamento(s) (%d despesas, %d rendas, %d investimentos), %d ignorado(s), %d padrão(ões) aprendido(s)",
		resp.Applied, resp.Expenses, resp.Incomes, resp.Investments, resp.Skipped, resp.Learned,
	)
	a.auditImport(r, token, profileID, "import.applied", outcome, summary, map[string]any{
		"applied":     resp.Applied,
		"expenses":    resp.Expenses,
		"incomes":     resp.Incomes,
		"investments": resp.Investments,
		"skipped":     resp.Skipped,
		"learned":     resp.Learned,
		"months":      months,
		"error_count": len(resp.Errors),
		"errors":      resp.Errors,
		"duration_ms": elapsedMs,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func friendlyApplyError(err error) string {
	switch {
	case errors.Is(err, expenses.ErrInsufficientBalance):
		return "Saldo insuficiente na conta selecionada."
	case errors.Is(err, expenses.ErrUnknownBalance):
		return "A conta selecionada não possui saldo conhecido."
	case errors.Is(err, expenses.ErrAlreadyPaid):
		return "Despesa já está quitada."
	case errors.Is(err, expenses.ErrAccountUnavailable):
		return "Conta indisponível ou arquivada."
	case errors.Is(err, expenses.ErrInvalidExpense), errors.Is(err, expenses.ErrInvalidPayment):
		return "Dados inválidos para o lançamento."
	case errors.Is(err, identity.ErrForbidden):
		return "Sem permissão para esta operação."
	default:
		return "Não foi possível aplicar este lançamento."
	}
}
