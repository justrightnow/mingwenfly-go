package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
)

// SupportedWebhookEvents lists events that can be subscribed to.
var SupportedWebhookEvents = []string{
	"transaction.created", "recurrence.executed", "budget.over_budget", "webhook.test",
}

func webhookMatches(hook domain.Webhook, event string) bool {
	if len(hook.Events) == 0 {
		return true
	}
	for _, pattern := range hook.Events {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" || pattern == "*" || pattern == event {
			return true
		}
		if strings.HasSuffix(pattern, ".*") && strings.HasPrefix(event, strings.TrimSuffix(pattern, "*")) {
			return true
		}
	}
	return false
}

func validateWebhookURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("url must be a valid http or https URL")
	}
	return nil
}

func normalizeWebhookEvents(events []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, event := range events {
		event = strings.TrimSpace(event)
		if event == "" || seen[event] {
			continue
		}
		seen[event] = true
		out = append(out, event)
	}
	return out
}

// dispatchEvent sends an event to the deprecated legacy env webhook (kept until
// v1.0) and all subscribed database webhooks, recording each delivery attempt.
func (s *Server) dispatchEvent(ctx context.Context, event string, payload any) {
	if s.webhook != nil && s.webhook.URL != "" {
		_, _ = s.webhook.SendWithResult(ctx, event, payload)
	}
	hooks, err := s.store.ListWebhooks(ctx)
	if err != nil {
		return
	}
	for _, hook := range hooks {
		if !hook.Active || !webhookMatches(hook, event) {
			continue
		}
		s.deliverWebhook(ctx, hook, event, payload)
	}
}

const webhookMaxAttempts = 3

func (s *Server) deliverWebhook(ctx context.Context, hook domain.Webhook, event string, payload any) domain.WebhookDelivery {
	client := &notify.Webhook{URL: hook.URL, Secret: hook.Secret}
	body, _ := json.Marshal(map[string]any{"event": event, "payload": payload, "sent_at": time.Now().UTC()})
	var result notify.DeliveryResult
	var err error
	attempts := 0
	for attempts < webhookMaxAttempts {
		attempts++
		result, err = client.SendRaw(ctx, body)
		if err == nil {
			break
		}
		if attempts < webhookMaxAttempts {
			select {
			case <-ctx.Done():
				attempts = webhookMaxAttempts
			case <-time.After(time.Duration(attempts) * 100 * time.Millisecond):
			}
		}
	}
	delivery := domain.WebhookDelivery{
		WebhookID:    hook.ID,
		Event:        event,
		URL:          hook.URL,
		Payload:      string(body),
		StatusCode:   result.StatusCode,
		ResponseBody: result.ResponseBody,
		Success:      err == nil,
		Attempts:     attempts,
		DurationMS:   result.DurationMS,
	}
	if err != nil {
		delivery.Error = err.Error()
	}
	persistCtx := context.WithoutCancel(ctx)
	saved, saveErr := s.store.CreateWebhookDelivery(persistCtx, delivery)
	if err != nil {
		_, _ = s.store.CreateNotification(persistCtx, domain.Notification{
			Title:   "Webhook delivery failed",
			Message: fmt.Sprintf("%s to %s failed after %d attempt(s): %s", event, hook.URL, attempts, err.Error()),
			Type:    "error",
		})
	}
	if saveErr != nil {
		return delivery
	}
	return saved
}

func (s *Server) createNotification(ctx context.Context, title, message, typ string) {
	_, _ = s.store.CreateNotification(ctx, domain.Notification{Title: title, Message: message, Type: typ})
}

type webhookRequest struct {
	Name   string    `json:"name"`
	URL    string    `json:"url"`
	Secret *string   `json:"secret"`
	Events *[]string `json:"events"`
	Active *bool     `json:"active"`
}

