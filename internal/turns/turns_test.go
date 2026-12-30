package turns

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDigestAndTurnID(t *testing.T) {
	first := Digest([]byte("hello"))
	second := Digest([]byte("hello"))
	if first != second || len(first) != 64 {
		t.Fatalf("Digest = %q and %q, want equal 64-character hex strings", first, second)
	}
	if Digest([]byte("other")) == first {
		t.Fatal("Digest did not depend on input")
	}
	id, err := NewTurnID()
	if err != nil {
		t.Fatalf("NewTurnID: %v", err)
	}
	if !strings.HasPrefix(id, turnIDPrefix) || len(id) != len(turnIDPrefix)+32 {
		t.Fatalf("NewTurnID = %q, want prefix %q plus 32 hex characters", id, turnIDPrefix)
	}
	other, err := NewTurnID()
	if err != nil {
		t.Fatalf("second NewTurnID: %v", err)
	}
	if other == id {
		t.Fatalf("NewTurnID repeated %q", id)
	}
}

func TestStatusAndEventKinds(t *testing.T) {
	for _, status := range []string{StatusQueued, StatusRunning, StatusCompleted, StatusFailed, StatusCancelled, StatusLost} {
		if !ValidStatus(status) {
			t.Errorf("ValidStatus(%q) = false", status)
		}
	}
	if ValidStatus("unknown") {
		t.Fatal("ValidStatus accepted unknown status")
	}
	for _, status := range []string{StatusCompleted, StatusFailed, StatusCancelled, StatusLost} {
		if !TerminalStatus(status) {
			t.Errorf("TerminalStatus(%q) = false", status)
		}
	}
	for _, status := range []string{StatusQueued, StatusRunning} {
		if TerminalStatus(status) {
			t.Errorf("TerminalStatus(%q) = true", status)
		}
	}
	for _, kind := range []string{EventStarted, EventThinking, EventContent, EventToolCall, EventToolResult, EventSources, EventResult, EventError, EventTurnFinished, EventUserReply} {
		if !ValidEventKind(kind) {
			t.Errorf("ValidEventKind(%q) = false", kind)
		}
	}
	if ValidEventKind("private_debug") {
		t.Fatal("ValidEventKind accepted private_debug")
	}
}

func TestNormalizeEvent(t *testing.T) {
	payload, err := NormalizeEvent(EventResult, nil)
	if err != nil {
		t.Fatalf("NormalizeEvent nil payload: %v", err)
	}
	var object map[string]any
	if err := json.Unmarshal(payload, &object); err != nil || object == nil {
		t.Fatalf("NormalizeEvent nil = %s, want JSON object (err %v)", payload, err)
	}
	if _, err := NormalizeEvent(EventContent, []byte(`{"text":"hi"}`)); err != nil {
		t.Fatalf("NormalizeEvent content: %v", err)
	}
	if _, err := NormalizeEvent("private_debug", []byte(`{}`)); err == nil {
		t.Fatal("NormalizeEvent accepted disallowed kind")
	}
	if _, err := NormalizeEvent(EventContent, []byte(`not-json`)); err == nil {
		t.Fatal("NormalizeEvent accepted invalid JSON")
	}
	if _, err := NormalizeEvent(EventContent, []byte(`[]`)); err == nil {
		t.Fatal("NormalizeEvent accepted non-object JSON")
	}
}

func TestCleanErrorAndLimits(t *testing.T) {
	cleaned := CleanError("  bad\x00\tthing\n happened  ")
	if strings.ContainsAny(cleaned, "\x00\t\n") || strings.Contains(cleaned, "  ") {
		t.Fatalf("CleanError = %q, still contains control characters or repeated spaces", cleaned)
	}
	if got := CleanError(strings.Repeat("x", maxErrorLen+50)); len(got) > maxErrorLen {
		t.Fatalf("CleanError length = %d, want <= %d", len(got), maxErrorLen)
	}
	if got := ListLimit(0); got != defaultListLimit {
		t.Fatalf("ListLimit(0) = %d, want %d", got, defaultListLimit)
	}
	if got := ListLimit(maxListLimit + 100); got != maxListLimit {
		t.Fatalf("ListLimit(max+) = %d, want %d", got, maxListLimit)
	}
	if got := EventListLimit(0); got != defaultEventLimit {
		t.Fatalf("EventListLimit(0) = %d, want %d", got, defaultEventLimit)
	}
	if got := EventListLimit(maxEventLimit + 100); got != maxEventLimit {
		t.Fatalf("EventListLimit(max+) = %d, want %d", got, maxEventLimit)
	}
}

func TestValidateCreateRejectsBadRequests(t *testing.T) {
	valid := CreateRequest{
		StudentID:      "stu_1",
		WorkspaceID:    "ws_1",
		Capability:     "document_assistant",
		IdempotencyKey: "sub_1",
		RequestJSON:    []byte(`{"question":"hi"}`),
	}
	if err := ValidateCreate(valid); err != nil {
		t.Fatalf("ValidateCreate valid: %v", err)
	}
	cases := []struct {
		name string
		req  CreateRequest
	}{
		{name: "missing student", req: CreateRequest{Capability: valid.Capability, RequestJSON: valid.RequestJSON}},
		{name: "missing capability", req: CreateRequest{StudentID: valid.StudentID, RequestJSON: valid.RequestJSON}},
		{name: "missing body", req: CreateRequest{StudentID: valid.StudentID, Capability: valid.Capability}},
		{name: "invalid body", req: CreateRequest{StudentID: valid.StudentID, Capability: valid.Capability, RequestJSON: []byte(`not-json`)}},
		{name: "space in idempotency key", req: CreateRequest{StudentID: valid.StudentID, Capability: valid.Capability, IdempotencyKey: "sub 1", RequestJSON: valid.RequestJSON}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateCreate(tc.req); err == nil {
				t.Fatal("ValidateCreate accepted invalid request")
			}
		})
	}
}
