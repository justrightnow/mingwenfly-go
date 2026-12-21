package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Server) createTransfer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FromID      string `json:"from_id"`
		ToID        string `json:"to_id"`
		Amount      string `json:"amount"`
		Currency    string `json:"currency"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.FromID == "" || in.ToID == "" || in.Amount == "" || in.Currency == "" {
		writeErr(w, http.StatusBadRequest, errors.New("from_id, to_id, amount and currency are required"))
		return
	}
	amount, err := decimal.NewFromString(in.Amount)
	if err != nil || amount.LessThanOrEqual(decimal.Zero) {
		writeErr(w, http.StatusBadRequest, errors.New("amount must be a positive decimal"))
		return
	}
	if err := s.store.TransferBetweenAccounts(r.Context(), in.FromID, in.ToID, strings.ToUpper(strings.TrimSpace(in.Currency)), amount); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	from, err := s.store.GetAccount(r.Context(), in.FromID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	to, err := s.store.GetAccount(r.Context(), in.ToID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "transfer.created", "account", from.ID, in.ToID+" "+amount.StringFixed(2)+" "+in.Currency)
	writeJSON(w, http.StatusCreated, map[string]any{"from": from, "to": to, "amount": amount.StringFixed(2), "currency": in.Currency, "description": in.Description})
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	var in domain.Account
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.Name == "" || in.Currency == "" {
		writeErr(w, 400, errors.New("name and currency are required"))
		return
	}
	if in.IncludeNetWorth == false && in.Type != domain.AccountExpense && in.Type != domain.AccountRevenue {
		in.IncludeNetWorth = true
	}
	in.Active = true
	out, err := s.store.CreateAccount(r.Context(), in)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.audit(r, "account.created", "account", out.ID, out.Name)
	writeJSON(w, 201, out)
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListAccounts(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Account) bool {
		switch opts.sort {
		case "balance":
			da, _ := decimal.NewFromString(a.Balance)
			db, _ := decimal.NewFromString(b.Balance)
			return da.LessThan(db)
		case "created_at":
			return a.CreatedAt.Before(b.CreatedAt)
		case "type":
			return string(a.Type) < string(b.Type)
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	}
	match := func(a domain.Account) bool {
		hay := strings.ToLower(a.Name + " " + string(a.Type) + " " + a.Currency)
		return strings.Contains(hay, opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetAccount(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) updateAccount(w http.ResponseWriter, r *http.Request) {
	current, err := s.store.GetAccount(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in domain.Account
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if in.Name == "" || in.Currency == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name and currency are required"))
		return
	}
	in.ID = current.ID
	in.Balance = current.Balance
	in.CreatedAt = current.CreatedAt
	if !in.Type.Valid() {
		writeErr(w, http.StatusBadRequest, errors.New("invalid account type"))
		return
	}
	out, err := s.store.UpdateAccount(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r, "account.updated", "account", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteAccount(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "in use") {
			writeErr(w, http.StatusConflict, err)
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, 500, err)
		return
	}
	s.audit(r, "account.deleted", "account", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adjustBalance(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var in struct {
		Amount string `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	delta, err := decimal.NewFromString(in.Amount)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid amount: %w", err))
		return
	}
	if err := s.store.UpdateBalance(r.Context(), id, delta); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	a, err := s.store.GetAccount(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "account.balance_adjusted", "account", id, in.Amount)
	writeJSON(w, http.StatusOK, a)
}
