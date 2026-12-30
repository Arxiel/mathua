package exports

import (
	"strings"
	"testing"
	"time"
)

func TestKindFormatAndPublicProjection(t *testing.T) {
	if _, _, err := ValidateKindFormat("", ""); err == nil {
		t.Fatal("empty kind accepted")
	}
	kind, format, err := ValidateKindFormat(KindStudyReport, "")
	if err != nil || kind != KindStudyReport || format != FormatJSON {
		t.Fatalf("defaults = %q %q %v", kind, format, err)
	}
	kind, format, err = ValidateKindFormat(KindTranscriptCSV, "")
	if err != nil || kind != KindTranscriptCSV || format != FormatCSV {
		t.Fatalf("transcript defaults = %q %q %v", kind, format, err)
	}
	if _, _, err := ValidateKindFormat("bogus", ""); err == nil {
		t.Fatal("bogus kind accepted")
	}
	exp := Export{
		ID: "exp_1", StudentID: "secret-owner", Kind: KindStudyReport, Format: FormatJSON,
		Status: StatusReady, Filename: "mathua-study-report.json", ContentType: "application/json",
		Payload: []byte(`{"secret":"private model history"}`), CreatedAt: time.Now().UTC(),
	}
	pub := Public(&exp)
	if pub.ID != exp.ID || pub.Status != StatusReady {
		t.Fatalf("public projection = %+v", pub)
	}
	if strings.Contains(pub.Filename, "secret") {
		t.Fatalf("unexpected filename: %+v", pub)
	}
	rows := []TranscriptRow{{Course: "Calculus", Status: "in_progress", Grade: "B", Mastered: 2, Total: 4, Pct: 0.5}}
	csv := string(RenderTranscriptCSV(rows))
	if !strings.Contains(csv, "course,grade,total,mastered,pct,days_remaining,status") || !strings.Contains(csv, "Calculus,B,4,2,50,0,in_progress") {
		t.Fatalf("csv = %q", csv)
	}
	if !Expired(&Export{Status: StatusReady, ExpiresAt: time.Now().Add(-time.Minute)}, time.Now()) {
		t.Fatal("expired export not detected")
	}
}
