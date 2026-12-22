package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/importer"
	"github.com/justrightnow/mingwenfly-go/internal/store"
	"github.com/shopspring/decimal"
)

type importFieldMeta struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

type importPreviewRow struct {
	RowNumber        int                `json:"row_number"`
	Raw              map[string]string  `json:"raw,omitempty"`
	Parsed           importer.ParsedRow `json:"parsed"`
	Errors           []string           `json:"errors,omitempty"`
	Status           string             `json:"status"`
	DuplicateKind    string             `json:"duplicate_kind,omitempty"`
	DuplicateMessage string             `json:"duplicate_message,omitempty"`
	MatchedGroupID   string             `json:"matched_group_id,omitempty"`
	Skip             bool               `json:"skip,omitempty"`
	SkipReason       string             `json:"skip_reason,omitempty"`
}

type importPreviewSummary struct {
	OK                  int `json:"ok"`
	Errors              int `json:"errors"`
	ExactDuplicates     int `json:"exact_duplicates"`
	SuspectedDuplicates int `json:"suspected_duplicates"`
	Skipped             int `json:"skipped"`
}

type importPreviewResponse struct {
	Filename         string                       `json:"filename"`
	FileSHA256       string                       `json:"file_sha256,omitempty"`
	Fields           []importFieldMeta            `json:"fields"`
	Headers          []string                     `json:"headers"`
	SuggestedMapping map[string]string            `json:"suggested_mapping"`
	Mapping          map[string]string            `json:"mapping"`
	MissingFields    []string                     `json:"missing_fields,omitempty"`
	Defaults         map[string]string            `json:"defaults,omitempty"`
	TypeDefaults     map[string]map[string]string `json:"type_defaults,omitempty"`
	TotalRows        int                          `json:"total_rows"`
	Truncated        bool                         `json:"truncated"`
	Rows             []importPreviewRow           `json:"rows"`
	Summary          importPreviewSummary         `json:"summary"`
}

type importUpload struct {
	Filename     string
	Data         []byte
	Mapping      map[string]string
	Defaults     map[string]string
	TypeDefaults map[string]map[string]string
}

type importMovement struct {
	GroupID     string
	Type        string
	SourceID    string
	TargetID    string
	Amount      string
	Currency    string
	Date        time.Time
	Description string
	ExternalID  string
}

type importLookup struct {
	store         *store.Store
	accounts      []domain.Account
	accountByID   map[string]domain.Account
	accountByName map[string]domain.Account

	categoryByID   map[string]bool
	categoryByName map[string]string
	tagByID        map[string]bool
	tagByName      map[string]string
	budgetByID     map[string]bool
	budgetByName   map[string]string

	existing     []importMovement
	fingerprints map[string]importMovement
	externalIDs  map[string]importMovement
}

func loadImportLookup(ctx context.Context, st *store.Store) (*importLookup, error) {
	accounts, err := st.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	categories, err := st.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := st.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	budgets, err := st.ListBudgets(ctx)
	if err != nil {
		return nil, err
	}
	txs, err := st.ListTransactions(ctx)
	if err != nil {
		return nil, err
	}
	l := &importLookup{
		store: st, accounts: accounts,
		accountByID: map[string]domain.Account{}, accountByName: map[string]domain.Account{},
		categoryByID: map[string]bool{}, categoryByName: map[string]string{},
		tagByID: map[string]bool{}, tagByName: map[string]string{},
		budgetByID: map[string]bool{}, budgetByName: map[string]string{},
		fingerprints: map[string]importMovement{}, externalIDs: map[string]importMovement{},
	}
	for _, a := range accounts {
		l.accountByID[a.ID] = a
		l.accountByName[strings.ToLower(strings.TrimSpace(a.Name))] = a
	}
	for _, c := range categories {
		l.categoryByID[c.ID] = true
		l.categoryByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}
	for _, t := range tags {
		l.tagByID[t.ID] = true
		l.tagByName[strings.ToLower(strings.TrimSpace(t.Name))] = t.ID
	}
	for _, b := range budgets {
		l.budgetByID[b.ID] = true
		l.budgetByName[strings.ToLower(strings.TrimSpace(b.Name))] = b.ID
	}
	seenPairs := map[string]bool{}
	for _, tx := range txs {
		pairKey := tx.PairKey()
		if seenPairs[pairKey] {
			continue
		}
		seenPairs[pairKey] = true
		m := importMovement{
			GroupID: tx.GroupID, Type: string(tx.Type), SourceID: tx.SourceID, TargetID: tx.TargetID,
			Amount: tx.Amount.Amount.StringFixed(2), Currency: tx.Amount.Currency,
			Date: tx.Date.UTC(), Description: tx.Description, ExternalID: tx.ExternalID,
		}
		l.existing = append(l.existing, m)
		l.fingerprints[importer.Fingerprint(tx.Type, tx.SourceID, tx.TargetID, m.Amount, m.Currency, m.Date, m.Description)] = m
		if tx.ExternalID != "" {
			l.externalIDs[tx.ExternalID] = m
		}
	}
	return l, nil
}

