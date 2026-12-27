package wrappedfilm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAlertNotifierPostsSlackAndDiscordCompatiblePayload(t *testing.T) {
	var got map[string]string
	var method, contentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		contentType = r.Header.Get("Content-Type")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	n := NewAlertNotifier(srv.URL)
	if err := n.Notify(context.Background(), "Wrapped film render failed", "job=abc attempts=1/3"); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if method != http.MethodPost || contentType != "application/json" {
		t.Fatalf("request method=%q content-type=%q", method, contentType)
	}
	want := "Wrapped film render failed: job=abc attempts=1/3"
	if got["text"] != want || got["content"] != want {
		t.Fatalf("payload = %+v, want text/content %q", got, want)
	}
}

func TestAlertNotifierReportsWebhookError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()
	err := NewAlertNotifier(srv.URL).Notify(context.Background(), "title", "message")
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected webhook status error, got %v", err)
	}
}

func TestNewAlertNotifierDisabledWhenUnset(t *testing.T) {
	if NewAlertNotifier("  ") != nil {
		t.Fatal("empty webhook URL must keep alerting disabled")
	}
	if err := (*AlertNotifier)(nil).Notify(context.Background(), "title", "message"); err != nil {
		t.Fatalf("nil notifier Notify: %v", err)
	}
}
