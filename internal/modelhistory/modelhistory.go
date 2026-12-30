// Package modelhistory stores private model turns, tool calls and context
// snapshots separately from public events and exports.
//
// Private records may contain prompts, retrieved document text, replay metadata
// and tool arguments. Only the allowlisted public projection may be returned
// to learners or included in exports.
package modelhistory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// StatusOK means the tool call returned a result.
	StatusOK = "ok"
	// StatusRefused means the tool call was rejected or failed.
	StatusRefused = "refused"
	// StatusInterrupted means the tool call did not finish cleanly.
	StatusInterrupted = "interrupted"

	maxStudentIDLen = 128
	maxTurnIDLen    = 128
	maxCapability   = 64
	maxToolNameLen  = 64
	maxSnapshotName = 64
	maxProviderLen  = 128
	maxModelLen     = 128
	maxJSONBytes    = 64 << 10
	maxToolCalls    = 32
	maxListLimit    = 200
	defaultLimit    = 50
)

var (
	// ErrInvalid means a private history record failed validation.
	ErrInvalid = errors.New("modelhistory: invalid record")
	// ErrNotFound means the record does not belong to the learner or does not exist.
	ErrNotFound = errors.New("modelhistory: not found")
)

// ToolCallInput is one private tool call supplied with a model turn.
type ToolCallInput struct {
	Tool      string
	Arguments json.RawMessage
	Result    json.RawMessage
	Status    string
	Hidden    bool
}

// Record is one private model turn and the tool calls it requested.
type Record struct {
	StudentID    string
	TurnID       string
	Capability   string
	Sequence     int
	Provider     string
	Model        string
	RequestJSON  json.RawMessage
	ResponseJSON json.RawMessage
	ReplayJSON   json.RawMessage
	ToolCalls    []ToolCallInput
}

// ModelTurn is a stored private model turn. Only PublicJSON is safe to expose.
type ModelTurn struct {
	ID           string          `json:"id"`
	StudentID    string          `json:"-"`
	TurnID       string          `json:"turn_id,omitempty"`
	Capability   string          `json:"capability"`
	Sequence     int             `json:"sequence"`
	Provider     string          `json:"-"`
	Model        string          `json:"-"`
	RequestJSON  json.RawMessage `json:"-"`
	ResponseJSON json.RawMessage `json:"-"`
	ReplayJSON   json.RawMessage `json:"-"`
	PublicJSON   json.RawMessage `json:"public"`
	CreatedAt    time.Time       `json:"created_at"`
}

