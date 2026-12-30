package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/audit"
	"github.com/chuma-beep/mathua/internal/exports"
	"github.com/chuma-beep/mathua/internal/pages"
	"github.com/chuma-beep/mathua/internal/storage"
)

func TestMemoryAPIOptInLifecycle(t *testing.T) {
	t.Setenv("FRONTEND_URL", "")
	mux, repo, _, _ := newIntegrationTestServer(t)
	alice, _ := freeGuest(t, mux)

	rec := integrationRequest(t, mux, http.MethodGet, "/api/memory", alice, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/memory = %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		Enabled  bool             `json:"enabled"`
		Memories []map[string]any `json:"memories"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Enabled || len(state.Memories) != 0 {
		t.Fatalf("fresh memory state = %+v", state)
	}

	// Adding memory before opt-in is refused.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory", alice, `{"kind":"goal","key":"focus","content":"Learn calculus"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST memory before opt-in = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodPut, "/api/memory/preferences", alice, `{"enabled":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("enable memory = %d %s", rec.Code, rec.Body.String())
	}

	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory", alice, `{"kind":"goal","key":"focus","content":"Learn calculus"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create memory = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Memory  struct{ ID, Kind, Key, Content string } `json:"memory"`
		Created bool                                    `json:"created"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.Created || created.Memory.ID == "" || created.Memory.Content != "Learn calculus" {
		t.Fatalf("created memory = %+v", created)
	}
	memoryID := created.Memory.ID

	// Same kind and key updates rather than duplicating.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory", alice, `{"kind":"goal","key":"focus","content":"Learn linear algebra"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created":false`) || !strings.Contains(rec.Body.String(), "linear algebra") {
		t.Fatalf("update memory = %d %s", rec.Code, rec.Body.String())
	}
	// Credentials and answer keys are never accepted.
	for _, bad := range []string{`{"kind":"note","content":"my password = hunter2"}`, `{"kind":"note","content":"the expected answer is 42"}`, `{"kind":"bogus","content":"x"}`} {
		rec = integrationRequest(t, mux, http.MethodPost, "/api/memory", alice, bad)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST bad memory %s = %d %s", bad, rec.Code, rec.Body.String())
		}
	}

	// Duplicate contents consolidate deterministically.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory", alice, `{"kind":"note","content":"Use visual diagrams"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("note 1 = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory", alice, `{"kind":"note","content":"use   visual diagrams"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("note 2 = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory/consolidate", alice, `{}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"forgotten_ids":["mem_`) {
		t.Fatalf("consolidate = %d %s", rec.Code, rec.Body.String())
	}
	// Second consolidation is a no-op.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/memory/consolidate", alice, `{}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"forgotten_ids":[]`) {
		t.Fatalf("second consolidate = %d %s", rec.Code, rec.Body.String())
	}

	// Cross-owner access is a 404.
	bob, _ := freeGuest(t, mux)
	rec = integrationRequest(t, mux, http.MethodGet, "/api/memory/"+memoryID, bob, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner memory = %d %s", rec.Code, rec.Body.String())
	}

	// Context is refused when memory is off or no provider is eligible.
	rec = integrationRequest(t, mux, http.MethodGet, "/api/memory/context", alice, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("context without provider = %d %s", rec.Code, rec.Body.String())
	}

	// Forget hides content while preserving audit revisions.
	rec = integrationRequest(t, mux, http.MethodDelete, "/api/memory/"+memoryID, alice, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("forget memory = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodGet, "/api/memory/"+memoryID, alice, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("forgotten memory detail = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodGet, "/api/memory", alice, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "linear algebra") {
		t.Fatalf("forgotten memory list = %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := repo.(*storage.SQLiteStore); !ok {
		t.Fatal("expected SQLite store")
	}
}

func TestLearningPagesSandboxAndOwnership(t *testing.T) {
	t.Setenv("FRONTEND_URL", "")
	mux, repo, _, _ := newIntegrationTestServer(t)
	alice, _ := freeGuest(t, mux)

	html := `<h1>Derivative explorer</h1><script>document.body.dataset.ready="1";</script>`
	body := `{"title":"Derivative explorer","description":"Interactive slope demo","html":` + featureJSONString(html) + `,"idempotency_key":"page-demo"}`
	rec := integrationRequest(t, mux, http.MethodPost, "/api/pages", alice, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create page = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Page struct {
			ID      string `json:"id"`
			Version int    `json:"version"`
			HTML    string `json:"html"`
		} `json:"page"`
		Created bool `json:"created"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.Created || created.Page.ID == "" || created.Page.Version != 1 || created.Page.HTML != html {
		t.Fatalf("created page = %+v", created)
	}
	pageID := created.Page.ID

	// Same key and content replays the existing page.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/pages", alice, body)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created":false`) {
		t.Fatalf("replay page = %d %s", rec.Code, rec.Body.String())
	}
	// Same key with different content conflicts.
	conflict := strings.Replace(body, "Derivative explorer", "Different title", 1)
	rec = integrationRequest(t, mux, http.MethodPost, "/api/pages", alice, conflict)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflict page = %d %s", rec.Code, rec.Body.String())
	}
	// Unsafe HTML is rejected.
	for _, bad := range []string{
		`<script src="https://evil.example/x.js"></script>`,
		`<script>fetch("https://evil.example")</script>`,
		`<a target="_top" href="#">redirect</a>`,
		`<form action="/steal"></form>`,
	} {
		req := `{"title":"Bad","html":` + featureJSONString(bad) + `}`
		rec = integrationRequest(t, mux, http.MethodPost, "/api/pages", alice, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unsafe page %q = %d %s", bad, rec.Code, rec.Body.String())
		}
	}

	// List omits HTML.
	rec = integrationRequest(t, mux, http.MethodGet, "/api/pages", alice, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"html"`) {
		t.Fatalf("page list = %d %s", rec.Code, rec.Body.String())
	}
	// View renders sandboxed iframe with strict headers.
	rec = integrationRequest(t, mux, http.MethodGet, "/api/pages/"+pageID+"/view", alice, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("page view = %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("view content type = %q", ct)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != pages.OuterCSP {
		t.Fatalf("view CSP = %q", csp)
	}
	if rr := rec.Header().Get("Referrer-Policy"); rr != "no-referrer" {
		t.Fatalf("referrer policy = %q", rr)
	}
	view := rec.Body.String()
	if !strings.Contains(view, `sandbox="allow-scripts"`) || strings.Contains(view, "allow-same-origin") || !strings.Contains(view, "srcdoc=") {
		t.Fatalf("view missing sandbox contract: %s", view)
	}

	// Update increments version.
	rec = integrationRequest(t, mux, http.MethodPatch, "/api/pages/"+pageID, alice, `{"title":"Updated","html":"<p>v2</p>"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":2`) {
		t.Fatalf("update page = %d %s", rec.Code, rec.Body.String())
	}
	// Cross-owner access is a 404.
	bob, _ := freeGuest(t, mux)
	rec = integrationRequest(t, mux, http.MethodGet, "/api/pages/"+pageID, bob, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner page = %d %s", rec.Code, rec.Body.String())
	}
	// Delete removes the page.
	rec = integrationRequest(t, mux, http.MethodDelete, "/api/pages/"+pageID, alice, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete page = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodGet, "/api/pages/"+pageID, alice, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted page = %d %s", rec.Code, rec.Body.String())
	}

	sqlite, ok := repo.(*storage.SQLiteStore)
	if !ok {
		t.Fatal("expected SQLite store")
	}
	if page, err := sqlite.Pages().GetPage(context.Background(), "", pageID); err == nil && page != nil {
		t.Fatal("expected deleted page lookup to return nil")
	}
}

func TestExportsPlusGateWorkerAndExpiry(t *testing.T) {
	t.Setenv("FRONTEND_URL", "")
	mux, repo, _, srv := newIntegrationTestServer(t)
	alice, aliceID := freeGuest(t, mux)

	// Raw privacy export is free and contains no credentials or private history.
	rec := integrationRequest(t, mux, http.MethodGet, "/api/me/export", alice, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("raw privacy export = %d %s", rec.Code, rec.Body.String())
	}
	for _, forbidden := range []string{"password_hash", "model_history", "ai_model_turns", "expected_answer", "answer_key"} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Fatalf("raw export leaked %q", forbidden)
		}
	}
	// Formatted export creation is Plus only.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/exports", alice, `{"kind":"study_report"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("free formatted export = %d %s", rec.Code, rec.Body.String())
	}
	grantPlus(t, repo, aliceID)

	rec = integrationRequest(t, mux, http.MethodPost, "/api/exports", alice, `{"kind":"study_report","idempotency_key":"report-1"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create export = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Export struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			Status string `json:"status"`
		} `json:"export"`
		Created bool `json:"created"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.Created || created.Export.ID == "" || created.Export.Status != exports.StatusQueued || created.Export.Kind != exports.KindStudyReport {
		t.Fatalf("created export = %+v", created)
	}
	exportID := created.Export.ID

	// Idempotent replay returns the same export; a different kind conflicts.
	rec = integrationRequest(t, mux, http.MethodPost, "/api/exports", alice, `{"kind":"study_report","idempotency_key":"report-1"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created":false`) || !strings.Contains(rec.Body.String(), exportID) {
		t.Fatalf("replay export = %d %s", rec.Code, rec.Body.String())
	}
	rec = integrationRequest(t, mux, http.MethodPost, "/api/exports", alice, `{"kind":"transcript_csv","idempotency_key":"report-1"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflicting export = %d %s", rec.Code, rec.Body.String())
	}

	// Download before the worker runs is a conflict.
	rec = integrationRequest(t, mux, http.MethodGet, "/api/exports/"+exportID+"/download", alice, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("queued download = %d %s", rec.Code, rec.Body.String())
	}

	// Run the claimed worker job and download the ready report.
	sqlite, ok := repo.(*storage.SQLiteStore)
	if !ok {
		t.Fatal("expected SQLite store")
	}
	job, err := sqlite.Jobs().Claim(context.Background(), "test-worker", time.Now().UTC().Add(time.Minute), time.Minute)
	if err != nil {
		t.Fatalf("claim export job: %v", err)
	}
	if job == nil || job.Kind != exports.JobKind {
		t.Fatalf("claimed job = %+v", job)
	}
	handler := srv.JobHandlers()[exports.JobKind]
	if handler == nil {
		t.Fatal("export worker handler missing")
	}
	if err := handler(context.Background(), *job); err != nil {
		t.Fatalf("export job: %v", err)
	}
	rec = integrationRequest(t, mux, http.MethodGet, "/api/exports/"+exportID+"/download", alice, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("download export = %d %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment;") {
		t.Fatalf("download disposition = %q", cd)
	}
	if strings.Contains(rec.Body.String(), "expected_answer") {
		t.Fatal("formatted export leaked answer field")
	}

	// Cross-owner reads and downloads are 404 for another entitled learner.
	bob, bobID := freeGuest(t, mux)
	grantPlus(t, repo, bobID)
	rec = integrationRequest(t, mux, http.MethodGet, "/api/exports/"+exportID, bob, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner export = %d %s", rec.Code, rec.Body.String())
	}

	// An expired ready export is gone with 410.
	expired, _, err := sqlite.DataExports().CreateExport(context.Background(), exports.Export{StudentID: aliceID, Kind: exports.KindTranscriptCSV, Format: exports.FormatCSV}, time.Now().UTC())
	if err != nil {
		t.Fatalf("create expired export: %v", err)
	}
	now := time.Now().UTC()
	if _, err := sqlite.DataExports().MarkExportReady(context.Background(), aliceID, expired.ID, []byte("course\n"), "transcript.csv", "text/csv", now.Add(-time.Hour), now); err != nil {
		t.Fatalf("mark expired export: %v", err)
	}
	rec = integrationRequest(t, mux, http.MethodGet, "/api/exports/"+expired.ID+"/download", alice, "")
	if rec.Code != http.StatusGone {
		t.Fatalf("expired download = %d %s", rec.Code, rec.Body.String())
	}

	// Audit events include export actions without payload contents.
	events, err := sqlite.AuditEvents().List(context.Background(), aliceID, 50)
	if err != nil {
		t.Fatal(err)
	}
	foundAudit := false
	for _, e := range events {
		if e.Action == auditActionExport {
			foundAudit = true
		}
	}
	if !foundAudit {
		t.Fatal("expected data.export audit event")
	}
}

const auditActionExport = "data.export"

func featureJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

var _ = audit.Event{}
