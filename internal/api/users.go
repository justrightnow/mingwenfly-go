package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/justrightnow/mingwenfly-go/internal/auth"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// ownerMiddleware injects the authenticated user's ID into the store scope.
func (s *Server) ownerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := auth.FromContext(r.Context()); ok && p.ID != "" && p.ID != "bootstrap" {
			r = r.WithContext(store.WithOwner(r.Context(), p.ID))
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin enforces the admin role when authentication is enabled.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if !s.authEnabled() {
		return true
	}
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return false
	}
	if p.Role != "admin" {
		writeErr(w, http.StatusForbidden, errors.New("admin role required"))
		return false
	}
	return true
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	if p.ID == "bootstrap" {
		writeJSON(w, http.StatusOK, domain.User{ID: "bootstrap", Email: s.bootstrapEmail, Role: "admin"})
		return
	}
	user, err := s.store.GetUser(r.Context(), p.ID)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	out, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if out == nil {
		out = []domain.User{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Email) == "" || len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, errors.New("email and password (at least 8 characters) are required"))
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	in.Role = strings.ToLower(strings.TrimSpace(in.Role))
	if in.Role == "" {
		in.Role = "user"
	}
	if in.Role != "admin" && in.Role != "user" {
		writeErr(w, http.StatusBadRequest, errors.New("role must be admin or user"))
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	id, err := s.store.CreateUser(r.Context(), in.Email, hash, in.Role)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.Role = strings.ToLower(strings.TrimSpace(in.Role))
	if in.Role != "admin" && in.Role != "user" {
		writeErr(w, http.StatusBadRequest, errors.New("role must be admin or user"))
		return
	}
	if user.Role == "admin" && in.Role != "admin" {
		users, err := s.store.ListUsers(r.Context())
		if err == nil {
			admins := 0
			for _, u := range users {
				if u.Role == "admin" {
					admins++
				}
			}
			if admins <= 1 {
				writeErr(w, http.StatusBadRequest, errors.New("cannot demote the last admin"))
				return
			}
		}
	}
	if err := s.store.UpdateUserRole(r.Context(), id, in.Role); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	user.Role = in.Role
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if p, ok := auth.FromContext(r.Context()); ok && p.ID == id {
		writeErr(w, http.StatusBadRequest, errors.New("cannot delete the current user"))
		return
	}
	user, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if user.Role == "admin" {
		users, err := s.store.ListUsers(r.Context())
		if err == nil {
			admins := 0
			for _, u := range users {
				if u.Role == "admin" {
					admins++
				}
			}
			if admins <= 1 {
				writeErr(w, http.StatusBadRequest, errors.New("cannot delete the last admin"))
				return
			}
		}
	}
	deleteData := strings.EqualFold(r.URL.Query().Get("delete_data"), "true") || r.URL.Query().Get("delete_data") == "1"
	if err := s.store.DeleteUserAccount(r.Context(), id, deleteData); err != nil {
		if strings.Contains(err.Error(), "last admin") {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