func (l *importLookup) resolveAccount(value string) (domain.Account, error) {
	value = strings.TrimSpace(value)
	if a, ok := l.accountByID[value]; ok {
		return a, nil
	}
	if a, ok := l.accountByName[strings.ToLower(value)]; ok {
		return a, nil
	}
	return domain.Account{}, fmt.Errorf("unknown account %q", value)
}

func (l *importLookup) resolveBudget(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if l.budgetByID[value] {
		return value, nil
	}
	if id, ok := l.budgetByName[strings.ToLower(value)]; ok {
		return id, nil
	}
	return "", fmt.Errorf("unknown budget %q", value)
}

func (l *importLookup) resolveCategory(ctx context.Context, value string, created *[]string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if l.categoryByID[value] {
		return value, nil
	}
	if id, ok := l.categoryByName[strings.ToLower(value)]; ok {
		return id, nil
	}
	c, err := l.store.CreateCategory(ctx, domain.Category{Name: value})
	if err != nil {
		return "", err
	}
	l.categoryByID[c.ID] = true
	l.categoryByName[strings.ToLower(value)] = c.ID
	if created != nil {
		*created = append(*created, c.Name)
	}
	return c.ID, nil
}

func (l *importLookup) resolveTag(ctx context.Context, value string, created *[]string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if l.tagByID[value] {
		return value, nil
	}
	if id, ok := l.tagByName[strings.ToLower(value)]; ok {
		return id, nil
	}
	t, err := l.store.CreateTag(ctx, domain.Tag{Name: value})
	if err != nil {
		return "", err
	}
	l.tagByID[t.ID] = true
	l.tagByName[strings.ToLower(value)] = t.ID
	if created != nil {
		*created = append(*created, t.Name)
	}
	return t.ID, nil
}

func (l *importLookup) validateRow(row importer.Row) (src, dst domain.Account, budgetID string, errs []string) {
	if row.Skip {
		return src, dst, "", nil
	}
	errs = append(errs, row.Errors...)
	if row.Parsed.SourceAccount != "" {
		a, err := l.resolveAccount(row.Parsed.SourceAccount)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			src = a
		}
	}
	if row.Parsed.DestinationAccount != "" {
		a, err := l.resolveAccount(row.Parsed.DestinationAccount)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			dst = a
		}
	}
	if src.ID != "" && dst.ID != "" && src.ID == dst.ID {
		errs = append(errs, "付款账户和收款账户不能相同")
	}
	if src.ID != "" && row.Parsed.Currency != "" && src.Currency != row.Parsed.Currency {
		errs = append(errs, fmt.Sprintf("账户 %q 币种 %s 与交易币种 %s 不一致", src.Name, src.Currency, row.Parsed.Currency))
	}
	if dst.ID != "" && row.Parsed.Currency != "" && dst.Currency != row.Parsed.Currency {
		errs = append(errs, fmt.Sprintf("账户 %q 币种 %s 与交易币种 %s 不一致", dst.Name, dst.Currency, row.Parsed.Currency))
	}
	if row.Parsed.Budget != "" {
		id, err := l.resolveBudget(row.Parsed.Budget)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			budgetID = id
		}
	}
	return src, dst, budgetID, errs
}

func (l *importLookup) exactDuplicate(row importer.Row, src, dst domain.Account, seenFP, seenExt map[string]importMovement) (importMovement, string, bool) {
	if row.Parsed.ExternalID != "" {
		if m, ok := seenExt[row.Parsed.ExternalID]; ok {
			return m, "external_id", true
		}
	}
	if row.Parsed.DateValue.IsZero() || row.Parsed.Amount == "" || src.ID == "" || dst.ID == "" {
		return importMovement{}, "", false
	}
	fp := importer.Fingerprint(domain.TransactionType(row.Parsed.Type), src.ID, dst.ID, row.Parsed.Amount, row.Parsed.Currency, row.Parsed.DateValue, row.Parsed.Description)
	if m, ok := seenFP[fp]; ok {
		return m, "fingerprint", true
	}
	return importMovement{}, "", false
}