func (s *Server) listWebhookEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, SupportedWebhookEvents)
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.ListWebhooks(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	opts := parseListOptions(r.URL.Query())
	less := func(a, b domain.Webhook) bool {
		switch opts.sort {
		case "created_at":
			return a.CreatedAt.Before(b.CreatedAt)
		case "url":
			return a.URL < b.URL
		default:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	}
	match := func(hook domain.Webhook) bool {
		return strings.Contains(strings.ToLower(hook.Name+" "+hook.URL), opts.search)
	}
	page, total := applyList(out, opts, less, match)
	writeListJSON(w, page, total)
}

func (s *Server) getWebhook(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GetWebhook(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var in webhookRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	if in.Name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if err := validateWebhookURL(in.URL); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	hook := domain.Webhook{Name: in.Name, URL: in.URL, Active: true, Events: []string{}}
	if in.Secret != nil {
		hook.Secret = *in.Secret
	}
	if in.Events != nil {
		hook.Events = normalizeWebhookEvents(*in.Events)
	}
	if in.Active != nil {
		hook.Active = *in.Active
	}
	out, err := s.store.CreateWebhook(r.Context(), hook)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "webhook.created", "webhook", out.ID, out.Name)
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	hook, err := s.store.GetWebhook(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	var in webhookRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(in.Name) != "" {
		hook.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.URL) != "" {
		hook.URL = strings.TrimSpace(in.URL)
	}
	if in.Secret != nil {
		hook.Secret = *in.Secret
	}
	if in.Events != nil {
		hook.Events = normalizeWebhookEvents(*in.Events)
	}
	if in.Active != nil {
		hook.Active = *in.Active
	}
	if err := validateWebhookURL(hook.URL); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out, err := s.store.UpdateWebhook(r.Context(), hook)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "webhook.updated", "webhook", out.ID, out.Name)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.store.DeleteWebhook(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.audit(r, "webhook.deleted", "webhook", id, "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	hook, err := s.store.GetWebhook(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	delivery := s.deliverWebhook(r.Context(), hook, "webhook.test", map[string]any{
		"webhook_id": hook.ID,
		"message":    "test delivery",
	})
	writeJSON(w, http.StatusOK, delivery)
}

func (s *Server) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if _, err := s.store.GetWebhook(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	out, err := s.store.ListWebhookDeliveries(r.Context(), id, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if out == nil {
		out = []domain.WebhookDelivery{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) {
	unread := false
	switch strings.ToLower(r.URL.Query().Get("unread")) {
	case "1", "true", "yes":
		unread = true
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	out, err := s.store.ListNotifications(r.Context(), unread, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if out == nil {
		out = []domain.Notification{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) readNotification(w http.ResponseWriter, r *http.Request) {
	if err := s.store.MarkNotificationRead(r.Context(), chi.URLParam(r, "id"), true); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) readAllNotifications(w http.ResponseWriter, r *http.Request) {
	if err := s.store.MarkAllNotificationsRead(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteNotification(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteNotification(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) redeliverWebhook(w http.ResponseWriter, r *http.Request) {
	hook, err := s.store.GetWebhook(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	delivery, err := s.store.GetWebhookDelivery(r.Context(), chi.URLParam(r, "deliveryID"))
	if err != nil || delivery.WebhookID != hook.ID {
		writeErr(w, http.StatusNotFound, errors.New("delivery not found"))
		return
	}
	client := &notify.Webhook{URL: hook.URL, Secret: hook.Secret}
	result, sendErr := client.SendRaw(r.Context(), []byte(delivery.Payload))
	next := domain.WebhookDelivery{
		WebhookID:    hook.ID,
		Event:        delivery.Event,
		URL:          hook.URL,
		Payload:      delivery.Payload,
		StatusCode:   result.StatusCode,
		ResponseBody: result.ResponseBody,
		Success:      sendErr == nil,
		Attempts:     1,
		DurationMS:   result.DurationMS,
	}
	if sendErr != nil {
		next.Error = sendErr.Error()
	}
	persistCtx := context.WithoutCancel(r.Context())
	saved, saveErr := s.store.CreateWebhookDelivery(persistCtx, next)
	if sendErr != nil {
		s.createNotification(persistCtx, "Webhook delivery failed",
			fmt.Sprintf("Redelivery of %s to %s failed: %s", delivery.Event, hook.URL, sendErr.Error()), "error")
	}
	if saveErr != nil {
		writeErr(w, http.StatusInternalServerError, saveErr)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}
