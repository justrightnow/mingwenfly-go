package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/recurrence"
	"github.com/justrightnow/mingwenfly-go/internal/store"
)

// RecurrenceService executes recurring transaction templates.
type RecurrenceService struct{ *Service }

// RecurrenceRunResult describes one executed recurrence occurrence.
type RecurrenceRunResult struct {
	RecurrenceID         string               `json:"recurrence_id"`
	Name                 string               `json:"name"`
	Date                 time.Time            `json:"date"`
	GroupID              string               `json:"group_id"`
	NextDate             time.Time            `json:"next_date"`
	RemainingRepetitions int                  `json:"remaining_repetitions"`
	Active               bool                 `json:"active"`
	Transactions         []domain.Transaction `json:"transactions,omitempty"`
}

// ExecuteRecurrence creates the transaction for the recurrence's next date and
// advances its schedule atomically.
func (s RecurrenceService) ExecuteRecurrence(ctx context.Context, actor string, rec domain.Recurrence) (RecurrenceRunResult, domain.Recurrence, error) {
	if err := recurrence.CanRun(rec); err != nil {
		return RecurrenceRunResult{}, rec, Conflict(err)
	}
	runDate := rec.NextDate
	in := CreateTransactionRequest{
		Type: rec.Type, SourceID: rec.SourceID, TargetID: rec.TargetID, Amount: rec.Amount,
		Currency: rec.Currency, Description: rec.Description, Date: runDate.Format(time.RFC3339),
		CategoryID: rec.CategoryID, RecurrenceID: rec.ID,
	}
	prep, err := s.Transactions.PrepareTransaction(ctx, in)
	if err != nil {
		return RecurrenceRunResult{}, rec, err
	}
	next, remaining, active := recurrence.Advance(rec)
	updated := rec
	updated.NextDate = next
	updated.RemainingRepetitions = remaining
	updated.Active = active
	if err := s.Store.ExecuteRecurrence(ctx, rec, updated, prep.Lines, prep.Deltas); err != nil {
		if err == store.ErrRecurrenceConflict {
			return RecurrenceRunResult{}, rec, Conflict(err)
		}
		return RecurrenceRunResult{}, rec, Internal(err)
	}
	rec = updated
	s.Transactions.EmitTransactionCreated(ctx, prep)
	s.DispatchEvent(ctx, "recurrence.executed", map[string]any{
		"recurrence_id":         rec.ID,
		"name":                  rec.Name,
		"group_id":              prep.GroupID,
		"date":                  runDate.Format(time.RFC3339),
		"next_date":             next.Format(time.RFC3339),
		"remaining_repetitions": remaining,
		"active":                active,
	})
	s.CreateNotification(ctx, "Recurrence executed: "+rec.Name,
		fmt.Sprintf("Created transaction of %s %s; next date %s", rec.Amount, rec.Currency, next.Format("2006-01-02")), "info")
	_ = s.Store.CreateAuditEntry(ctx, actor, "recurrence.executed", "recurrence", rec.ID, next.Format(time.RFC3339))
	out := RecurrenceRunResult{
		RecurrenceID: rec.ID, Name: rec.Name, Date: runDate, GroupID: prep.GroupID,
		NextDate: next, RemainingRepetitions: remaining, Active: active, Transactions: prep.Lines,
	}
	return out, rec, nil
}

// RunDueRecurrenceList executes due recurrences in a list, capped at 500 runs.
func (s RecurrenceService) RunDueRecurrenceList(ctx context.Context, actor string, items []domain.Recurrence, asOf time.Time) ([]RecurrenceRunResult, []map[string]any, int) {
	const maxRuns = 500
	results := make([]RecurrenceRunResult, 0)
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
			res, updated, err := s.ExecuteRecurrence(ctx, actor, rec)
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

// StartRecurrenceRunner executes due recurring transactions in the background.
func (s *Service) StartRecurrenceRunner(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		s.RunDueRecurrencesOnce(ctx, time.Now().UTC())
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.RunDueRecurrencesOnce(ctx, time.Now().UTC())
			}
		}
	}()
}

// RunDueRecurrencesOnce executes due recurrences across all owners.
func (s *Service) RunDueRecurrencesOnce(ctx context.Context, asOf time.Time) int {
	items, err := s.Store.ListAllRecurrences(ctx)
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
		ownerSvc := s.ForOwner(owner)
		_, failures, executed := ownerSvc.Recurrences.RunDueRecurrenceList(ctx, "system", byOwner[owner], asOf)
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
