package imports

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestChecksumAndIDs(t *testing.T) {
	a := Checksum([]byte("abc"))
	b := Checksum([]byte("abc"))
	if len(a) != 64 || a != b || strings.ToUpper(a) == a {
		t.Fatalf("unexpected checksum %q", a)
	}
	id, err := NewID("imp_")
	if err != nil || !strings.HasPrefix(id, "imp_") || len(id) != len("imp_")+32 {
		t.Fatalf("unexpected id %q err=%v", id, err)
	}
}

func TestNormalizeIssuesBlocksAndBounds(t *testing.T) {
	issues, blocked, err := NormalizeIssues([]Issue{
		{Row: 2, Field: " answer ", Code: "bad_row", Message: " missing answer "},
		{Page: 1, Code: "warning", Message: "check page"},
	})
	if err != nil || blocked || len(issues) != 2 {
		t.Fatalf("issues=%+v blocked=%v err=%v", issues, blocked, err)
	}
	if issues[0].Field != "answer" || issues[0].Message != "missing answer" {
		t.Fatalf("not trimmed: %+v", issues[0])
	}
	_, blocked, err = NormalizeIssues([]Issue{{Code: "blocked", Message: "stop", Blocking: true}})
	if err != nil || !blocked {
		t.Fatalf("blocking issue not detected: blocked=%v err=%v", blocked, err)
	}
	if _, _, err := NormalizeIssues([]Issue{{Code: "", Message: "x"}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("blank code err=%v", err)
	}
	if _, _, err := NormalizeIssues([]Issue{{Code: "x", Message: "y", Page: -1}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative page err=%v", err)
	}
	if _, _, err := NormalizeIssues([]Issue{{Code: "x", Message: strings.Repeat("a", 600)}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("long message err=%v", err)
	}
}

func TestPreviewValidationAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	valid := Preview{
		StudentID:   "s1",
		Kind:        KindCourseUpload,
		Checksum:    Checksum([]byte("x")),
		Status:      StatusReady,
		PayloadJSON: `{"a":1}`,
		IssuesJSON:  `[]`,
		CreatedAt:   now,
		ExpiresAt:   now.Add(DefaultPreviewTTL),
	}
	if err := ValidatePreview(valid); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(*Preview)
	}{
		{"no student", func(p *Preview) { p.StudentID = "" }},
		{"no kind", func(p *Preview) { p.Kind = "" }},
		{"bad status", func(p *Preview) { p.Status = StatusCommitted }},
		{"array payload", func(p *Preview) { p.PayloadJSON = `[]` }},
		{"bad issues", func(p *Preview) { p.IssuesJSON = `{}` }},
		{"bad expiry", func(p *Preview) { p.ExpiresAt = now }},
		{"long key", func(p *Preview) { p.IdempotencyKey = strings.Repeat("k", 129) }},
	}
	for _, tc := range cases {
		p := valid
		tc.edit(&p)
		if err := ValidatePreview(p); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: err=%v", tc.name, err)
		}
	}
	if !IsExpired(&valid, now.Add(DefaultPreviewTTL)) || IsExpired(&valid, now) {
		t.Fatal("expiry boundary is wrong")
	}
	if EffectiveStatus(&valid, now.Add(DefaultPreviewTTL)) != "expired" {
		t.Fatal("expired preview not reported")
	}
	valid.Status = StatusCommitted
	if EffectiveStatus(&valid, now.Add(DefaultPreviewTTL*2)) != StatusCommitted {
		t.Fatal("committed preview should not report expired")
	}
}

func TestValidateCoursePayload(t *testing.T) {
	source := []byte("# Week 1\n")
	payload := CourseCommitPayload{
		Document: CourseDocument{ID: "doc1", StudentID: "s1", SHA256: Checksum(source), Status: "extracted"},
		Map:      CourseMap{ID: "map1", StudentID: "s1", DocumentID: "doc1"},
	}
	if err := ValidateCoursePayload(payload, "s1", source); err != nil {
		t.Fatal(err)
	}
	bad := payload
	bad.Map.StudentID = "s2"
	if err := ValidateCoursePayload(bad, "s1", source); !errors.Is(err, ErrInvalid) {
		t.Fatalf("foreign map err=%v", err)
	}
	bad = payload
	bad.Document.SHA256 = Checksum([]byte("other"))
	if err := ValidateCoursePayload(bad, "s1", source); !errors.Is(err, ErrInvalid) {
		t.Fatalf("checksum err=%v", err)
	}
	library := payload
	library.Document.Status = "imported"
	if err := ValidateCoursePayload(library, "s1", source); !errors.Is(err, ErrInvalid) {
		t.Fatalf("library source err=%v", err)
	}
	if err := ValidateCoursePayload(library, "s1", nil); err != nil {
		t.Fatalf("library without source err=%v", err)
	}
}

func TestCommitResultJSONRoundTrip(t *testing.T) {
	result := CourseCommitResult{
		PreviewID: "imp_1",
		Document:  CourseDocument{ID: "doc1", StudentID: "s1", Filename: "a.md"},
		Map:       CourseMap{ID: "map1", StudentID: "s1", DocumentID: "doc1"},
		Topics:    []CourseTopic{{ID: "t1", MapID: "map1", Name: "Limits"}},
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var back CourseCommitResult
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.PreviewID != result.PreviewID || len(back.Topics) != 1 || back.Topics[0].Name != "Limits" {
		t.Fatalf("round trip mismatch: %+v", back)
	}
}

func TestValidateIdempotencyKey(t *testing.T) {
	if _, err := ValidateIdempotencyKey("   "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("blank key err=%v", err)
	}
	if _, err := ValidateIdempotencyKey("line\nbreak"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("newline key err=%v", err)
	}
	got, err := ValidateIdempotencyKey("  key-1  ")
	if err != nil || got != "key-1" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}
