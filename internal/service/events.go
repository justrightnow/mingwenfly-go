package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
	"github.com/justrightnow/mingwenfly-go/internal/notify"
)

// DispatchEvent sends an event to the legacy env webhook and all subscribed
// database webhooks, recording each delivery attempt.
func (s *Service) DispatchEvent(ctx context.Context, event string, payload any) {
	if s.Webhook != nil && s.Webhook.URL != "" {
		_, _ = s.Webhook.SendWithResult(ctx, event, payload)
	}
	hooks, err := s.Store.ListWebhooks(ctx)
	if err != nil {
		return
	}
	for _, hook := range hooks {
		if !hook.Active || !webhookMatches(hook, event) {
			continue
		}
		s.DeliverWebhook(ctx, hook, event, payload)
	}
}

func webhookMatches(hook domain.Webhook, event string) bool {
	if len(hook.Events) == 0 {
		return true
	}
	for _, pattern := range hook.Events {
		if pattern == "" || pattern == "*" || pattern == event {
			return true
		}
		if len(pattern) > 2 && pattern[len(pattern)-2:] == ".*" && len(event) >= len(pattern)-1 && event[:len(pattern)-1] == pattern[:len(pattern)-1] {
			return true
		}
	}
	return false
}

const webhookMaxAttempts = 3

func (s *Service) DeliverWebhook(ctx context.Context, hook domain.Webhook, event string, payload any) domain.WebhookDelivery {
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
	saved, saveErr := s.Store.CreateWebhookDelivery(persistCtx, delivery)
	if err != nil {
		_, _ = s.Store.CreateNotification(persistCtx, domain.Notification{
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

// CreateNotification stores an in-app notification.
func (s *Service) CreateNotification(ctx context.Context, title, message, typ string) {
	_, _ = s.Store.CreateNotification(ctx, domain.Notification{Title: title, Message: message, Type: typ})
}
