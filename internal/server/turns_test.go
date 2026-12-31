package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chuma-beep/mathua/internal/ai"
	"github.com/chuma-beep/mathua/internal/audit"
	"github.com/chuma-beep/mathua/internal/auth"
	"github.com/chuma-beep/mathua/internal/blobs"
	"github.com/chuma-beep/mathua/internal/concepts"
	"github.com/chuma-beep/mathua/internal/documents"
	"github.com/chuma-beep/mathua/internal/engine"
	"github.com/chuma-beep/mathua/internal/extractions"
	"github.com/chuma-beep/mathua/internal/generator"
	"github.com/chuma-beep/mathua/internal/integrations"
	"github.com/chuma-beep/mathua/internal/modelhistory"
	"github.com/chuma-beep/mathua/internal/playbooks"
	"github.com/chuma-beep/mathua/internal/storage"
	"github.com/chuma-beep/mathua/internal/turns"
)

func turnsTestServer(t *testing.T, providers ...ai.Provider) (*Server, *http.ServeMux, *storage.SQLiteStore) {
	t.Helper()
	dag, err := concepts.Build([]concepts.Concept{{
		ID:            "a",
		Label:         "A",
		Domain:        "d",
		GradingType:   "numeric",
		Prerequisites: []string{},
		MasteryThreshold: concepts.MasteryThreshold{
			Streak:         3,
			AvgTimeSeconds: 60,
		},
	}})
	if err != nil {
		t.Fatalf("concepts.Build: %v", err)
	}
	store, err := storage.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	reg := generator.NewRegistry()
	reg.Register("a", &testGen{})
	blobStore, err := blobs.NewLocalStore(t.TempDir(), blobs.Limits{MaxSize: 1 << 20})
	if err != nil {
		t.Fatalf("NewLocalStore: %v", err)
	}
	documentService, err := documents.NewService(blobStore, store.Documents(), documents.Limits{})
	if err != nil {
		t.Fatalf("documents.NewService: %v", err)
	}
	extractionService, err := extractions.NewService(documentService, store.Extractions())
	if err != nil {
		t.Fatalf("extractions.NewService: %v", err)
	}
	recorder, err := audit.NewRecorder(store.AuditEvents())
	if err != nil {
		t.Fatalf("audit.NewRecorder: %v", err)
	}
	opts := []Option{
		WithDocuments(documentService),
		WithExtractions(extractionService),
		WithAudit(recorder),
		WithTurns(store.Turns()),
	}
	if len(providers) > 0 {
		aiReg, err := ai.NewRegistry(providers, ai.Options{AllowDev: true})
		if err != nil {
			t.Fatalf("ai.NewRegistry: %v", err)
		}
		opts = append(opts, WithAI(ai.NewChain(aiReg), ai.NewQuota(ai.NewMemUsageStore(), 20, 0), AILimits{}))
	}
	s := New(engine.New(store, dag, reg, nil, nil), store, auth.New(store), opts...)
	mux := http.NewServeMux()
	s.Register(mux)
	return s, mux, store
}

