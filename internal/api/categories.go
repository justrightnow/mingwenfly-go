package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func (s *Server) getCategory(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetCategory(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	var in domain.Category
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.ID = chi.URLParam(r, "id")
	out, err := s.store.UpdateCategory(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "category.updated", "category", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteCategory(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "category.deleted", "category", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getTag(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetTag(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateTag(w http.ResponseWriter, r *http.Request) {
	var in domain.Tag
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	in.ID = chi.URLParam(r, "id")
	out, err := s.store.UpdateTag(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "tag.updated", "tag", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteTag(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteTag(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "tag.deleted", "tag", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	var in domain.Category
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, 400, errors.New("name is required"))
		return
	}
	out, err := s.store.CreateCategory(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.audit(r, "category.created", "category", out.ID, out.Name)
	writeJSON(w, 201, out)
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListCategories(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Category) bool { return strings.ToLower(a.Name) < strings.ToLower(b.Name) }
	match := func(c domain.Category) bool { return strings.Contains(strings.ToLower(c.Name), opts.search) }
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) createTag(w http.ResponseWriter, r *http.Request) {
	var in domain.Tag
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, 400, errors.New("name is required"))
		return
	}
	out, err := s.store.CreateTag(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.audit(r, "tag.created", "tag", out.ID, out.Name)
	writeJSON(w, 201, out)
}

func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListTags(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Tag) bool { return strings.ToLower(a.Name) < strings.ToLower(b.Name) }
	match := func(t domain.Tag) bool { return strings.Contains(strings.ToLower(t.Name), opts.search) }
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}
