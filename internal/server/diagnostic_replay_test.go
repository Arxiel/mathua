package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chuma-beep/mathua/internal/concepts"
	"github.com/chuma-beep/mathua/internal/engine"
	"github.com/chuma-beep/mathua/internal/generator"
	"github.com/chuma-beep/mathua/internal/generator/arithmetic"
	"github.com/chuma-beep/mathua/internal/planning"
	"github.com/chuma-beep/mathua/internal/storage"
)

// TestGoalDiagnosticAnswer_DuplicatePostReplaysTheVerdict is the lost-response
// retry case: the second POST with the same question_token must replay the
// exact verdict the first one produced and advance the session only once.
func TestGoalDiagnosticAnswer_DuplicatePostReplaysTheVerdict(t *testing.T) {
	s, mux := twoConceptServer(t)

	code, start := postJSON(t, mux, "/api/goal/diagnostic", `{"name":"tester","concept_ids":["a","b"]}`)
	if code != 200 {
		t.Fatalf("start: %d %v", code, start)
	}
	sid, _ := start["session_id"].(string)
	cid, _ := start["concept_id"].(string)
	tok, _ := start["question_token"].(string)
	if tok == "" {
		t.Fatalf("start payload missing question_token: %v", start)
	}
	body := fmt.Sprintf(`{"session_id":%q,"concept_id":%q,"question_token":%q,"answer":"4","elapsed":5.0}`, sid, cid, tok)

	firstCode, first := postJSON(t, mux, "/api/goal/diagnostic/answer", body)
	if firstCode != 200 {
		t.Fatalf("first answer: %d %v", firstCode, first)
	}
	secondCode, second := postJSON(t, mux, "/api/goal/diagnostic/answer", body)
	if secondCode != 200 {
		t.Fatalf("replayed answer: %d %v", secondCode, second)
	}

	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Errorf("replay differs from the first verdict:\nfirst  %s\nsecond %s", firstJSON, secondJSON)
	}
	sess := s.loadDiagnosticSession(sid)
	if sess == nil {
		t.Fatal("session disappeared after replay")
	}
	if len(sess.Attempts) != 1 {
		t.Errorf("duplicate post advanced session %d times, want 1", len(sess.Attempts))
	}
}

// TestGoalDiagnosticAnswer_SameConceptServedTwiceGetsDistinctToken ensures that
// re-probing or retrying the same concept issues a new question_token and never
// replays an older verdict for that concept.
func TestGoalDiagnosticAnswer_SameConceptServedTwiceGetsDistinctToken(t *testing.T) {
	d, _ := concepts.Build([]concepts.Concept{
		{ID: "factor.divisor_count", Label: "Divisor count", Domain: "arithmetic", GradingType: "numeric", Prerequisites: []string{},
			MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 60}},
	})
	store, _ := storage.NewSQLiteStore(":memory:")
	t.Cleanup(func() { store.Close() })
	reg := generator.NewRegistry()
	reg.Register("factor.divisor_count", &testGen{})
	s := New(engine.New(store, d, reg, nil, planning.New(d)), store, nil)
	mux := http.NewServeMux()
	s.Register(mux)

	code, start := postJSON(t, mux, "/api/goal/diagnostic", `{"name":"tester","concept_ids":["factor.divisor_count"]}`)
	if code != 200 {
		t.Fatalf("start: %d %v", code, start)
	}
	sid, _ := start["session_id"].(string)
	tok1, _ := start["question_token"].(string)
	if tok1 == "" {
		t.Fatalf("missing first question_token: %v", start)
	}

	// Answer probe 1 wrong; single-concept cover re-probes the same concept.
	code1, ans1 := postJSON(t, mux, "/api/goal/diagnostic/answer",
		fmt.Sprintf(`{"session_id":%q,"concept_id":"factor.divisor_count","question_token":%q,"answer":"999","elapsed":5.0}`, sid, tok1))
	if code1 != 200 {
		t.Fatalf("probe 1 answer: %d %v", code1, ans1)
	}
	if ans1["correct"] != false {
		t.Fatalf("probe 1 should be incorrect, got %v", ans1)
	}
	tok2, _ := ans1["question_token"].(string)
	if tok2 == "" || tok2 == tok1 {
		t.Fatalf("probe 2 must get a distinct question_token: tok1=%q tok2=%q", tok1, tok2)
	}

	// Answer probe 2 correctly with tok2: must grade fresh (correct:true), not replay probe 1's wrong verdict.
	code2, ans2 := postJSON(t, mux, "/api/goal/diagnostic/answer",
		fmt.Sprintf(`{"session_id":%q,"concept_id":"factor.divisor_count","question_token":%q,"answer":"4","elapsed":5.0}`, sid, tok2))
	if code2 != 200 {
		t.Fatalf("probe 2 answer: %d %v", code2, ans2)
	}
	if ans2["correct"] != true {
		t.Fatalf("probe 2 replayed stale verdict or misgraded: %v", ans2)
	}

	// Replaying tok1 after probe 2 still returns probe 1's exact verdict (keyed by token only).
	replayCode, replayed := postJSON(t, mux, "/api/goal/diagnostic/answer",
		fmt.Sprintf(`{"session_id":%q,"concept_id":"factor.divisor_count","question_token":%q,"answer":"999","elapsed":5.0}`, sid, tok1))
	if replayCode != 200 || replayed["correct"] != false || replayed["question_token"] != tok2 {
		t.Fatalf("tok1 replay mismatch: code=%d body=%v", replayCode, replayed)
	}
}

