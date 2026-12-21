package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/shopspring/decimal"
)

func (s *Server) createExchangeRate(w http.ResponseWriter, r *http.Request) {
	var in domain.ExchangeRate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.store.UpsertExchangeRate(r.Context(), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.audit(r, "exchange_rate.upserted", "exchange_rate", out.ID, out.Source+"/"+out.Target)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listExchangeRates(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListExchangeRates(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) convertCurrency(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	amount, err := decimal.NewFromString(q.Get("amount"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid amount"))
		return
	}
	source, target := strings.ToUpper(q.Get("source")), strings.ToUpper(q.Get("target"))
	if source == "" || target == "" {
		writeErr(w, http.StatusBadRequest, errors.New("source and target are required"))
		return
	}
	date := time.Now().UTC()
	if raw := q.Get("date"); raw != "" {
		date, err = time.Parse("2006-01-02", raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("invalid date"))
			return
		}
	}
	rate, err := s.store.GetExchangeRate(r.Context(), source, target, date)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("exchange rate not found"))
		return
	}
	factor, err := decimal.NewFromString(rate.Rate)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	result := amount.Mul(factor)
	writeJSON(w, http.StatusOK, map[string]any{
		"amount": amount.String(), "source": source, "target": target,
		"rate": rate.Rate, "date": date.Format("2006-01-02"), "converted": result.StringFixed(2),
	})
}