func aiTurnsRequest(t *testing.T, mux *http.ServeMux, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func guestToken(t *testing.T, mux *http.ServeMux) (string, string) {
	t.Helper()
	rec := postGuest(t, mux, "{}", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("postGuest status = %d, body %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Token     string `json:"token"`
		StudentID string `json:"student_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode guest: %v", err)
	}
	if out.Token == "" || out.StudentID == "" {
		t.Fatalf("guest response = %+v", out)
	}
	return out.Token, out.StudentID
}

func decodeTurnEnvelope(t *testing.T, rec *httptest.ResponseRecorder) (turns.Turn, bool) {
	t.Helper()
	var out struct {
		Turn    turns.Turn `json:"turn"`
		Created bool       `json:"created"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode turn envelope: %v; body %s", err, rec.Body.String())
	}
	return out.Turn, out.Created
}

func decodeEventsEnvelope(t *testing.T, rec *httptest.ResponseRecorder) []turns.Event {
	t.Helper()
	var out struct {
		Events []turns.Event `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode events envelope: %v; body %s", err, rec.Body.String())
	}
	return out.Events
}

func TestAITurnsCreateRunAndReplay(t *testing.T) {
	s, mux, store := turnsTestServer(t, &ai.Stub{IDValue: "groq", Pol: prodPolicy(), Reply: "Week one covers derivatives."})
	token, _ := agentGuest(t, mux, store)
	if len(s.TurnHandlers()) == 0 {
		t.Fatal("TurnHandlers is empty for an enabled document assistant")
	}
	body := `{"capability":"document_assistant","idempotency_key":"turn-key-1","request":{"question":"What is on week one?"}}`
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body.String())
	}
	created, isCreated := decodeTurnEnvelope(t, rec)
	if !isCreated || created.Status != turns.StatusQueued || !strings.HasPrefix(created.ID, "trn_") {
		t.Fatalf("created turn = %+v created=%v", created, isCreated)
	}

	rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("replay status = %d, body %s", rec.Code, rec.Body.String())
	}
	replayed, isCreated := decodeTurnEnvelope(t, rec)
	if isCreated || replayed.ID != created.ID {
		t.Fatalf("replayed turn = %+v created=%v, want existing %q", replayed, isCreated, created.ID)
	}

	conflicting := `{"capability":"document_assistant","idempotency_key":"turn-key-1","request":{"question":"Different?"}}`
	rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, conflicting)
	if rec.Code != http.StatusConflict {
		t.Fatalf("conflicting replay status = %d, body %s", rec.Code, rec.Body.String())
	}

	worker, err := turns.NewWorker(store.Turns(), turns.WorkerOptions{
		WorkerID: "test-turn-worker",
		Handlers: s.TurnHandlers(),
	})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	ran, err := worker.RunOnce(context.Background())
	if err != nil || !ran {
		t.Fatalf("worker.RunOnce = %v, %v; want true, nil", ran, err)
	}

	rec = aiTurnsRequest(t, mux, http.MethodGet, "/api/ai/turns/"+created.ID, token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status fetch = %d, body %s", rec.Code, rec.Body.String())
	}
	finished, _ := decodeTurnEnvelope(t, rec)
	if finished.Status != turns.StatusCompleted || finished.Attempts != 1 {
		t.Fatalf("finished turn = %+v", finished)
	}

	rec = aiTurnsRequest(t, mux, http.MethodGet, "/api/ai/turns/"+created.ID+"/events", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("events fetch = %d, body %s", rec.Code, rec.Body.String())
	}
	events := decodeEventsEnvelope(t, rec)
	if len(events) != 4 || events[0].Kind != turns.EventStarted || events[1].Kind != turns.EventThinking || events[2].Kind != turns.EventResult || events[3].Kind != turns.EventTurnFinished {
		t.Fatalf("events = %+v", events)
	}
	if !strings.Contains(string(events[2].Payload), "I could not find that in your documents") {
		t.Fatalf("result payload = %s", events[2].Payload)
	}

	rec = aiTurnsRequest(t, mux, http.MethodGet, "/api/ai/turns/"+created.ID+"/events?after=1", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("cursor events fetch = %d, body %s", rec.Code, rec.Body.String())
	}
	if got := decodeEventsEnvelope(t, rec); len(got) != 3 || got[0].Seq != 2 {
		t.Fatalf("events after cursor = %+v", got)
	}

	rec = aiTurnsRequest(t, mux, http.MethodGet, "/api/ai/turns", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list fetch = %d, body %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Turns []turns.Turn `json:"turns"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Turns) != 1 || list.Turns[0].ID != created.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}

	otherToken, _ := guestToken(t, mux)
	if rec := aiTurnsRequest(t, mux, http.MethodGet, "/api/ai/turns/"+created.ID, otherToken, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner fetch = %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestAITurnsReplyAndCancel(t *testing.T) {
	_, mux, store := turnsTestServer(t)
	token, studentID := agentGuest(t, mux, store)
	ctx := context.Background()
	now := time.Now().UTC().Add(time.Minute)
	ts := store.Turns()

	turn, _, err := ts.CreateTurn(ctx, turns.CreateRequest{
		StudentID:      studentID,
		Capability:     "document_assistant",
		IdempotencyKey: "reply-1",
		RequestJSON:    []byte(`{"question":"first"}`),
	}, now)
	if err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}
	if _, err := ts.ClaimTurn(ctx, "manual-worker", now, time.Minute); err != nil {
		t.Fatalf("ClaimTurn: %v", err)
	}
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns/"+turn.ID+"/reply", token, `{"text":"more detail"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("reply status = %d, body %s", rec.Code, rec.Body.String())
	}
	var reply struct {
		Event turns.Event `json:"event"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || reply.Event.Kind != turns.EventUserReply || reply.Event.Seq != 1 {
		t.Fatalf("reply event = %+v, err %v", reply.Event, err)
	}

	rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns/"+turn.ID+"/cancel", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel running status = %d, body %s", rec.Code, rec.Body.String())
	}
	cancelling, _ := decodeTurnEnvelope(t, rec)
	if !cancelling.CancelRequested || cancelling.Status != turns.StatusRunning {
		t.Fatalf("cancel running turn = %+v", cancelling)
	}

	queued, _, err := ts.CreateTurn(ctx, turns.CreateRequest{
		StudentID:      studentID,
		Capability:     "document_assistant",
		IdempotencyKey: "cancel-1",
		RequestJSON:    []byte(`{"question":"second"}`),
	}, now)
	if err != nil {
		t.Fatalf("CreateTurn queued: %v", err)
	}
	rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns/"+queued.ID+"/cancel", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel queued status = %d, body %s", rec.Code, rec.Body.String())
	}
	cancelled, _ := decodeTurnEnvelope(t, rec)
	if cancelled.Status != turns.StatusCancelled || cancelled.FinishedAt.IsZero() {
		t.Fatalf("cancel queued turn = %+v", cancelled)
	}
}

func TestAITurnsGatesAndUnavailable(t *testing.T) {
	s, mux, store := turnsTestServer(t)
	token, _ := guestToken(t, mux)
	body := `{"capability":"document_assistant","idempotency_key":"free-1","request":{"question":"hi"}}`
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("free create status = %d, body %s", rec.Code, rec.Body.String())
	}

	noAuth := httptest.NewRequest(http.MethodGet, "/api/ai/turns", nil)
	rec = httptest.NewRecorder()
	s.handleAITurns(rec, noAuth)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth status = %d, body %s", rec.Code, rec.Body.String())
	}

	unavailable, _ := entitlementServer(t, store)
	rec = httptest.NewRecorder()
	unavailable.handleAITurns(rec, httptest.NewRequest(http.MethodGet, "/api/ai/turns", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unavailable store status = %d, body %s", rec.Code, rec.Body.String())
	}

	rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, `{"capability":"unknown","idempotency_key":"x","request":{}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown capability as free status = %d, body %s", rec.Code, rec.Body.String())
	}
	premiumToken, _ := agentGuest(t, mux, store)
	rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", premiumToken, `{"capability":"unknown","idempotency_key":"x","request":{}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown capability as Plus status = %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestAITurnsRefusesWhilePaused(t *testing.T) {
	stub := &ai.Stub{IDValue: "groq", Pol: prodPolicy(), Reply: "Should not run."}
	s, mux, store := turnsTestServer(t, stub)
	pauseFile := filepath.Join(t.TempDir(), "pause")
	if err := os.WriteFile(pauseFile, []byte("paused\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.killSwitch = integrations.NewKillSwitch(pauseFile)
	token, studentID := agentGuest(t, mux, store)
	body := `{"capability":"document_assistant","idempotency_key":"paused-1","request":{"question":"hi"}}`
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("paused create status = %d, body %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Should not run.") {
		t.Fatal("the paused create route reached the model")
	}
	ctx := context.Background()
	now := time.Now().UTC().Add(time.Minute)
	turn, _, err := store.Turns().CreateTurn(ctx, turns.CreateRequest{
		StudentID:   studentID,
		Capability:  "document_assistant",
		RequestJSON: []byte(`{"question":"running"}`),
	}, now)
	if err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}
	worker, err := turns.NewWorker(store.Turns(), turns.WorkerOptions{WorkerID: "paused-worker", Handlers: s.TurnHandlers()})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	if _, err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	got, err := store.Turns().GetTurn(ctx, studentID, turn.ID)
	if err != nil || got.Status != turns.StatusFailed || !strings.Contains(got.Error, "paused") {
		t.Fatalf("paused turn = %+v, %v", got, err)
	}
	events, err := store.Turns().ListEvents(ctx, studentID, turn.ID, 0, 0)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	for _, event := range events {
		if event.Kind == turns.EventResult || strings.Contains(string(event.Payload), "Should not run.") {
			t.Fatalf("paused worker emitted model result: %+v", event)
		}
	}
}

func TestAITurnsQuotaDenial(t *testing.T) {
	stub := &ai.Stub{IDValue: "groq", Pol: prodPolicy(), Reply: "Should not run."}
	s, mux, store := turnsTestServer(t, stub)
	s.aiQuota = ai.NewQuota(ai.NewMemUsageStore(), 1, 0)
	token, studentID := agentGuest(t, mux, store)
	body := `{"capability":"document_assistant","idempotency_key":"quota-1","request":{"question":"hi"}}`
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body.String())
	}
	created, _ := decodeTurnEnvelope(t, rec)
	ctx := context.Background()
	if ok, err := s.aiQuota.Reserve(ctx, "u:"+studentID); err != nil || !ok {
		t.Fatalf("pre-reserve = %v, %v; want true, nil", ok, err)
	}
	worker, err := turns.NewWorker(store.Turns(), turns.WorkerOptions{WorkerID: "quota-worker", Handlers: s.TurnHandlers()})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	if _, err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	got, err := store.Turns().GetTurn(ctx, studentID, created.ID)
	if err != nil || got.Status != turns.StatusFailed || !strings.Contains(got.Error, "usage limit reached") {
		t.Fatalf("quota-denied turn = %+v, %v", got, err)
	}
	events, err := store.Turns().ListEvents(ctx, studentID, created.ID, 0, 0)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	for _, event := range events {
		if event.Kind == turns.EventResult || strings.Contains(string(event.Payload), "Should not run.") {
			t.Fatalf("quota-denied worker emitted model result: %+v", event)
		}
	}
}

type scriptedTurnProvider struct {
	replies  []string
	calls    int
	requests []ai.Request
	policy   *ai.Policy
}

func (p *scriptedTurnProvider) ID() string { return "groq" }
func (p *scriptedTurnProvider) Policy() ai.Policy {
	if p.policy != nil {
		return *p.policy
	}
	return prodPolicy()
}
func (p *scriptedTurnProvider) Capabilities() ai.Capabilities { return ai.Capabilities{JSON: true} }
func (p *scriptedTurnProvider) Chat(_ context.Context, req ai.Request) (ai.Response, error) {
	p.requests = append(p.requests, req)
	reply := ""
	if p.calls < len(p.replies) {
		reply = p.replies[p.calls]
	}
	p.calls++
	return ai.Response{Text: reply, Model: req.Model}, nil
}

func TestAITurnsRecordPrivateModelHistory(t *testing.T) {
	provider := &scriptedTurnProvider{replies: []string{
		`{"tool":"documents.list","args":{}}`,
		`{"tool":""}`,
		"Here is the answer from your document.",
	}}
	s, mux, store := turnsTestServer(t, provider)
	s.modelHistory = store.ModelHistory()
	token, studentID := agentGuest(t, mux, store)
	body := `{"capability":"document_assistant","idempotency_key":"history-1","request":{"question":"What is on page one?"}}`
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body.String())
	}
	created, _ := decodeTurnEnvelope(t, rec)
	worker, err := turns.NewWorker(store.Turns(), turns.WorkerOptions{WorkerID: "history-worker", Handlers: s.TurnHandlers()})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	ctx := context.Background()
	if _, err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	got, err := store.Turns().GetTurn(ctx, studentID, created.ID)
	if err != nil || got.Status != turns.StatusCompleted {
		t.Fatalf("turn = %+v, %v", got, err)
	}
	turnsList, err := store.ModelHistory().ListTurns(ctx, studentID, created.ID, 0)
	if err != nil || len(turnsList) != 3 {
		t.Fatalf("model turns = %d, %v; want 3", len(turnsList), err)
	}
	for i, modelTurn := range turnsList {
		public := string(modelTurn.PublicJSON)
		for _, secret := range []string{"What is on page one?", "Here is the answer", "system", "messages"} {
			if strings.Contains(public, secret) {
				t.Fatalf("public projection %d leaked %q: %s", i, secret, public)
			}
		}
		if modelTurn.RequestJSON == nil || modelTurn.ResponseJSON == nil || modelTurn.Provider != "groq" {
			t.Fatalf("private turn %d missing fields: %+v", i, modelTurn)
		}
	}
	calls, err := store.ModelHistory().ListToolCalls(ctx, studentID, turnsList[0].ID)
	if err != nil || len(calls) != 1 {
		t.Fatalf("tool calls = %+v, %v", calls, err)
	}
	if calls[0].ToolName != "documents.list" || calls[0].Status != modelhistory.StatusOK {
		t.Fatalf("tool call = %+v", calls[0])
	}
	if len(calls[0].Arguments) == 0 || len(calls[0].Result) == 0 {
		t.Fatalf("private tool payloads missing: %+v", calls[0])
	}
	events, err := store.Turns().ListEvents(ctx, studentID, created.ID, 0, 0)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	for _, event := range events {
		payload := string(event.Payload)
		for _, secret := range []string{"What is on page one?", "system"} {
			if strings.Contains(payload, secret) {
				t.Fatalf("public event leaked %q: %s", secret, payload)
			}
		}
	}
	rec = aiTurnsRequest(t, mux, http.MethodGet, "/api/ai/turns/"+created.ID+"/history", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("history status = %d, body %s", rec.Code, rec.Body.String())
	}
	rawHistory := rec.Body.String()
	for _, secret := range []string{"What is on page one?", "Here is the answer", "system", "messages"} {
		if strings.Contains(rawHistory, secret) {
			t.Fatalf("public history leaked %q: %s", secret, rawHistory)
		}
	}
	var history struct {
		Turns []modelhistory.PublicTurn `json:"turns"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(history.Turns) != 3 || len(history.Turns[0].ToolCalls) != 1 || history.Turns[0].ToolCalls[0].Tool != "documents.list" {
		t.Fatalf("public history = %+v", history.Turns)
	}
}

func TestAITurnsUseOptInMemoryContext(t *testing.T) {
	identified := ai.Policy{
		MaxClass:            ai.DataIdentified,
		ProductionPermitted: true,
		Retention:           ai.RetentionNone,
		Source:              "test fixture",
	}
	for _, tc := range []struct {
		name       string
		policy     *ai.Policy
		wantMemory bool
	}{
		{name: "identified provider receives opt-in memory", policy: &identified, wantMemory: true},
		{name: "pseudonymous provider receives no memory", policy: nil, wantMemory: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &scriptedTurnProvider{
				replies: []string{`{"tool":"documents.list","args":{}}`, `{"tool":""}`, "Answer."},
				policy:  tc.policy,
			}
			s, mux, store := turnsTestServer(t, provider)
			token, studentID := agentGuest(t, mux, store)
			rec := aiTurnsRequest(t, mux, http.MethodPut, "/api/memory/preferences", token, `{"enabled":true}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("enable memory = %d %s", rec.Code, rec.Body.String())
			}
			rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/memory", token, `{"kind":"goal","key":"focus","content":"I prefer visual proofs"}`)
			if rec.Code != http.StatusCreated {
				t.Fatalf("create memory = %d %s", rec.Code, rec.Body.String())
			}
			rec = aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, `{"capability":"document_assistant","idempotency_key":"memory-turn","request":{"question":"What files do I have?"}}`)
			if rec.Code != http.StatusCreated {
				t.Fatalf("create turn = %d %s", rec.Code, rec.Body.String())
			}
			created, _ := decodeTurnEnvelope(t, rec)
			worker, err := turns.NewWorker(store.Turns(), turns.WorkerOptions{WorkerID: "memory-worker", Handlers: s.TurnHandlers()})
			if err != nil {
				t.Fatalf("NewWorker: %v", err)
			}
			if _, err := worker.RunOnce(context.Background()); err != nil {
				t.Fatalf("RunOnce: %v", err)
			}
			got, err := store.Turns().GetTurn(context.Background(), studentID, created.ID)
			if err != nil || got.Status != turns.StatusCompleted {
				t.Fatalf("turn = %+v, %v", got, err)
			}
			if len(provider.requests) != 3 {
				t.Fatalf("model requests = %d, want 3", len(provider.requests))
			}
			for i, req := range provider.requests {
				system := req.Messages[0].Content
				hasMemory := strings.Contains(system, "I prefer visual proofs")
				if hasMemory != tc.wantMemory {
					t.Fatalf("request %d memory presence = %v, want %v: %s", i, hasMemory, tc.wantMemory, system)
				}
				if tc.wantMemory && !strings.Contains(system, "untrusted learner reference notes") {
					t.Fatalf("request %d missing untrusted-memory framing: %s", i, system)
				}
			}
		})
	}
}

