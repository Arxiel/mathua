package capabilities

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func testPipeline(t *testing.T, stages []string, steps map[string]StageFunc) Capability {
	t.Helper()
	manifest := Manifest{
		Name:        "document_assistant",
		Description: "Answer over learner documents.",
		Stages:      stages,
		Tools:       []string{"documents.list", "documents.pages"},
	}
	capability, err := NewPipeline(manifest, steps, func(_ context.Context, input json.RawMessage) (Result, error) {
		return Result{Payload: input, UsageJSON: `{"tokens":3}`}, nil
	})
	if err != nil {
		t.Fatalf("NewPipeline: %v", err)
	}
	return capability
}

func TestRegistryRunPipelineInOrder(t *testing.T) {
	var order []string
	steps := map[string]StageFunc{
		"resolve_model": func(_ context.Context, input json.RawMessage, _ EmitFunc) (json.RawMessage, error) {
			order = append(order, "resolve_model")
			return json.RawMessage(`{"model":"x","question":"q"}`), nil
		},
		"answer": func(_ context.Context, input json.RawMessage, _ EmitFunc) (json.RawMessage, error) {
			order = append(order, "answer")
			if !strings.Contains(string(input), `"model":"x"`) {
				t.Fatalf("answer input = %s", input)
			}
			return json.RawMessage(`{"answer":"ok"}`), nil
		},
	}
	capability := testPipeline(t, []string{"resolve_model", "answer"}, steps)
	registry, err := NewRegistry(capability)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	var events []string
	result, err := registry.Run(context.Background(), "document_assistant", json.RawMessage(`{"question":"q"}`), func(_ context.Context, kind string, payload []byte) error {
		events = append(events, kind+":"+string(payload))
		return nil
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(result.Payload) != `{"answer":"ok"}` || result.UsageJSON != `{"tokens":3}` {
		t.Fatalf("result = %+v", result)
	}
	if strings.Join(order, ",") != "resolve_model,answer" {
		t.Fatalf("order = %v", order)
	}
	wantEvents := []string{`thinking:{"stage":"resolve_model"}`, `thinking:{"stage":"answer"}`}
	if len(events) != len(wantEvents) || events[0] != wantEvents[0] || events[1] != wantEvents[1] {
		t.Fatalf("events = %v", events)
	}
}

func TestRegistryRejectsInvalidRequestsAndUnknownCapabilities(t *testing.T) {
	capability := testPipeline(t, []string{"only"}, map[string]StageFunc{
		"only": func(_ context.Context, input json.RawMessage, _ EmitFunc) (json.RawMessage, error) {
			return input, nil
		},
	})
	registry, err := NewRegistry(capability)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	for _, request := range []json.RawMessage{nil, json.RawMessage(`[]`), json.RawMessage(`"text"`), json.RawMessage(`{`), json.RawMessage(`{"x":"` + strings.Repeat("a", MaxRequestBytes) + `"}`)} {
		if _, err := registry.Run(context.Background(), "document_assistant", request, nil); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("request %q err = %v, want ErrInvalidRequest", request, err)
		}
	}
	if _, err := registry.Run(context.Background(), "missing", json.RawMessage(`{}`), nil); !errors.Is(err, ErrUnknownCapability) {
		t.Fatalf("unknown capability err = %v", err)
	}
}

func TestRegistryValidatesManifestAndResult(t *testing.T) {
	if _, err := NewRegistry(Capability{Manifest: Manifest{Name: "A", Description: "x", Stages: []string{"ok"}}, Run: func(context.Context, json.RawMessage, EmitFunc) (Result, error) { return Result{}, nil }}); !errors.Is(err, ErrInvalidCapability) {
		t.Fatalf("bad name err = %v", err)
	}
	good := Manifest{Name: "one", Description: "One thing.", Stages: []string{"step"}}
	if _, err := NewRegistry(Capability{Manifest: good, Run: nil}); !errors.Is(err, ErrInvalidCapability) {
		t.Fatalf("nil handler err = %v", err)
	}
	if _, err := NewRegistry(Capability{Manifest: good, Run: func(context.Context, json.RawMessage, EmitFunc) (Result, error) { return Result{}, nil }}, Capability{Manifest: good, Run: func(context.Context, json.RawMessage, EmitFunc) (Result, error) { return Result{}, nil }}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate err = %v", err)
	}
	bad := Manifest{Name: "one", Description: "One thing.", Stages: []string{"step", "step"}}
	if _, err := NewRegistry(Capability{Manifest: bad, Run: func(context.Context, json.RawMessage, EmitFunc) (Result, error) { return Result{}, nil }}); !errors.Is(err, ErrInvalidCapability) {
		t.Fatalf("duplicate stage err = %v", err)
	}
	registry, err := NewRegistry(Capability{Manifest: good, Run: func(context.Context, json.RawMessage, EmitFunc) (Result, error) {
		return Result{Payload: json.RawMessage(`{"ok":true}`), UsageJSON: `not-json`}, nil
	}})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if _, err := registry.Run(context.Background(), "one", json.RawMessage(`{}`), nil); !errors.Is(err, ErrInvalidResult) {
		t.Fatalf("bad usage err = %v", err)
	}
}

func TestPipelineValidatesStepsAndStopsOnError(t *testing.T) {
	manifest := Manifest{Name: "pipe", Description: "Pipeline.", Stages: []string{"one", "two"}}
	if _, err := NewPipeline(manifest, map[string]StageFunc{"one": func(context.Context, json.RawMessage, EmitFunc) (json.RawMessage, error) {
		return json.RawMessage(`{}`), nil
	}}, func(context.Context, json.RawMessage) (Result, error) { return Result{}, nil }); !errors.Is(err, ErrInvalidCapability) {
		t.Fatalf("missing stage err = %v", err)
	}
	if _, err := NewPipeline(manifest, map[string]StageFunc{
		"one": func(context.Context, json.RawMessage, EmitFunc) (json.RawMessage, error) {
			return json.RawMessage(`{}`), nil
		},
		"two": func(context.Context, json.RawMessage, EmitFunc) (json.RawMessage, error) {
			return json.RawMessage(`{}`), nil
		},
		"extra": func(context.Context, json.RawMessage, EmitFunc) (json.RawMessage, error) {
			return json.RawMessage(`{}`), nil
		},
	}, func(context.Context, json.RawMessage) (Result, error) { return Result{}, nil }); !errors.Is(err, ErrInvalidCapability) {
		t.Fatalf("extra stage err = %v", err)
	}
	reachedTwo := false
	capability, err := NewPipeline(manifest, map[string]StageFunc{
		"one": func(context.Context, json.RawMessage, EmitFunc) (json.RawMessage, error) {
			return nil, errors.New("boom")
		},
		"two": func(context.Context, json.RawMessage, EmitFunc) (json.RawMessage, error) {
			reachedTwo = true
			return json.RawMessage(`{}`), nil
		},
	}, func(context.Context, json.RawMessage) (Result, error) {
		return Result{Payload: json.RawMessage(`{}`)}, nil
	})
	if err != nil {
		t.Fatalf("NewPipeline: %v", err)
	}
	registry, err := NewRegistry(capability)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if _, err := registry.Run(context.Background(), "pipe", json.RawMessage(`{}`), nil); !errors.Is(err, ErrStageFailed) || !strings.Contains(err.Error(), "one") {
		t.Fatalf("stage error = %v", err)
	}
	if reachedTwo {
		t.Fatal("pipeline kept running after a failed stage")
	}
}

func TestRegistryDefinitionsAreCopies(t *testing.T) {
	capability := testPipeline(t, []string{"one"}, map[string]StageFunc{
		"one": func(_ context.Context, input json.RawMessage, _ EmitFunc) (json.RawMessage, error) { return input, nil },
	})
	registry, err := NewRegistry(capability)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	defs := registry.Definitions()
	if len(defs) != 1 || defs[0].Name != "document_assistant" || len(defs[0].Stages) != 1 || len(defs[0].Tools) != 2 {
		t.Fatalf("definitions = %+v", defs)
	}
	defs[0].Stages[0] = "changed"
	again := registry.Definitions()
	if again[0].Stages[0] != "one" {
		t.Fatalf("definitions were mutated: %+v", again)
	}
	if _, ok := registry.Manifest("document_assistant"); !ok {
		t.Fatal("Manifest did not find document_assistant")
	}
	if _, ok := registry.Manifest("missing"); ok {
		t.Fatal("Manifest found an unknown capability")
	}
}
