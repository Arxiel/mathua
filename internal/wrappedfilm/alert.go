package wrappedfilm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AlertNotifier posts operational alerts to a generic JSON webhook. The payload
// includes both "text" (Slack-style) and "content" (Discord-style) keys so a
// single webhook URL works with common chat or incident endpoints.
type AlertNotifier struct {
	WebhookURL string
	Client     *http.Client
}

// NewAlertNotifier returns nil when the webhook URL is empty, which keeps
// alerting dark unless MATHUA_ALERT_WEBHOOK_URL is configured.
func NewAlertNotifier(webhookURL string) *AlertNotifier {
	webhookURL = strings.TrimSpace(webhookURL)
	if webhookURL == "" {
		return nil
	}
	return &AlertNotifier{
		WebhookURL: webhookURL,
		Client:     &http.Client{Timeout: 5 * time.Second},
	}
}

// Notify sends one alert. Failures are returned to the caller so the worker
// can log them without changing the job's retry state.
func (n *AlertNotifier) Notify(ctx context.Context, title, message string) error {
	if n == nil || strings.TrimSpace(n.WebhookURL) == "" {
		return nil
	}
	text := strings.TrimSpace(title)
	if message = strings.TrimSpace(message); message != "" {
		if text != "" {
			text += ": "
		}
		text += message
	}
	if text == "" {
		return nil
	}
	body, err := json.Marshal(map[string]string{"text": text, "content": text})
	if err != nil {
		return fmt.Errorf("wrappedfilm alert marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("wrappedfilm alert request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "mathua-wrapped-worker/1")
	client := n.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("wrappedfilm alert send: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("wrappedfilm alert webhook returned %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return nil
}
