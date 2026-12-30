// Package turns owns durable AI turn state: submission identity, admission,
// public event sequencing, leases, fencing and recovery. It knows no HTTP and
// no model provider; callers supply the execution handler.
package turns

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusLost      = "lost"

	EventStarted      = "turn_started"
	EventThinking     = "thinking"
	EventContent      = "content"
	EventToolCall     = "tool_call"
	EventToolResult   = "tool_result"
	EventSources      = "sources"
	EventResult       = "result"
	EventError        = "error"
	EventTurnFinished = "turn_finished"
	EventUserReply    = "user_reply"

	maxStudentIDLen      = 128
	maxWorkspaceLen      = 128
	maxCapabilityLen     = 64
	maxIdempotencyKeyLen = 128
	maxWorkerLen         = 128
	maxRequestBytes      = 64 << 10
	maxEventBytes        = 64 << 10
	maxErrorLen          = 500
	maxUsageBytes        = 16 << 10
	defaultListLimit     = 50
	maxListLimit         = 200
	defaultEventLimit    = 100
	maxEventLimit        = 200

	turnIDPrefix = "trn_"
)

var (
	ErrNotFound  = errors.New("turns: not found")
	ErrNoTurn    = errors.New("turns: no queued turn")
	ErrInvalid   = errors.New("turns: invalid")
	ErrConflict  = errors.New("turns: conflict")
	ErrState     = errors.New("turns: invalid state")
	ErrLeaseLost = errors.New("turns: lease lost")
)

var eventKinds = map[string]bool{
	EventStarted:      true,
	EventThinking:     true,
	EventContent:      true,
	EventToolCall:     true,
	EventToolResult:   true,
	EventSources:      true,
	EventResult:       true,
	EventError:        true,
	EventTurnFinished: true,
	EventUserReply:    true,
}

// Turn is one durable capability execution. RequestJSON is private input kept
// for the worker and is never part of the public JSON view.
type Turn struct {
	ID              string    `json:"id"`
	StudentID       string    `json:"-"`
	WorkspaceID     string    `json:"workspace_id,omitempty"`
	Capability      string    `json:"capability"`
	RequestDigest   string    `json:"-"`
	RequestJSON     []byte    `json:"-"`
	Status          string    `json:"status"`
	Attempts        int       `json:"attempts"`
	FencingToken    int64     `json:"-"`
	Worker          string    `json:"-"`
	LeaseUntil      time.Time `json:"-"`
	CancelRequested bool      `json:"cancel_requested"`
	Error           string    `json:"error,omitempty"`
	UsageJSON       string    `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	FinishedAt      time.Time `json:"finished_at"`
}

// Event is one allowlisted public event in a turn's persisted stream.
type Event struct {
	TurnID    string          `json:"turn_id"`
	Seq       int64           `json:"seq"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

// CreateRequest asks to admit a turn. A nonempty IdempotencyKey binds the key
// to the request digest within one student and capability scope.
type CreateRequest struct {
	StudentID      string
	WorkspaceID    string
	Capability     string
	IdempotencyKey string
	RequestJSON    []byte
}

// Store is the durable boundary for turns. ClaimTurn must atomically lease one
// queued turn and increment its fencing token. Every worker write must present
// the current worker and fencing token or return ErrLeaseLost.
type Store interface {
	CreateTurn(ctx context.Context, req CreateRequest, now time.Time) (*Turn, bool, error)
	GetTurn(ctx context.Context, studentID, turnID string) (*Turn, error)
	ListTurns(ctx context.Context, studentID string, limit int) ([]*Turn, error)
	ClaimTurn(ctx context.Context, worker string, now time.Time, lease time.Duration) (*Turn, error)
	AppendEvent(ctx context.Context, turnID, worker string, fencingToken int64, kind string, payload []byte, now time.Time) (*Event, error)
	FinishTurn(ctx context.Context, turnID, worker string, fencingToken int64, status, errMsg, usageJSON string, now time.Time) (*Turn, error)
	RequestCancel(ctx context.Context, studentID, turnID string, now time.Time) (*Turn, error)
	CheckLease(ctx context.Context, turnID, worker string, fencingToken int64, now time.Time) (cancelRequested bool, err error)
	SubmitReply(ctx context.Context, studentID, turnID string, payload []byte, now time.Time) (*Event, error)
	ListEvents(ctx context.Context, studentID, turnID string, after int64, limit int) ([]*Event, error)
	Reap(ctx context.Context, now time.Time) (int, error)
}

// Digest returns the lowercase SHA-256 hex digest of the exact request bytes.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// NewTurnID returns a prefixed random identifier.
func NewTurnID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("turns: id: %w", err)
	}
	return turnIDPrefix + hex.EncodeToString(buf[:]), nil
}

// ValidStatus reports whether status is a turn state.
func ValidStatus(status string) bool {
	switch status {
	case StatusQueued, StatusRunning, StatusCompleted, StatusFailed, StatusCancelled, StatusLost:
		return true
	default:
		return false
	}
}

// TerminalStatus reports whether status ends a turn.
func TerminalStatus(status string) bool {
	switch status {
	case StatusCompleted, StatusFailed, StatusCancelled, StatusLost:
		return true
	default:
		return false
	}
}

