package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/service"
)

type importFieldMeta = service.ImportFieldMeta
type importPreviewRow = service.ImportPreviewRow
type importPreviewSummary = service.ImportPreviewSummary
type importPreviewResponse = service.ImportPreviewResponse
type importUpload = service.ImportUpload
type importCommitOptions = service.ImportCommitOptions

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
	out, err := s.svc.Imports.PreviewImport(r.Context(), upload, limit)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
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
	batch, err := s.svc.Imports.CommitImport(r.Context(), upload, opts)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	s.audit(r, "imports.completed", "import_batch", batch.ID, fmt.Sprintf("%d imported, %d errors", batch.ImportedTransactions, batch.ErrorCount))
	writeJSON(w, http.StatusCreated, batch)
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
	count, batch, err := s.svc.Imports.RollbackImport(r.Context(), id)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	s.audit(r, "imports.rolled_back", "import_batch", id, fmt.Sprintf("%d groups", count))
	writeJSON(w, http.StatusOK, batch)
}