func movementAmountEqual(a, b string) bool {
	da, errA := decimal.NewFromString(a)
	db, errB := decimal.NewFromString(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return da.Equal(db)
}

func dateDaysApart(a, b time.Time) int {
	ad := time.Date(a.UTC().Year(), a.UTC().Month(), a.UTC().Day(), 0, 0, 0, 0, time.UTC)
	bd := time.Date(b.UTC().Year(), b.UTC().Month(), b.UTC().Day(), 0, 0, 0, 0, time.UTC)
	diff := ad.Sub(bd)
	if diff < 0 {
		diff = -diff
	}
	return int(diff.Hours() / 24)
}

func findSuspectedDuplicate(row importer.Row, src, dst domain.Account, movements []importMovement) (importMovement, bool) {
	if row.Parsed.DateValue.IsZero() || row.Parsed.Amount == "" || src.ID == "" || dst.ID == "" {
		return importMovement{}, false
	}
	for _, m := range movements {
		if m.Type != row.Parsed.Type || m.Currency != row.Parsed.Currency {
			continue
		}
		if !movementAmountEqual(m.Amount, row.Parsed.Amount) || dateDaysApart(m.Date, row.Parsed.DateValue) > 1 {
			continue
		}
		if m.SourceID != src.ID && m.TargetID != dst.ID {
			continue
		}
		return m, true
	}
	return importMovement{}, false
}

func duplicateMessage(m importMovement, kind string) string {
	if kind == "external_id" {
		return fmt.Sprintf("外部流水号重复，已匹配已有交易（%s %s %s）", m.Date.Format("2006-01-02"), m.Amount, m.Description)
	}
	if kind == "fingerprint" {
		return fmt.Sprintf("交易指纹重复，已匹配已有交易（%s %s %s）", m.Date.Format("2006-01-02"), m.Amount, m.Description)
	}
	return fmt.Sprintf("疑似跨渠道重复：金额/日期接近，已匹配 %s 的交易（%s %s）", m.Date.Format("2006-01-02"), m.Amount, m.Description)
}

func (l *importLookup) addMovement(seenFP, seenExt map[string]importMovement, movements *[]importMovement, row importer.Row, src, dst domain.Account, groupID string) {
	m := importMovement{
		GroupID: groupID, Type: row.Parsed.Type, SourceID: src.ID, TargetID: dst.ID,
		Amount: row.Parsed.Amount, Currency: row.Parsed.Currency, Date: row.Parsed.DateValue.UTC(),
		Description: row.Parsed.Description, ExternalID: row.Parsed.ExternalID,
	}
	amount, err := decimal.NewFromString(row.Parsed.Amount)
	if err == nil {
		m.Amount = amount.StringFixed(2)
	}
	fp := importer.Fingerprint(domain.TransactionType(row.Parsed.Type), src.ID, dst.ID, m.Amount, m.Currency, m.Date, row.Parsed.Description)
	seenFP[fp] = m
	if row.Parsed.ExternalID != "" {
		seenExt[row.Parsed.ExternalID] = m
	}
	*movements = append(*movements, m)
}

func cloneMovements(src map[string]importMovement) map[string]importMovement {
	out := make(map[string]importMovement, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func importFields() []importFieldMeta {
	required := map[string]bool{}
	for _, f := range importer.RequiredFields {
		required[f] = true
	}
	out := make([]importFieldMeta, 0, len(importer.Fields))
	for _, f := range importer.Fields {
		out = append(out, importFieldMeta{Key: f, Label: importer.FieldLabels[f], Required: required[f]})
	}
	return out
}

func parseFormBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (s *Server) readImportUpload(w http.ResponseWriter, r *http.Request) (importUpload, bool) {
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, 9<<20)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("无法读取上传文件: %w", err))
			return importUpload{}, false
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("file is required"))
			return importUpload{}, false
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return importUpload{}, false
		}
		if len(data) > 8<<20 {
			writeErr(w, http.StatusBadRequest, errors.New("CSV 文件不能超过 8 MiB"))
			return importUpload{}, false
		}
		upload := importUpload{Filename: filepath.Base(header.Filename), Data: data}
		if raw := strings.TrimSpace(r.FormValue("mapping")); raw != "" {
			var mapping map[string]string
			if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("mapping 不是有效 JSON: %w", err))
				return importUpload{}, false
			}
			upload.Mapping = mapping
		}
		if raw := strings.TrimSpace(r.FormValue("defaults")); raw != "" {
			if err := json.Unmarshal([]byte(raw), &upload.Defaults); err != nil {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("defaults 不是有效 JSON: %w", err))
				return importUpload{}, false
			}
		}
		if raw := strings.TrimSpace(r.FormValue("type_defaults")); raw != "" {
			if err := json.Unmarshal([]byte(raw), &upload.TypeDefaults); err != nil {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("type_defaults 不是有效 JSON: %w", err))
				return importUpload{}, false
			}
		}
		return upload, true
	}
	data, err := readBodyLimited(r, 8<<20)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return importUpload{}, false
	}
	upload := importUpload{Filename: r.Header.Get("X-Filename"), Data: data}
	if upload.Filename == "" {
		upload.Filename = "upload.csv"
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("mapping")); raw != "" {
		var mapping map[string]string
		if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("mapping 不是有效 JSON: %w", err))
			return importUpload{}, false
		}
		upload.Mapping = mapping
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("defaults")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &upload.Defaults); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("defaults 不是有效 JSON: %w", err))
			return importUpload{}, false
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("type_defaults")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &upload.TypeDefaults); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("type_defaults 不是有效 JSON: %w", err))
			return importUpload{}, false
		}
	}
	return upload, true
}

