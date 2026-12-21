package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Webhook sends JSON events to an external HTTP endpoint.
type Webhook struct {
	URL    string
	Secret string
	Client *http.Client
}

// Send posts a signed payload to the configured webhook URL.
func (w *Webhook) Send(ctx context.Context, event string, payload any) error {
	if w.URL == "" {
		return nil
	}
	body, err := json.Marshal(map[string]any{"event": event, "payload": payload, "sent_at": time.Now().UTC()})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if w.Secret != "" {
		req.Header.Set("X-Webhook-Secret", w.Secret)
	}
	client := w.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %s", resp.Status)
	}
	return nil
}
