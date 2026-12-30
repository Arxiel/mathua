// Package memory holds the validation and deterministic rules for optional
// persistent AI memory. Memory is separate from mastery evidence: it never
// changes progress, XP, review scheduling or grading. It is off until the
// learner explicitly enables it.
package memory

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxContentRunes = 2000
	MaxKeyRunes     = 128
	MaxMemories     = 100
	MaxReasonRunes  = 200
)

const (
	KindPreference = "preference"
	KindGoal       = "goal"
	KindBackground = "background"
	KindNote       = "note"
)

const (
	SensitivityNormal    = "normal"
	SensitivitySensitive = "sensitive"
)

const (
	SourceLearner      = "learner"
	SourceConsolidated = "consolidated"
)

const (
	ChangeCreate      = "create"
	ChangeUpdate      = "update"
	ChangeForget      = "forget"
	ChangeConsolidate = "consolidate"
)

var (
	ErrInvalid  = errors.New("memory: invalid")
	ErrNotFound = errors.New("memory: not found")
	ErrLimit    = errors.New("memory: limit reached")
)

// Preference is the learner's opt-in setting. A missing row means disabled.
type Preference struct {
	StudentID string    `json:"-"`
	Enabled   bool      `json:"enabled"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Memory is one stored learner fact. StudentID is private and never appears
// in public JSON.
type Memory struct {
	ID          string    `json:"id"`
	StudentID   string    `json:"-"`
	Kind        string    `json:"kind"`
	Key         string    `json:"key,omitempty"`
	Content     string    `json:"content"`
	Sensitivity string    `json:"sensitivity"`
	Source      string    `json:"source"`
	Version     int       `json:"version"`
	Forgotten   bool      `json:"forgotten"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Revision is one immutable change to a memory. The latest content is also
// stored on the memory row; revisions make edits and forgetting auditable.
type Revision struct {
	ID        string    `json:"id"`
	StudentID string    `json:"-"`
	MemoryID  string    `json:"memory_id"`
	Version   int       `json:"version"`
	Change    string    `json:"change"`
	Content   string    `json:"content"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

var secretPattern = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]{8,}|api[_ -]?key\s*[:=]|bearer\s+[a-z0-9._-]{8,}|password\s*[:=]|passwd\s*[:=]|secret\s*[:=]|token\s*[:=]|private key|begin [a-z ]*private key)`)
var answerKeyPattern = regexp.MustCompile(`(?i)(expected[_ -]?answer|answer[_ -]?key|correct[_ -]?answer|ground[_ -]?truth)`)

// NewID returns a random memory revision identifier.
func NewID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "mem_" + time.Now().UTC().Format("150405.000000000")
	}
	return "mem_" + hex.EncodeToString(b[:])
}

// NormalizeContent trims surrounding whitespace and validates one memory.
func NormalizeContent(content string) (string, error) {
	if !utf8.ValidString(content) {
		return "", ErrInvalid
	}
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > MaxContentRunes {
		return "", ErrInvalid
	}
	for _, r := range content {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return "", ErrInvalid
		}
	}
	if ContainsSecret(content) || ContainsAnswerKey(content) {
		return "", ErrInvalid
	}
	return content, nil
}

// ValidateMeta checks kind, key and sensitivity.
func ValidateMeta(kind, key, sensitivity string) (string, string, error) {
	kind = strings.TrimSpace(kind)
	switch kind {
	case KindPreference, KindGoal, KindBackground, KindNote:
	default:
		return "", "", ErrInvalid
	}
	key = strings.TrimSpace(key)
	if utf8.RuneCountInString(key) > MaxKeyRunes || strings.ContainsAny(key, "\r\n\t") {
		return "", "", ErrInvalid
	}
	sensitivity = strings.TrimSpace(sensitivity)
	if sensitivity == "" {
		sensitivity = SensitivityNormal
	}
	if sensitivity != SensitivityNormal && sensitivity != SensitivitySensitive {
		return "", "", ErrInvalid
	}
	return kind, key, nil
}

// ValidateMemory validates all learner-provided fields.
func ValidateMemory(kind, key, content, sensitivity string) (string, string, string, string, error) {
	kind, key, err := ValidateMeta(kind, key, sensitivity)
	if err != nil {
		return "", "", "", "", err
	}
	content, err = NormalizeContent(content)
	if err != nil {
		return "", "", "", "", err
	}
	if sensitivity == "" {
		sensitivity = SensitivityNormal
	}
	return kind, key, content, sensitivity, nil
}

// ContainsSecret reports whether text looks like a credential or secret.
func ContainsSecret(text string) bool { return secretPattern.MatchString(text) }

// ContainsAnswerKey reports whether text asks to store a grading answer key.
func ContainsAnswerKey(text string) bool { return answerKeyPattern.MatchString(text) }

// NormalizeReason bounds a revision reason.
func NormalizeReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > MaxReasonRunes {
		runes := []rune(reason)
		reason = string(runes[:MaxReasonRunes])
	}
	return reason
}

// DuplicateKey is the deterministic grouping key used by consolidation. Two
// active memories of the same kind with the same normalized content are
// duplicates.
func DuplicateKey(kind, content string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(content)))
	return strings.TrimSpace(kind) + "\x00" + strings.Join(fields, " ")
}

// DuplicateIDs returns ids to forget and the surviving id for each duplicate
// group, given active memories in stable order. The first id in each group is
// kept. It is deterministic and idempotent.
func DuplicateIDs(memories []*Memory) map[string]string {
	seen := make(map[string]string)
	drop := make(map[string]string)
	for _, m := range memories {
		if m == nil || m.Forgotten {
			continue
		}
		key := DuplicateKey(m.Kind, m.Content)
		if keep, ok := seen[key]; ok {
			if m.ID != keep {
				drop[m.ID] = keep
			}
			continue
		}
		seen[key] = m.ID
	}
	return drop
}