func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	upload, ok := s.readImportUpload(w, r)
	if !ok {
		return
	}
	limit := 500
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 2000 {
		limit = 2000
	}
	out, err := s.previewImportData(r.Context(), upload, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) previewImportData(ctx context.Context, upload importUpload, limit int) (importPreviewResponse, error) {
	parsed, err := importer.ParseWithOptions(upload.Data, importer.Options{
		Mapping: upload.Mapping, Defaults: upload.Defaults, TypeDefaults: upload.TypeDefaults,
	})
	if err != nil {
		return importPreviewResponse{}, err
	}
	lookup, err := loadImportLookup(ctx, s.store)
	if err != nil {
		return importPreviewResponse{}, err
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 2000 {
		limit = 2000
	}
	seenFP := cloneMovements(lookup.fingerprints)
	seenExt := cloneMovements(lookup.externalIDs)
	movements := append([]importMovement(nil), lookup.existing...)
	allRows := make([]importPreviewRow, 0, len(parsed.Rows))
	summary := importPreviewSummary{}
	for _, row := range parsed.Rows {
		pr := importPreviewRow{
			RowNumber: row.RowNumber, Raw: row.Raw, Parsed: row.Parsed,
			Skip: row.Skip, SkipReason: row.SkipReason,
		}
		if row.Skip {
			pr.Status = "skip"
			summary.Skipped++
			allRows = append(allRows, pr)
			continue
		}
		src, dst, _, errs := lookup.validateRow(row)
		if len(errs) > 0 {
			pr.Errors = errs
			pr.Status = "error"
			summary.Errors++
			allRows = append(allRows, pr)
			continue
		}
		if m, kind, dup := lookup.exactDuplicate(row, src, dst, seenFP, seenExt); dup {
			pr.Status = "duplicate"
			pr.DuplicateKind = kind
			pr.DuplicateMessage = duplicateMessage(m, kind)
			pr.MatchedGroupID = m.GroupID
			summary.ExactDuplicates++
			allRows = append(allRows, pr)
			continue
		}
		if m, suspected := findSuspectedDuplicate(row, src, dst, movements); suspected {
			pr.Status = "suspected_duplicate"
			pr.DuplicateKind = "suspected_cross_channel"
			pr.DuplicateMessage = duplicateMessage(m, "suspected_cross_channel")
			pr.MatchedGroupID = m.GroupID
			summary.SuspectedDuplicates++
		} else {
			pr.Status = "ok"
			summary.OK++
		}
		lookup.addMovement(seenFP, seenExt, &movements, row, src, dst, "")
		allRows = append(allRows, pr)
	}
	truncated := false
	rowsOut := allRows
	if len(rowsOut) > limit {
		rowsOut = rowsOut[:limit]
		truncated = true
	}
	sum := sha256.Sum256(upload.Data)
	return importPreviewResponse{
		Filename: upload.Filename, FileSHA256: hex.EncodeToString(sum[:]), Fields: importFields(),
		Headers: parsed.Headers, SuggestedMapping: parsed.SuggestedMapping, Mapping: parsed.Mapping,
		MissingFields: parsed.MissingFields, Defaults: upload.Defaults, TypeDefaults: upload.TypeDefaults,
		TotalRows: parsed.TotalRows, Truncated: truncated,
		Rows: rowsOut, Summary: summary,
	}, nil
}

func parsedRowMap(p importer.ParsedRow) map[string]any {
	return map[string]any{
		"date": p.Date, "type": p.Type, "source_account": p.SourceAccount,
		"destination_account": p.DestinationAccount, "amount": p.Amount, "currency": p.Currency,
		"description": p.Description, "category": p.Category, "budget": p.Budget,
		"notes": p.Notes, "external_id": p.ExternalID, "cleared": p.Cleared,
		"reconciled": p.Reconciled, "tags": p.Tags,
	}
}

func rawRowMap(raw map[string]string) map[string]any {
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		out[k] = v
	}
	return out
}

