package modelhistory

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewIDAndLimits(t *testing.T) {
	id, err := NewID("ath_")
	if err != nil || !strings.HasPrefix(id, "ath_") || len(id) != 4+32 {
		t.Fatalf("NewID = %q, %v", id, err)
	}
	if ListLimit(0) != defaultLimit || ListLimit(-1) != defaultLimit || ListLimit(maxListLimit+50) != maxListLimit || ListLimit(7) != 7 {
		t.Fatal("ListLimit bounds are wrong")
	}
}

func TestValidateRecordRejectsBadPrivateData(t *testing.T) {
	valid := Record{
		StudentID:    "stu1",
		TurnID:       "turn1",
		Capability:   "document_assistant",
		RequestJSON:  json.RawMessage(`{"question":"q"}`),
		ResponseJSON: json.RawMessage(`{"answer":"a"}`),
		ReplayJSON:   json.RawMessage(`{"provider":"p"}`),
		ToolCalls: []ToolCallInput{{
			Tool:      "list_documents",
			Arguments: json.RawMessage(`{"api_key":"secret"}`),
			Result:    json.RawMessage(`{"content":"private text"}`),
			Status:    StatusOK,
		}},
	}
	if err := ValidateRecord(valid); err != nil {
		t.Fatalf("ValidateRecord valid: %v", err)
	}
	cases := map[string]Record{
		"no student":     {Capability: "c"},
		"no capability":  {StudentID: "s"},
		"negative seq":   {StudentID: "s", Capability: "c", Sequence: -1},
		"invalid json":   {StudentID: "s", Capability: "c", RequestJSON: json.RawMessage(`{`)},
		"bad tool":       {StudentID: "s", Capability: "c", ToolCalls: []ToolCallInput{{Tool: ""}}},
		"bad tool state": {StudentID: "s", Capability: "c", ToolCalls: []ToolCallInput{{Tool: "t", Status: "maybe"}}},
	}
	for name, record := range cases {
		if err := ValidateRecord(record); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: ValidateRecord = %v, want ErrInvalid", name, err)
		}
	}
	badSnapshot := Snapshot{StudentID: "s", Name: "n", Content: json.RawMessage(`[]`)}
	if err := ValidateSnapshot(badSnapshot); err != nil {
		t.Fatalf("ValidateSnapshot valid: %v", err)
	}
	if err := ValidateSnapshot(Snapshot{StudentID: "s", Name: ""}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ValidateSnapshot empty name = %v, want ErrInvalid", err)
	}
}

func TestPublicProjectionOmitsPrivateData(t *testing.T) {
	now := time.Now().UTC()
	turn := &ModelTurn{
		ID:           "ath_1",
		StudentID:    "stu1",
		TurnID:       "trn_1",
		Capability:   "document_assistant",
		Sequence:     2,
		Provider:     "groq",
		Model:        "test-model",
		RequestJSON:  json.RawMessage(`{"messages":[{"content":"private prompt"}]}`),
		ResponseJSON: json.RawMessage(`{"text":"private answer"}`),
		ReplayJSON:   json.RawMessage(`{"private":"replay"}`),
		CreatedAt:    now,
	}
	calls := []*ToolCall{
		{Ordinal: 0, ToolName: "search", Arguments: json.RawMessage(`{"token":"never-leak"}`), Result: json.RawMessage(`{"content":"document text"}`), Status: StatusOK},
		{Ordinal: 1, ToolName: "internal", Arguments: json.RawMessage(`{"x":"hidden"}`), Result: json.RawMessage(`{}`), Status: StatusOK, Hidden: true},
	}
	public := PublicProjection(turn, calls)
	if public.ID != "ath_1" || public.TurnID != "trn_1" || public.Capability != "document_assistant" || public.Sequence != 2 {
		t.Fatalf("public = %+v", public)
	}
	if len(public.ToolCalls) != 1 || public.ToolCalls[0].Tool != "search" || public.ToolCalls[0].Ordinal != 0 {
		t.Fatalf("public tool calls = %+v, want one non-hidden call", public.ToolCalls)
	}
	encoded, err := PublicJSON(turn, calls)
	if err != nil {
		t.Fatalf("PublicJSON: %v", err)
	}
	text := string(encoded)
	for _, forbidden := range []string{"private prompt", "private answer", "replay", "never-leak", "document text", "test-model", "groq", "hidden"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("public JSON leaked %q: %s", forbidden, text)
		}
	}
}

func TestRedactArgumentsMasksSecretsRecursively(t *testing.T) {
	raw := json.RawMessage(`{"api_key":"abc","nested":{"password":"pw","keep":"ok"},"list":[{"Authorization":"Bearer x"}],"key":"k","safe":3}`)
	redacted := string(RedactArguments(raw))
	for _, secret := range []string{"abc", "pw", "Bearer x", `"k"`} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("redacted arguments leaked %q: %s", secret, redacted)
		}
	}
	if !strings.Contains(redacted, `"safe":3`) || !strings.Contains(redacted, `"keep":"ok"`) {
		t.Fatalf("redacted arguments dropped safe values: %s", redacted)
	}
	if string(RedactArguments(json.RawMessage(`{`))) == "" || string(RedactArguments(nil)) != `{}` {
		t.Fatal("RedactArguments did not handle invalid or empty input")
	}
}
