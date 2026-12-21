package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Server) createPiggyBank(w http.ResponseWriter, r *http.Request) {
	var in domain.PiggyBank
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" || in.AccountID == "" || in.Currency == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name, account_id and currency are required"))
		return
	}
	if in.TargetAmount != "" {
		if _, err := decimal.NewFromString(in.TargetAmount); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid target_amount: %w", err))
			return
		}
	}
	in.Active = true
	out, err := s.store.CreatePiggyBank(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	s.audit(r, "piggy_bank.created", "piggy_bank", out.ID, out.Name)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listPiggyBanks(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListPiggyBanks(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) piggyBankDeposit(w http.ResponseWriter, r *http.Request) {
	s.piggyBankMove(w, r, true)
}

func (s *Server) piggyBankWithdraw(w http.ResponseWriter, r *http.Request) {
	s.piggyBankMove(w, r, false)
}

func (s *Server) piggyBankMove(w http.ResponseWriter, r *http.Request, deposit bool) {
	id := chi.URLParam(r, "id")
	var in struct {
		Amount string `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	delta, err := decimal.NewFromString(in.Amount)
	if err != nil || delta.LessThanOrEqual(decimal.Zero) {
		writeErr(w, http.StatusBadRequest, errors.New("amount must be a positive decimal"))
		return
	}
	// The store updates the linked account balance and the reservation in one
	// SQL transaction so concurrent moves cannot lose updates or go negative.
	out, err := s.store.MovePiggyBank(r.Context(), id, deposit, delta)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, errors.New("piggy bank not found"))
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	action := "piggy_bank.withdrawn"
	if deposit {
		action = "piggy_bank.deposited"
	}
	s.audit(r, action, "piggy_bank", id, in.Amount)
	writeJSON(w, http.StatusOK, out)
}