func parseSkipRows(raw string) (map[int]bool, error) {
	out := map[int]bool{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out, nil
	}
	var rows []int
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, fmt.Errorf("skip_rows 必须是行号数组")
	}
	for _, n := range rows {
		out[n] = true
	}
	return out, nil
}

type importCommitOptions struct {
	SkipRows        map[int]bool
	SkipSuspected   bool
	AllowDuplicates bool
	Source          string
	Summary         map[string]any
}

func (s *Server) createImport(w http.ResponseWriter, r *http.Request) {
	upload, ok := s.readImportUpload(w, r)
	if !ok {
		return
	}
	skipRows, err := parseSkipRows(r.FormValue("skip_rows"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	opts := importCommitOptions{
		SkipRows: skipRows, AllowDuplicates: parseFormBool(r.FormValue("allow_duplicates")),
		SkipSuspected: parseFormBool(r.FormValue("skip_suspected")), Source: "csv",
	}
	batch, err := s.commitImportData(r.Context(), upload, opts)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r, "imports.completed", "import_batch", batch.ID, fmt.Sprintf("%d imported, %d errors", batch.ImportedTransactions, batch.ErrorCount))
	writeJSON(w, http.StatusCreated, batch)
}

func (s *Server) commitImportData(ctx context.Context, upload importUpload, opts importCommitOptions) (domain.ImportBatch, error) {
	parsed, err := importer.ParseWithOptions(upload.Data, importer.Options{
		Mapping: upload.Mapping, Defaults: upload.Defaults, TypeDefaults: upload.TypeDefaults,
	})
	if err != nil {
		return domain.ImportBatch{}, err
	}
	lookup, err := loadImportLookup(ctx, s.store)
	if err != nil {
		return domain.ImportBatch{}, err
	}
	source := opts.Source
	if source == "" {
		source = "csv"
	}
	sum := sha256.Sum256(upload.Data)
	now := time.Now().UTC()
	batch := domain.ImportBatch{
		ID: uuid.NewString(), Source: source, Filename: upload.Filename, FileSHA256: hex.EncodeToString(sum[:]),
		Mapping: parsed.Mapping, Status: "importing", TotalRows: parsed.TotalRows, CreatedAt: now,
	}
	if _, err := s.store.CreateImportBatch(ctx, batch); err != nil {
		return domain.ImportBatch{}, err
	}
	seenFP := cloneMovements(lookup.fingerprints)
	seenExt := cloneMovements(lookup.externalIDs)
	movements := append([]importMovement(nil), lookup.existing...)
	rows := make([]domain.ImportRow, 0, len(parsed.Rows))
	createdCategories := []string{}
	createdTags := []string{}
	imported := 0
	journalLines := 0
	skippedDuplicates := 0
	skippedSuspected := 0
	skippedRows := 0
	errorCount := 0

	for _, row := range parsed.Rows {
		ir := domain.ImportRow{
			BatchID: batch.ID, RowNumber: row.RowNumber, Raw: rawRowMap(row.Raw),
			Parsed: parsedRowMap(row.Parsed), CreatedAt: time.Now().UTC(),
		}
		if row.Skip {
			ir.Status = "skipped"
			ir.SkipReason = row.SkipReason
			skippedRows++
			rows = append(rows, ir)
			continue
		}
		if opts.SkipRows[row.RowNumber] {
			ir.Status = "skipped"
			ir.SkipReason = "用户选择跳过"
			skippedRows++
			rows = append(rows, ir)
			continue
		}
		src, dst, budgetID, errs := lookup.validateRow(row)
		if len(errs) > 0 {
			ir.Status = "error"
			ir.Error = strings.Join(errs, "; ")
			errorCount++
			rows = append(rows, ir)
			continue
		}
		if !opts.AllowDuplicates {
			if m, kind, dup := lookup.exactDuplicate(row, src, dst, seenFP, seenExt); dup {
				ir.Status = "duplicate"
				ir.DedupKind = kind
				ir.DedupMessage = duplicateMessage(m, kind)
				ir.MatchedGroupID = m.GroupID
				skippedDuplicates++
				rows = append(rows, ir)
				continue
			}
		}
		if m, suspected := findSuspectedDuplicate(row, src, dst, movements); suspected {
			ir.DedupKind = "suspected_cross_channel"
			ir.DedupMessage = duplicateMessage(m, "suspected_cross_channel")
			ir.MatchedGroupID = m.GroupID
			if opts.SkipSuspected {
				ir.Status = "suspected_duplicate"
				skippedSuspected++
				rows = append(rows, ir)
				continue
			}
		}
		categoryID, err := lookup.resolveCategory(ctx, row.Parsed.Category, &createdCategories)
		if err != nil {
			ir.Status = "error"
			ir.Error = err.Error()
			errorCount++
			rows = append(rows, ir)
			continue
		}
		tagIDs := make([]string, 0, len(row.Parsed.Tags))
		var tagErr error
		for _, tagName := range row.Parsed.Tags {
			tagID, err := lookup.resolveTag(ctx, tagName, &createdTags)
			if err != nil {
				tagErr = err
				break
			}
			tagIDs = append(tagIDs, tagID)
		}
		if tagErr != nil {
			ir.Status = "error"
			ir.Error = tagErr.Error()
			errorCount++
			rows = append(rows, ir)
			continue
		}
		in := createTransactionRequest{
			Type: domain.TransactionType(row.Parsed.Type), SourceID: src.ID, TargetID: dst.ID,
			Amount: row.Parsed.Amount, Currency: row.Parsed.Currency, Description: row.Parsed.Description,
			Date: row.Parsed.DateValue.UTC().Format(time.RFC3339), CategoryID: categoryID, BudgetID: budgetID,
			TagIDs: tagIDs, ExternalID: row.Parsed.ExternalID, Notes: row.Parsed.Notes,
			Cleared: row.Parsed.Cleared, Reconciled: row.Parsed.Reconciled,
		}
		result, _, err := s.createTransactionInternal(ctx, in)
		if err != nil {
			ir.Status = "error"
			ir.Error = err.Error()
			errorCount++
			rows = append(rows, ir)
			continue
		}
		ir.Status = "imported"
		ir.TransactionGroupID = result.GroupID
		imported++
		journalLines += 2
		lookup.addMovement(seenFP, seenExt, &movements, row, src, dst, result.GroupID)
		rows = append(rows, ir)
	}
	batch.ImportedTransactions = imported
	batch.ImportedJournalLines = journalLines
	batch.SkippedDuplicates = skippedDuplicates
	batch.SkippedSuspected = skippedSuspected
	batch.SkippedRows = skippedRows
	batch.ErrorCount = errorCount
	batch.Status = "completed"
	if errorCount > 0 {
		batch.Status = "completed_with_errors"
	}
	completed := time.Now().UTC()
	batch.CompletedAt = &completed
	batch.Summary = map[string]any{
		"created_categories": createdCategories,
		"created_tags":       createdTags,
		"defaults":           upload.Defaults,
		"type_defaults":      upload.TypeDefaults,
		"preview_only":       false,
	}
	for k, v := range opts.Summary {
		batch.Summary[k] = v
	}
	if err := s.store.SaveImportRows(ctx, rows); err != nil {
		return domain.ImportBatch{}, err
	}
	if err := s.store.UpdateImportBatch(ctx, batch); err != nil {
		return domain.ImportBatch{}, err
	}
	return batch, nil
}

func (s *Server) listImports(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	batches, err := s.store.ListImportBatches(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, batches)
}

func (s *Server) getImport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	batch, err := s.store.GetImportBatch(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("import batch not found"))
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
		return
	}
	rows, err := s.store.ListImportRows(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	batch.Rows = rows
	writeJSON(w, http.StatusOK, batch)
}

func (s *Server) rollbackImport(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	count, err := s.store.RollbackImportBatch(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("import batch not found"))
		} else {
			writeErr(w, http.StatusBadRequest, err)
		}
		return
	}
	batch, err := s.store.GetImportBatch(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "imports.rolled_back", "import_batch", id, fmt.Sprintf("%d groups", count))
	writeJSON(w, http.StatusOK, batch)
}
