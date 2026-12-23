package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/recurrence"
	"github.com/justrightnow/mingwenfly-go/internal/store"
	"github.com/shopspring/decimal"
)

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

type recurrenceRunResult struct {
	RecurrenceID         string               `json:"recurrence_id"`
	Name                 string               `json:"name"`
	Date                 time.Time            `json:"date"`
	GroupID              string               `json:"group_id"`
	NextDate             time.Time            `json:"next_date"`
	RemainingRepetitions int                  `json:"remaining_repetitions"`
	Active               bool                 `json:"active"`
	Transactions         []domain.Transaction `json:"transactions,omitempty"`
}

// executeRecurrence creates the transaction for the recurrence's next date and
// advances its schedule.
func (s *Server) executeRecurrence(ctx context.Context, actor string, rec domain.Recurrence) (recurrenceRunResult, domain.Recurrence, error) {
	if err := recurrence.CanRun(rec); err != nil {
		return recurrenceRunResult{}, rec, err
	}
	runDate := rec.NextDate
	in := createTransactionRequest{
		Type: rec.Type, SourceID: rec.SourceID, TargetID: rec.TargetID, Amount: rec.Amount,
		Currency: rec.Currency, Description: rec.Description, Date: runDate.Format(time.RFC3339),
		CategoryID: rec.CategoryID, RecurrenceID: rec.ID,
	}
	prep, status, err := s.prepareTransaction(ctx, in)
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		return recurrenceRunResult{}, rec, err
	}
	next, remaining, active := recurrence.Advance(rec)
	updated := rec
	updated.NextDate = next
	updated.RemainingRepetitions = remaining
	updated.Active = active
	// Persist the transaction, balance deltas and schedule advance atomically.
	// A concurrent run or stale edit fails the compare-and-swap check instead
	// of creating a duplicate transaction for the same occurrence.
	if err := s.store.ExecuteRecurrence(ctx, rec, updated, prep.lines, prep.deltas); err != nil {
		return recurrenceRunResult{}, rec, err
	}
	rec = updated
	s.emitTransactionCreated(ctx, prep)
	s.dispatchEvent(ctx, "recurrence.executed", map[string]any{
		"recurrence_id":         rec.ID,
		"name":                  rec.Name,
		"group_id":              prep.groupID,
		"date":                  runDate.Format(time.RFC3339),
		"next_date":             next.Format(time.RFC3339),
		"remaining_repetitions": remaining,
		"active":                active,
	})
	s.createNotification(ctx, "Recurrence executed: "+rec.Name,
		fmt.Sprintf("Created transaction of %s %s; next date %s", rec.Amount, rec.Currency, next.Format("2006-01-02")), "info")
	_ = s.store.CreateAuditEntry(ctx, actor, "recurrence.executed", "recurrence", rec.ID, next.Format(time.RFC3339))
	out := recurrenceRunResult{
		RecurrenceID: rec.ID, Name: rec.Name, Date: runDate, GroupID: prep.groupID,
		NextDate: next, RemainingRepetitions: remaining, Active: active, Transactions: prep.lines,
	}
	return out, rec, nil
}

func (s *Server) runRecurrence(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	rec, err := s.store.GetRecurrence(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("recurrence not found"))
		return
	}
	if err := recurrence.CanRun(rec); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	res, _, err := s.executeRecurrence(r.Context(), s.actor(r), rec)
	if err != nil {
		if errors.Is(err, store.ErrRecurrenceConflict) {
			writeErr(w, http.StatusConflict, errors.New("recurrence changed concurrently; retry"))
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created": true, "next_date": res.NextDate, "remaining_repetitions": res.RemainingRepetitions,
		"active": res.Active, "transactions": res.Transactions,
	})
}

func (s *Server) runDueRecurrenceList(ctx context.Context, actor string, items []domain.Recurrence, asOf time.Time) ([]recurrenceRunResult, []map[string]any, int) {
	const maxRuns = 500
	results := make([]recurrenceRunResult, 0)
	failures := make([]map[string]any, 0)
	executed := 0
	for _, rec := range items {
		for executed < maxRuns {
			if err := recurrence.CanRun(rec); err != nil {
				break
			}
			if rec.NextDate.After(asOf) {
				break
			}
			res, updated, err := s.executeRecurrence(ctx, actor, rec)
			if err != nil {
				failures = append(failures, map[string]any{"recurrence_id": rec.ID, "name": rec.Name, "error": err.Error()})
				break
			}
			results = append(results, res)
			rec = updated
			executed++
		}
		if executed >= maxRuns {
			break
		}
	}
	return results, failures, executed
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
	results, failures, executed := s.runDueRecurrenceList(r.Context(), s.actor(r), items, asOf)
	writeJSON(w, http.StatusOK, map[string]any{
		"as_of": asOf, "executed": executed, "results": results, "failures": failures,
	})
}

// StartRecurrenceRunner executes due recurring transactions in the background
// for every owner. It runs once immediately and then on each interval.
func (s *Server) StartRecurrenceRunner(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		s.runDueRecurrencesOnce(ctx, time.Now().UTC())
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runDueRecurrencesOnce(ctx, time.Now().UTC())
			}
		}
	}()
}

// runDueRecurrencesOnce executes due recurrences across all owners and returns
// the number of occurrences created. Failures are logged and do not stop other
// owners or recurrences from running.
func (s *Server) runDueRecurrencesOnce(ctx context.Context, asOf time.Time) int {
	items, err := s.store.ListAllRecurrences(ctx)
	if err != nil {
		log.Printf("recurrence runner: list recurrences: %v", err)
		return 0
	}
	byOwner := make(map[string][]domain.Recurrence)
	order := make([]string, 0)
	for _, item := range items {
		if _, ok := byOwner[item.OwnerID]; !ok {
			order = append(order, item.OwnerID)
		}
		byOwner[item.OwnerID] = append(byOwner[item.OwnerID], item.Recurrence)
	}
	total := 0
	for _, owner := range order {
		if ctx.Err() != nil {
			return total
		}
		ownerServer := s.withStore(s.store.ForOwner(owner))
		_, failures, executed := ownerServer.runDueRecurrenceList(ctx, "system", byOwner[owner], asOf)
		total += executed
		for _, failure := range failures {
			log.Printf("recurrence runner: owner=%q recurrence=%v error=%v", owner, failure["name"], failure["error"])
		}
	}
	if total > 0 {
		log.Printf("recurrence runner: executed %d due occurrence(s)", total)
	}
	return total
}