type failingNextGen struct {
	failAfter int
	calls     int
}

func (g *failingNextGen) Generate(ctx generator.GeneratorContext) generator.Problem {
	g.calls++
	if g.calls > g.failAfter {
		// Return an empty problem so the registry's quality gate rejects every
		// attempt and returns a *generator.QualityError.
		return generator.Problem{}
	}
	return generator.Problem{
		Question:    fmt.Sprintf("Q%d", g.calls),
		Answer:      "4",
		Explanation: "4",
		GradingType: "numeric",
	}
}

// TestGoalDiagnostic_FailedNextQuestionGenerationCompletesSafely verifies that
// answer, skip and resume never return 500 or strand a session when a
// subsequent candidate cannot generate a question.
func TestGoalDiagnostic_FailedNextQuestionGenerationCompletesSafely(t *testing.T) {
	buildServer := func(t *testing.T, conceptsList []concepts.Concept, reg *generator.Registry) (*Server, *http.ServeMux) {
		t.Helper()
		d, err := concepts.Build(conceptsList)
		if err != nil {
			t.Fatalf("build dag: %v", err)
		}
		store, _ := storage.NewSQLiteStore(":memory:")
		t.Cleanup(func() { store.Close() })
		s := New(engine.New(store, d, reg, nil, planning.New(d)), store, nil)
		mux := http.NewServeMux()
		s.Register(mux)
		return s, mux
	}

	twoConcepts := []concepts.Concept{
		{ID: "ok", Label: "OK", Domain: "d", GradingType: "numeric", Prerequisites: []string{},
			MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 60}},
		{ID: "broken", Label: "Broken", Domain: "d", GradingType: "numeric", Prerequisites: []string{"ok"},
			MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 60}},
	}

	t.Run("answer falls back and completes with report when next candidate has no generator", func(t *testing.T) {
		reg := generator.NewRegistry()
		reg.Register("ok", &failingNextGen{failAfter: 1}) // serves first question, then fails on re-probe
		// "broken" intentionally unregistered so every next-question attempt fails
		s, mux := buildServer(t, twoConcepts, reg)

		code, start := postJSON(t, mux, "/api/goal/diagnostic", `{"name":"tester","concept_ids":["ok","broken"]}`)
		if code != 200 {
			t.Fatalf("start: %d %v", code, start)
		}
		sid, _ := start["session_id"].(string)
		cid, _ := start["concept_id"].(string)
		tok, _ := start["question_token"].(string)

		ansCode, ans := postJSON(t, mux, "/api/goal/diagnostic/answer",
			fmt.Sprintf(`{"session_id":%q,"concept_id":%q,"question_token":%q,"answer":"4","elapsed":5.0}`, sid, cid, tok))
		if ansCode != 200 {
			t.Fatalf("answer returned %d (want 200 with report): %v", ansCode, ans)
		}
		if ans["done"] != true || ans["report"] == nil {
			t.Fatalf("expected done:true with report, got %v", ans)
		}
		if !s.eng.IsDiagnosticComplete(s.loadDiagnosticSession(sid)) {
			t.Fatal("expected persisted session to be marked complete")
		}
	})

	t.Run("skip persists settled state and falls back to valid next question or report", func(t *testing.T) {
		threeConcepts := append(append([]concepts.Concept(nil), twoConcepts...), concepts.Concept{
			ID: "backup", Label: "Backup", Domain: "d", GradingType: "numeric", Prerequisites: []string{"ok"},
			MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 60},
		})
		reg := generator.NewRegistry()
		reg.Register("ok", &testGen{})
		reg.Register("backup", &testGen{})
		// "broken" intentionally unregistered
		_, mux := buildServer(t, threeConcepts, reg)

		code, start := postJSON(t, mux, "/api/goal/diagnostic", `{"name":"tester","concept_ids":["ok","broken","backup"]}`)
		if code != 200 {
			t.Fatalf("start: %d %v", code, start)
		}
		sid, _ := start["session_id"].(string)
		firstCID, _ := start["concept_id"].(string)

		skipCode, skipped := postJSON(t, mux, "/api/goal/diagnostic/skip", fmt.Sprintf(`{"session_id":%q}`, sid))
		if skipCode != 200 {
			t.Fatalf("skip returned %d: %v", skipCode, skipped)
		}
		if skipped["done"] == false {
			if nextCID, _ := skipped["concept_id"].(string); nextCID == "" || nextCID == firstCID || nextCID == "broken" {
				t.Fatalf("skip served invalid next concept %q (first=%q)", nextCID, firstCID)
			}
			if tok, _ := skipped["question_token"].(string); tok == "" {
				t.Fatalf("skip missing question_token: %v", skipped)
			}
		}

		// Skipping remaining candidates finishes cleanly with report (never 500 or stuck).
		for i := 0; i < 4 && skipped["done"] != true; i++ {
			skipCode, skipped = postJSON(t, mux, "/api/goal/diagnostic/skip", fmt.Sprintf(`{"session_id":%q}`, sid))
			if skipCode != 200 {
				t.Fatalf("skip #%d returned %d: %v", i+2, skipCode, skipped)
			}
		}
		if skipped["done"] != true || skipped["report"] == nil {
			t.Fatalf("expected skip exhaustion to return done:true + report, got %v", skipped)
		}
	})

	t.Run("resume completes cleanly when pending question is nil and no candidate can generate", func(t *testing.T) {
		reg := generator.NewRegistry()
		reg.Register("ok", &failingNextGen{failAfter: 1})
		s, mux := buildServer(t, twoConcepts, reg)

		code, start := postJSON(t, mux, "/api/goal/diagnostic", `{"name":"tester","concept_ids":["ok","broken"]}`)
		if code != 200 {
			t.Fatalf("start: %d %v", code, start)
		}
		sid, _ := start["session_id"].(string)

		// Simulate a session whose pending question was cleared after settling,
		// leaving only failing/unregistered candidates.
		sess := s.loadDiagnosticSession(sid)
		s.eng.SettleDiagnosticCurrent(sess)
		s.persistDiagnosticSession(sess)

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/goal/diagnostic/resume?session_id="+sid, nil))
		if rec.Code != 200 {
			t.Fatalf("resume returned %d: %s", rec.Code, rec.Body.String())
		}
		var resumed map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &resumed); err != nil {
			t.Fatalf("decode resume: %v", err)
		}
		if resumed["done"] != true || resumed["report"] == nil {
			t.Fatalf("expected resume to return done:true + report, got %v", resumed)
		}
	})
}

