package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/recurrence"
	"github.com/justrightnow/mingwenfly-go/internal/service"
	"github.com/justrightnow/mingwenfly-go/internal/store"
	"github.com/shopspring/decimal"
)

type recurrenceRunResult = service.RecurrenceRunResult

func (s *Server) getRecurrence(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetRecurrence(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func decodeRecurrenceBody(r *http.Request, base domain.Recurrence) (domain.Recurrence, error) {
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		return base, err
	}
	clearUntil := false
	for _, field := range []string{"start_date", "next_date", "repeat_until"} {
		value, ok := raw[field]
		if !ok {
			continue
		}
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			if field == "repeat_until" {
				clearUntil = true
			}
			delete(raw, field)
			continue
		}
		if t, err := time.Parse("2006-01-02", text); err == nil {
			text = t.Format(time.RFC3339)
		}
		encoded, _ := json.Marshal(text)
		raw[field] = encoded
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return base, err
	}
	if err := json.Unmarshal(data, &base); err != nil {
		return base, err
	}
	if clearUntil {
		base.RepeatUntil = time.Time{}
	}
	return base, nil
}

func (s *Server) updateRecurrence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	expected, err := s.store.GetRecurrence(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	in, err := decodeRecurrenceBody(r, expected)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.ID = id
	in = recurrence.Normalize(in)
	if err := recurrence.Validate(in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.store.UpdateRecurrenceIfUnchanged(r.Context(), in, expected)
	if err != nil {
		if errors.Is(err, store.ErrRecurrenceConflict) {
			writeErr(w, http.StatusConflict, errors.New("recurrence changed concurrently; retry"))
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "recurrence.updated", "recurrence", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteRecurrence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteRecurrence(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "recurrence.deleted", "recurrence", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) createRecurrence(w http.ResponseWriter, r *http.Request) {
	in, err := decodeRecurrenceBody(r, domain.Recurrence{})
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.StartDate.IsZero() {
		in.StartDate = time.Now().UTC().Truncate(24 * time.Hour)
	}
	if in.NextDate.IsZero() {
		in.NextDate = in.StartDate
	}
	in = recurrence.Normalize(in)
	if err := recurrence.Validate(in); err != nil {
		writeErr(w, 400, err)
		return
	}
	in.Active = true
	out, err := s.store.CreateRecurrence(r.Context(), in)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	s.audit(r, "recurrence.created", "recurrence", out.ID, out.Name)
	writeJSON(w, 201, out)
}

func (s *Server) listRecurrences(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListRecurrences(r.Context())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Recurrence) bool {
		switch opts.sort {
		case "name":
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case "start_date":
			return a.StartDate.Before(b.StartDate)
		case "amount":
			da, _ := decimal.NewFromString(a.Amount)
			db, _ := decimal.NewFromString(b.Amount)
			return da.LessThan(db)
		default:
			return a.NextDate.Before(b.NextDate)
		}
	}
	match := func(rec domain.Recurrence) bool {
		return strings.Contains(strings.ToLower(rec.Name+" "+rec.Description), opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) runRecurrence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, err := s.store.GetRecurrence(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("recurrence not found"))
		return
	}
	res, _, err := s.svc.Recurrences.ExecuteRecurrence(r.Context(), s.actor(r), rec)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created": true, "next_date": res.NextDate, "remaining_repetitions": res.RemainingRepetitions,
		"active": res.Active, "transactions": res.Transactions,
	})
}

func (s *Server) runDueRecurrences(w http.ResponseWriter, r *http.Request) {
	asOf := time.Now().UTC()
	if raw := r.URL.Query().Get("as_of"); raw != "" {
		parsed, err := parseDateParam(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("as_of must be YYYY-MM-DD or RFC3339"))
			return
		}
		asOf = parsed
	} else {
		var body struct {
			AsOf string `json:"as_of"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&body); err == nil && body.AsOf != "" {
				parsed, err := parseDateParam(body.AsOf)
				if err != nil {
					writeErr(w, http.StatusBadRequest, errors.New("as_of must be YYYY-MM-DD or RFC3339"))
					return
				}
				asOf = parsed
			}
		}
	}
	items, err := s.store.ListRecurrences(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	results, failures, executed := s.svc.Recurrences.RunDueRecurrenceList(r.Context(), s.actor(r), items, asOf)
	writeJSON(w, http.StatusOK, map[string]any{
		"as_of": asOf, "executed": executed, "results": results, "failures": failures,
	})
}

// StartRecurrenceRunner executes due recurring transactions in the background.
func (s *Server) StartRecurrenceRunner(ctx context.Context, interval time.Duration) {
	s.svc.StartRecurrenceRunner(ctx, interval)
}

func (s *Server) runDueRecurrencesOnce(ctx context.Context, asOf time.Time) int {
	return s.svc.RunDueRecurrencesOnce(ctx, asOf)
}
