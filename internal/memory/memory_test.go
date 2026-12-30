package memory

import (
	"strings"
	"testing"
)

func TestNewIDAndValidation(t *testing.T) {
	if id := NewID(); !strings.HasPrefix(id, "mem_") || len(id) < 8 {
		t.Fatalf("bad id %q", id)
	}
	kind, key, content, sensitivity, err := ValidateMemory("goal", " exam ", "  Pass analysis 1  ", "")
	if err != nil {
		t.Fatal(err)
	}
	if kind != KindGoal || key != "exam" || content != "Pass analysis 1" || sensitivity != SensitivityNormal {
		t.Fatalf("unexpected normalized memory: %q %q %q %q", kind, key, content, sensitivity)
	}
	for _, bad := range []struct{ kind, key, content, sensitivity string }{
		{"", "", "hello", ""},
		{"unknown", "", "hello", ""},
		{"note", strings.Repeat("k", MaxKeyRunes+1), "hello", ""},
		{"note", "", "", ""},
		{"note", "", strings.Repeat("x", MaxContentRunes+1), ""},
		{"note", "", "my api_key = sk-1234567890", ""},
		{"note", "", "expected answer: 42", ""},
		{"note", "", "line\x00break", ""},
		{"note", "", "hello", "secret"},
	} {
		if _, _, _, _, err := ValidateMemory(bad.kind, bad.key, bad.content, bad.sensitivity); err == nil {
			t.Fatalf("accepted bad memory %+v", bad)
		}
	}
	if !ContainsSecret("Bearer abcdefgh1234") || !ContainsAnswerKey("Answer Key: yes") {
		t.Fatal("secret and answer key detection missed")
	}
}

func TestDuplicateIDsDeterministic(t *testing.T) {
	memories := []*Memory{
		{ID: "a", Kind: "goal", Content: "Learn  integration"},
		{ID: "b", Kind: "goal", Content: "learn integration"},
		{ID: "c", Kind: "note", Content: "learn integration"},
		{ID: "d", Kind: "note", Content: "other"},
		{ID: "e", Kind: "goal", Content: "learn integration", Forgotten: true},
	}
	drop := DuplicateIDs(memories)
	if len(drop) != 1 || drop["b"] != "a" {
		t.Fatalf("unexpected duplicates: %+v", drop)
	}
	if NormalizeReason(strings.Repeat("r", MaxReasonRunes+10)) == "" {
		t.Fatal("empty normalized reason")
	}
}
