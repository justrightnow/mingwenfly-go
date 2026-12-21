package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Webhook sends JSON events to an external HTTP endpoint.
type Webhook struct {
	URL    string
	Secret string
	Client *http.Client
}

// DeliveryResult captures the outcome of a single HTTP delivery attempt.
type DeliveryResult struct {
	Body         string
	StatusCode   int
	ResponseBody string
	DurationMS   int64
}

// Send posts a signed payload to the configured webhook URL.
func (w *Webhook) Send(ctx context.Context, event string, payload any) error {
	_, err := w.SendWithResult(ctx, event, payload)
	return err
}

// SendWithResult posts a signed payload and returns delivery details.
func (w *Webhook) SendWithResult(ctx context.Context, event string, payload any) (DeliveryResult, error) {
	if w.URL == "" {
		return DeliveryResult{}, nil
	}
	body, err := json.Marshal(map[string]any{"event": event, "payload": payload, "sent_at": time.Now().UTC()})
	if err != nil {
		return DeliveryResult{}, err
	}
	return w.SendRaw(ctx, body)
}

// SendRaw posts an already-serialized JSON body to the configured webhook URL.
func (w *Webhook) SendRaw(ctx context.Context, body []byte) (DeliveryResult, error) {
	if w.URL == "" {
		return DeliveryResult{}, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return DeliveryResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if w.Secret != "" {
		req.Header.Set("X-Webhook-Secret", w.Secret)
	}
	client := w.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	start := time.Now()
	resp, err := client.Do(req)
	result := DeliveryResult{Body: string(body), DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	result.StatusCode = resp.StatusCode
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	result.ResponseBody = string(raw)
	if resp.StatusCode >= 300 {
		return result, fmt.Errorf("webhook returned %s", resp.Status)
	}
	return result, nil
}