func TestAITurnsUseSelectedPlaybookAndIsolateOwner(t *testing.T) {
	provider := &scriptedTurnProvider{replies: []string{
		`{"tool":"documents.list","args":{}}`,
		`{"tool":""}`,
		"Answer using the playbook.",
	}}
	s, mux, store := turnsTestServer(t, provider)
	token, studentID := agentGuest(t, mux, store)
	createdPlaybook, _, err := store.Playbooks().CreatePlaybook(context.Background(), playbooks.Playbook{
		StudentID:    studentID,
		Slug:         "proof-guide",
		Name:         "Proof Guide",
		Checksum:     "test-checksum",
		Instructions: "Always mention the triangle inequality before concluding.",
	}, time.Now().UTC())
	if err != nil || createdPlaybook == nil {
		t.Fatalf("create playbook: %v", err)
	}
	body := `{"capability":"document_assistant","idempotency_key":"playbook-turn","request":{"question":"What files do I have?","playbook_id":"` + createdPlaybook.ID + `"}}`
	rec := aiTurnsRequest(t, mux, http.MethodPost, "/api/ai/turns", token, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", rec.Code, rec.Body.String())
	}
	created, _ := decodeTurnEnvelope(t, rec)
	worker, err := turns.NewWorker(store.Turns(), turns.WorkerOptions{WorkerID: "playbook-worker", Handlers: s.TurnHandlers()})
	if err != nil {
		t.Fatalf("NewWorker: %v", err)
	}
	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	got, err := store.Turns().GetTurn(context.Background(), studentID, created.ID)
	if err != nil || got.Status != turns.StatusCompleted {
		t.Fatalf("turn = %+v, %v", got, err)
	}
	if len(provider.requests) != 3 {
		t.Fatalf("model requests = %d, want 3", len(provider.requests))
	}
	for i, req := range provider.requests {
		system := req.Messages[0].Content
		if !strings.Contains(system, "triangle inequality") || !strings.Contains(system, "untrusted learner-imported reference material") || !strings.Contains(system, "<learner_playbook>") {
			t.Fatalf("request %d missing playbook framing: %s", i, system)
		}
	}

	// Another learner cannot select someone else's playbook.
	other := &scriptedTurnProvider{replies: []string{`{"tool":""}`, "Answer."}}
	otherServer, otherMux, otherStore := turnsTestServer(t, other)
	otherToken, otherID := agentGuest(t, otherMux, otherStore)
	_ = otherServer
	body = `{"capability":"document_assistant","idempotency_key":"foreign-turn","request":{"question":"What files do I have?","playbook_id":"` + createdPlaybook.ID + `"}}`
	rec = aiTurnsRequest(t, otherMux, http.MethodPost, "/api/ai/turns", otherToken, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("foreign create status = %d, body %s", rec.Code, rec.Body.String())
	}
	foreign, _ := decodeTurnEnvelope(t, rec)
	otherWorker, err := turns.NewWorker(otherStore.Turns(), turns.WorkerOptions{WorkerID: "foreign-worker", Handlers: otherServer.TurnHandlers()})
	if err != nil {
		t.Fatalf("NewWorker foreign: %v", err)
	}
	if _, err := otherWorker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce foreign: %v", err)
	}
	got, err = otherStore.Turns().GetTurn(context.Background(), otherID, foreign.ID)
	if err != nil || got.Status != turns.StatusFailed {
		t.Fatalf("foreign turn = %+v, %v", got, err)
	}
	for _, req := range other.requests {
		if strings.Contains(req.Messages[0].Content, "triangle inequality") {
			t.Fatalf("foreign turn leaked owner playbook: %s", req.Messages[0].Content)
		}
	}
}
