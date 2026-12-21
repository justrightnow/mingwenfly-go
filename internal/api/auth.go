package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/auth"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Email == "" || len(in.Password) < 8 {
		writeErr(w, http.StatusBadRequest, errors.New("email and password (at least 8 characters) are required"))
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	id, role, _, err := s.store.RegisterUser(r.Context(), in.Email, hash)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "email": in.Email, "role": role})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	userID, hash, role, err := s.store.UserByEmail(r.Context(), in.Email)
	if err != nil || !auth.VerifyPassword(hash, in.Password) {
		writeErr(w, http.StatusUnauthorized, errors.New("invalid email or password"))
		return
	}
	required, ok, err := s.store.VerifyLoginTOTP(r.Context(), userID, in.Code, time.Now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if required && !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("invalid or missing TOTP code"))
		return
	}
	token, err := auth.NewToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if _, err := s.store.CreateToken(r.Context(), userID, "login", auth.HashToken(token)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "token_type": "Bearer", "role": role, "user_id": userID})
}

func (s *Server) createAPIToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	token, err := auth.NewToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if _, err := s.store.CreateToken(r.Context(), p.ID, in.Name, auth.HashToken(token)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "token_type": "Bearer", "name": in.Name})
}

func (s *Server) listAPITokens(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	out, err := s.store.ListTokens(r.Context(), p.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	if err := s.store.RevokeToken(r.Context(), p.ID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setupTOTP(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.store.SetupTOTPSecret(r.Context(), p.ID, secret); err != nil {
		if errors.Is(err, store.ErrTOTPAlreadyEnabled) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"secret": secret, "enabled": false})
}

func (s *Server) enableTOTP(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	enabled, err := s.store.EnableTOTP(r.Context(), p.ID, in.Code, time.Now())
	if err != nil {
		if errors.Is(err, store.ErrTOTPAlreadyEnabled) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !enabled {
		writeErr(w, http.StatusBadRequest, errors.New("invalid TOTP code"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
}
