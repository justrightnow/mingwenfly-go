package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	objectType := r.URL.Query().Get("object_type")
	objectID := r.URL.Query().Get("object_id")
	if objectType == "" || objectID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("object_type and object_id are required"))
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("file is required"))
		return
	}
	defer file.Close()
	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	id := uuid.NewString()
	storagePath := filepath.Join(s.uploadDir, id)
	out, err := os.Create(storagePath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	size, err := io.Copy(out, file)
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(storagePath)
		writeErr(w, http.StatusInternalServerError, errors.New("failed to store attachment"))
		return
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	a, err := s.store.CreateAttachment(r.Context(), domain.Attachment{
		ID: id, ObjectType: objectType, ObjectID: objectID, Filename: filepath.Base(header.Filename),
		ContentType: contentType, Size: size,
	}, storagePath)
	if err != nil {
		_ = os.Remove(storagePath)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "attachment.created", "attachment", a.ID, a.Filename)
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) listAttachments(w http.ResponseWriter, r *http.Request) {
	objectType, objectID := r.URL.Query().Get("object_type"), r.URL.Query().Get("object_id")
	if objectType == "" || objectID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("object_type and object_id are required"))
		return
	}
	out, err := s.store.ListAttachments(r.Context(), objectType, objectID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	a, path, err := s.store.GetAttachment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", a.Filename))
	w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	_, path, err := s.store.GetAttachment(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		writeErr(w, http.StatusInternalServerError, errors.New("failed to remove attachment file"))
		return
	}
	if _, err := s.store.DeleteAttachment(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.audit(r, "attachment.deleted", "attachment", id, "")
	w.WriteHeader(http.StatusNoContent)
}
