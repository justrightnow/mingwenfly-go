package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/auth"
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
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	first := !s.store.HasUsers()
	role := "user"
	if first {
		role = "admin"
	}
	id, err := s.store.CreateUser(r.Context(), in.Email, hash, role)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if first {
		_ = s.store.ClaimUnownedData(r.Context(), id)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "email": in.Email, "role": role})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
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
	secret, totpEnabled, err := s.store.UserTOTP(r.Context(), userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if totpEnabled {
		var totpIn struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&totpIn); err != nil || !auth.VerifyTOTP(secret, totpIn.Code) {
			writeErr(w, http.StatusUnauthorized, errors.New("invalid or missing TOTP code"))
			return
		}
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
	if err := s.store.SetTOTPSecret(r.Context(), p.ID, secret, false); err != nil {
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
	secret, _, err := s.store.UserTOTP(r.Context(), p.ID)
	if err != nil || !auth.VerifyTOTP(secret, in.Code) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid TOTP code"))
		return
	}
	if err := s.store.SetTOTPSecret(r.Context(), p.ID, secret, true); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
}