// ToolCall is a stored private tool call.
type ToolCall struct {
	ID          string          `json:"id"`
	ModelTurnID string          `json:"-"`
	StudentID   string          `json:"-"`
	TurnID      string          `json:"-"`
	Ordinal     int             `json:"ordinal"`
	ToolName    string          `json:"tool"`
	Arguments   json.RawMessage `json:"-"`
	Result      json.RawMessage `json:"-"`
	Status      string          `json:"status"`
	Hidden      bool            `json:"-"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Snapshot is a named private context snapshot.
type Snapshot struct {
	ID        string          `json:"id"`
	StudentID string          `json:"-"`
	TurnID    string          `json:"turn_id,omitempty"`
	Name      string          `json:"name"`
	Revision  int             `json:"revision"`
	Content   json.RawMessage `json:"-"`
	CreatedAt time.Time       `json:"created_at"`
}

// PublicToolCall is the allowlisted part of a tool call.
type PublicToolCall struct {
	Ordinal int    `json:"ordinal"`
	Tool    string `json:"tool"`
	Status  string `json:"status"`
}

// PublicTurn is the allowlisted projection of a private model turn.
type PublicTurn struct {
	ID         string           `json:"id"`
	TurnID     string           `json:"turn_id,omitempty"`
	Capability string           `json:"capability"`
	Sequence   int              `json:"sequence"`
	ToolCalls  []PublicToolCall `json:"tool_calls,omitempty"`
	CreatedAt  time.Time        `json:"created_at"`
}

// Store persists private model history. Every method is scoped to a learner.
type Store interface {
	Record(ctx context.Context, record Record, now time.Time) (*ModelTurn, error)
	ListTurns(ctx context.Context, studentID, turnID string, limit int) ([]*ModelTurn, error)
	ListToolCalls(ctx context.Context, studentID, modelTurnID string) ([]*ToolCall, error)
	SaveSnapshot(ctx context.Context, snapshot Snapshot, now time.Time) (*Snapshot, error)
	ListSnapshots(ctx context.Context, studentID, turnID string, limit int) ([]*Snapshot, error)
}

// NewID makes a random identifier with the given prefix.
func NewID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("modelhistory: id: %w", err)
	}
	return prefix + hex.EncodeToString(raw[:]), nil
}

// NormalizeStatus maps empty status to ok and rejects unknown values.
func NormalizeStatus(status string) (string, error) {
	switch strings.TrimSpace(status) {
	case "", StatusOK:
		return StatusOK, nil
	case StatusRefused:
		return StatusRefused, nil
	case StatusInterrupted:
		return StatusInterrupted, nil
	default:
		return "", fmt.Errorf("%w: unknown tool status %q", ErrInvalid, status)
	}
}

// ValidateRecord checks every private field before it is stored.
func ValidateRecord(record Record) error {
	if strings.TrimSpace(record.StudentID) == "" || len(record.StudentID) > maxStudentIDLen {
		return fmt.Errorf("%w: invalid student id", ErrInvalid)
	}
	if len(record.TurnID) > maxTurnIDLen {
		return fmt.Errorf("%w: turn id is too long", ErrInvalid)
	}
	if strings.TrimSpace(record.Capability) == "" || len(record.Capability) > maxCapability {
		return fmt.Errorf("%w: invalid capability", ErrInvalid)
	}
	if record.Sequence < 0 {
		return fmt.Errorf("%w: sequence must not be negative", ErrInvalid)
	}
	if len(record.Provider) > maxProviderLen || len(record.Model) > maxModelLen {
		return fmt.Errorf("%w: provider or model is too long", ErrInvalid)
	}
	for _, raw := range []json.RawMessage{record.RequestJSON, record.ResponseJSON, record.ReplayJSON} {
		if len(raw) == 0 {
			continue
		}
		if len(raw) > maxJSONBytes || !json.Valid(raw) {
			return fmt.Errorf("%w: private model payload must be valid JSON under %d bytes", ErrInvalid, maxJSONBytes)
		}
	}
	if len(record.ToolCalls) > maxToolCalls {
		return fmt.Errorf("%w: too many tool calls", ErrInvalid)
	}
	for i, call := range record.ToolCalls {
		if strings.TrimSpace(call.Tool) == "" || len(call.Tool) > maxToolNameLen {
			return fmt.Errorf("%w: tool call %d has invalid name", ErrInvalid, i)
		}
		if _, err := NormalizeStatus(call.Status); err != nil {
			return fmt.Errorf("%w: tool call %d: %w", ErrInvalid, i, err)
		}
		for _, raw := range []json.RawMessage{call.Arguments, call.Result} {
			if len(raw) == 0 {
				continue
			}
			if len(raw) > maxJSONBytes || !json.Valid(raw) {
				return fmt.Errorf("%w: tool call %d payload must be valid JSON under %d bytes", ErrInvalid, i, maxJSONBytes)
			}
		}
	}
	return nil
}

// ValidateSnapshot checks a snapshot before it is stored.
func ValidateSnapshot(snapshot Snapshot) error {
	if strings.TrimSpace(snapshot.StudentID) == "" || len(snapshot.StudentID) > maxStudentIDLen {
		return fmt.Errorf("%w: invalid student id", ErrInvalid)
	}
	if len(snapshot.TurnID) > maxTurnIDLen {
		return fmt.Errorf("%w: turn id is too long", ErrInvalid)
	}
	if strings.TrimSpace(snapshot.Name) == "" || len(snapshot.Name) > maxSnapshotName {
		return fmt.Errorf("%w: invalid snapshot name", ErrInvalid)
	}
	if snapshot.Revision < 0 {
		return fmt.Errorf("%w: revision must not be negative", ErrInvalid)
	}
	if len(snapshot.Content) > maxJSONBytes || !json.Valid(snapshot.Content) {
		return fmt.Errorf("%w: snapshot content must be valid JSON under %d bytes", ErrInvalid, maxJSONBytes)
	}
	return nil
}

// PublicProjection returns only allowlisted metadata for a private model turn
// and its tool calls. Arguments, results, prompts, responses and hidden tool
// calls are never included.
func PublicProjection(turn *ModelTurn, calls []*ToolCall) PublicTurn {
	if turn == nil {
		return PublicTurn{}
	}
	public := PublicTurn{
		ID:         turn.ID,
		TurnID:     turn.TurnID,
		Capability: turn.Capability,
		Sequence:   turn.Sequence,
		CreatedAt:  turn.CreatedAt,
	}
	for _, call := range calls {
		if call == nil || call.Hidden {
			continue
		}
		public.ToolCalls = append(public.ToolCalls, PublicToolCall{
			Ordinal: call.Ordinal,
			Tool:    call.ToolName,
			Status:  call.Status,
		})
	}
	return public
}

// PublicJSON is the serialized allowlisted projection stored with each turn.
func PublicJSON(turn *ModelTurn, calls []*ToolCall) (json.RawMessage, error) {
	encoded, err := json.Marshal(PublicProjection(turn, calls))
	if err != nil {
		return nil, fmt.Errorf("modelhistory: public projection: %w", err)
	}
	return json.RawMessage(encoded), nil
}

// RedactArguments masks credential-shaped argument keys recursively. It is used
// before any private tool arguments could be considered for a broader surface;
// the public projection omits arguments entirely.
func RedactArguments(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return json.RawMessage(`{"redacted":"[invalid]"}`)
	}
	redacted := redactValue(value)
	encoded, err := json.Marshal(redacted)
	if err != nil {
		return json.RawMessage(`{"redacted":"[error]"}`)
	}
	return json.RawMessage(encoded)
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			if sensitiveKey(key) {
				out[key] = "[redacted]"
				continue
			}
			out[key] = redactValue(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = redactValue(item)
		}
		return out
	default:
		return value
	}
}

func sensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "key" {
		return true
	}
	for _, needle := range []string{"token", "secret", "password", "passwd", "authorization", "credential", "cookie", "apikey", "api_key", "private_key"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// ListLimit applies the public list bound.
func ListLimit(limit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	if limit > maxListLimit {
		return maxListLimit
	}
	return limit
}