// ValidateCreate checks admission fields. It does not compute the digest.
func ValidateCreate(req CreateRequest) error {
	if err := validIdentifier("student id", req.StudentID, maxStudentIDLen); err != nil {
		return err
	}
	if req.WorkspaceID != "" {
		if err := validIdentifier("workspace id", req.WorkspaceID, maxWorkspaceLen); err != nil {
			return err
		}
	}
	if err := validIdentifier("capability", req.Capability, maxCapabilityLen); err != nil {
		return err
	}
	if req.IdempotencyKey != "" {
		if err := validIdentifier("idempotency key", req.IdempotencyKey, maxIdempotencyKeyLen); err != nil {
			return err
		}
	}
	if len(req.RequestJSON) == 0 {
		return fmt.Errorf("%w: request is empty", ErrInvalid)
	}
	if len(req.RequestJSON) > maxRequestBytes {
		return fmt.Errorf("%w: request is too large", ErrInvalid)
	}
	if !json.Valid(req.RequestJSON) {
		return fmt.Errorf("%w: request is not JSON", ErrInvalid)
	}
	return nil
}

// ValidateWorker checks a worker identifier for lease calls.
func ValidateWorker(worker string) error {
	return validIdentifier("worker", worker, maxWorkerLen)
}

// ValidateCapability checks a capability identifier.
func ValidateCapability(capability string) error {
	return validIdentifier("capability", capability, maxCapabilityLen)
}

// ValidateTurnID checks a turn identifier shape.
func ValidateTurnID(id string) error {
	if !strings.HasPrefix(id, turnIDPrefix) || len(id) <= len(turnIDPrefix) || len(id) > 64 {
		return fmt.Errorf("%w: turn id", ErrInvalid)
	}
	return validIdentifier("turn id", id, 64)
}

// NormalizeEvent validates an event kind and payload, returning a stored JSON
// payload. An empty payload becomes an empty JSON object.
func NormalizeEvent(kind string, payload []byte) ([]byte, error) {
	if !eventKinds[kind] {
		return nil, fmt.Errorf("%w: event kind", ErrInvalid)
	}
	if len(payload) > maxEventBytes {
		return nil, fmt.Errorf("%w: event is too large", ErrInvalid)
	}
	if len(payload) == 0 {
		return []byte("{}"), nil
	}
	if !json.Valid(payload) {
		return nil, fmt.Errorf("%w: event is not JSON", ErrInvalid)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil || object == nil {
		return nil, fmt.Errorf("%w: event payload must be a JSON object", ErrInvalid)
	}
	return payload, nil
}

// ValidEventKind reports whether kind is allowlisted.
func ValidEventKind(kind string) bool {
	return eventKinds[kind]
}

// ValidateFinish checks a worker terminal status and its optional error and
// usage payloads.
func ValidateFinish(status, errMsg, usageJSON string) error {
	switch status {
	case StatusCompleted, StatusFailed, StatusCancelled, StatusLost:
	default:
		return fmt.Errorf("%w: finish status", ErrInvalid)
	}
	if len(errMsg) > len(CleanError(errMsg)) && len(CleanError(errMsg)) > maxErrorLen {
		return fmt.Errorf("%w: error is too long", ErrInvalid)
	}
	if len(errMsg) > maxErrorLen*4 {
		return fmt.Errorf("%w: error is too long", ErrInvalid)
	}
	if usageJSON != "" {
		if len(usageJSON) > maxUsageBytes {
			return fmt.Errorf("%w: usage is too large", ErrInvalid)
		}
		if !json.Valid([]byte(usageJSON)) {
			return fmt.Errorf("%w: usage is not JSON", ErrInvalid)
		}
	}
	return nil
}

// ValidateUsage checks a usage JSON payload.
func ValidateUsage(usageJSON string) error {
	if usageJSON == "" {
		return nil
	}
	if len(usageJSON) > maxUsageBytes {
		return fmt.Errorf("%w: usage is too large", ErrInvalid)
	}
	if !json.Valid([]byte(usageJSON)) {
		return fmt.Errorf("%w: usage is not JSON", ErrInvalid)
	}
	return nil
}

// CleanError removes control characters, collapses whitespace and bounds the
// stored error text.
func CleanError(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxErrorLen {
		s = s[:maxErrorLen]
	}
	return strings.TrimSpace(s)
}

// ListLimit bounds a turn listing.
func ListLimit(limit int) int {
	if limit <= 0 {
		return defaultListLimit
	}
	if limit > maxListLimit {
		return maxListLimit
	}
	return limit
}

// EventListLimit bounds an event page.
func EventListLimit(limit int) int {
	if limit <= 0 {
		return defaultEventLimit
	}
	if limit > maxEventLimit {
		return maxEventLimit
	}
	return limit
}

func validIdentifier(name, value string, max int) error {
	if value == "" {
		return fmt.Errorf("%w: %s is empty", ErrInvalid, name)
	}
	if len(value) > max {
		return fmt.Errorf("%w: %s is too long", ErrInvalid, name)
	}
	for _, r := range value {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return fmt.Errorf("%w: %s has whitespace", ErrInvalid, name)
		}
	}
	return nil
}