// TestGoalDiagnosticAnswer_PreservesAnswerFormatMetadata verifies that
// answer_hint and answer_input_mode survive writeAssessmentVerdict on
// diagnostic answer responses for custom-formatted generators.
func TestGoalDiagnosticAnswer_PreservesAnswerFormatMetadata(t *testing.T) {
	d, err := concepts.Build([]concepts.Concept{
		{ID: "arith.add.single", Label: "Single addition", Domain: "arithmetic", GradingType: "numeric", Prerequisites: []string{},
			MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 60}},
		{ID: "arith.factor.prime_fact", Label: "Prime factorization", Domain: "arithmetic", GradingType: "numeric", Prerequisites: []string{"arith.add.single"},
			MasteryThreshold: concepts.MasteryThreshold{Streak: 3, AvgTimeSeconds: 60}},
	})
	if err != nil {
		t.Fatalf("build dag: %v", err)
	}
	store, _ := storage.NewSQLiteStore(":memory:")
	t.Cleanup(func() { store.Close() })
	reg := generator.NewRegistry()
	arithmetic.Register(reg)
	s := New(engine.New(store, d, reg, nil, planning.New(d)), store, nil)
	mux := http.NewServeMux()
	s.Register(mux)

	code, start := postJSON(t, mux, "/api/goal/diagnostic", `{"name":"tester","concept_ids":["arith.add.single","arith.factor.prime_fact"]}`)
	if code != 200 {
		t.Fatalf("start: %d %v", code, start)
	}
	sid, _ := start["session_id"].(string)
	cid, _ := start["concept_id"].(string)
	tok, _ := start["question_token"].(string)

	// Step through answers until arith.factor.prime_fact is served in an answer verdict.
	sawPrimeFactVerdict := false
	if cid == "arith.factor.prime_fact" {
		if hint, _ := start["answer_hint"].(string); !strings.Contains(strings.ToLower(hint), "comma") {
			t.Fatalf("start answer_hint for prime_fact = %q, want comma hint", hint)
		}
		if mode, _ := start["answer_input_mode"].(string); mode != "text" {
			t.Fatalf("start answer_input_mode for prime_fact = %q, want text", mode)
		}
	}
	for i := 0; i < 6; i++ {
		ansCode, ans := postJSON(t, mux, "/api/goal/diagnostic/answer",
			fmt.Sprintf(`{"session_id":%q,"concept_id":%q,"question_token":%q,"answer":"1","elapsed":5.0}`, sid, cid, tok))
		if ansCode != 200 {
			t.Fatalf("answer %d failed: %d %v", i+1, ansCode, ans)
		}
		if ans["done"] == true {
			break
		}
		hint, _ := ans["answer_hint"].(string)
		mode, _ := ans["answer_input_mode"].(string)
		if hint == "" || mode == "" {
			t.Fatalf("answer verdict %d stripped format metadata: hint=%q mode=%q body=%v", i+1, hint, mode, ans)
		}
		cid, _ = ans["concept_id"].(string)
		tok, _ = ans["question_token"].(string)
		if cid == "arith.factor.prime_fact" {
			sawPrimeFactVerdict = true
			if !strings.Contains(strings.ToLower(hint), "comma") || mode != "text" {
				t.Fatalf("prime_fact verdict format = (%q, %q), want comma-separated text", hint, mode)
			}
			break
		}
	}
	if !sawPrimeFactVerdict {
		// Still ensure direct verdict serialization keeps answer_hint/answer_input_mode.
		rec := httptest.NewRecorder()
		writeAssessmentVerdict(rec, map[string]interface{}{
			"done":              false,
			"correct":           true,
			"concept_id":        "arith.factor.prime_fact",
			"question_token":    "q2",
			"answer_hint":       "Separate prime factors with commas, smallest first, e.g. 2, 2, 3",
			"answer_input_mode": "text",
		})
		var out map[string]interface{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if out["answer_hint"] == nil || out["answer_input_mode"] != "text" || out["question_token"] != "q2" {
			t.Fatalf("writeAssessmentVerdict stripped required keys: %v", out)
		}
	}
}
