package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/chuma-beep/mathua/internal/modelhistory"
)

type modelHistoryAccess struct {
	db     *sql.DB
	rebind func(string) string
}

// ModelHistory returns the private model history store.
func (s *SQLiteStore) ModelHistory() modelhistory.Store {
	return &modelHistoryAccess{db: s.db, rebind: rebindQuestion}
}

// ModelHistory returns the private model history store.
func (s *PostgresStore) ModelHistory() modelhistory.Store {
	return &modelHistoryAccess{db: s.db, rebind: rebindDollars}
}

func (m *modelHistoryAccess) Record(ctx context.Context, record modelhistory.Record, now time.Time) (*modelhistory.ModelTurn, error) {
	if err := modelhistory.ValidateRecord(record); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	turnID, err := modelhistory.NewID("ath_")
	if err != nil {
		return nil, err
	}
	turn := &modelhistory.ModelTurn{
		ID:           turnID,
		StudentID:    record.StudentID,
		TurnID:       record.TurnID,
		Capability:   record.Capability,
		Sequence:     record.Sequence,
		Provider:     record.Provider,
		Model:        record.Model,
		RequestJSON:  nonEmptyJSON(record.RequestJSON),
		ResponseJSON: nonEmptyJSON(record.ResponseJSON),
		ReplayJSON:   nonEmptyJSON(record.ReplayJSON),
		CreatedAt:    now,
	}
	calls := make([]*modelhistory.ToolCall, 0, len(record.ToolCalls))
	for i, input := range record.ToolCalls {
		status, err := modelhistory.NormalizeStatus(input.Status)
		if err != nil {
			return nil, err
		}
		callID, err := modelhistory.NewID("atc_")
		if err != nil {
			return nil, err
		}
		calls = append(calls, &modelhistory.ToolCall{
			ID:          callID,
			ModelTurnID: turnID,
			StudentID:   record.StudentID,
			TurnID:      record.TurnID,
			Ordinal:     i,
			ToolName:    input.Tool,
			Arguments:   nonEmptyJSON(input.Arguments),
			Result:      nonEmptyJSON(input.Result),
			Status:      status,
			Hidden:      input.Hidden,
			CreatedAt:   now,
		})
	}
	publicJSON, err := modelhistory.PublicJSON(turn, calls)
	if err != nil {
		return nil, err
	}
	turn.PublicJSON = publicJSON

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, m.rebind(`INSERT INTO ai_model_turns
		(id, student_id, turn_id, capability, sequence, provider, model, request_json, response_json, replay_json, public_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		turn.ID, turn.StudentID, turn.TurnID, turn.Capability, turn.Sequence, turn.Provider, turn.Model,
		[]byte(turn.RequestJSON), []byte(turn.ResponseJSON), []byte(turn.ReplayJSON), string(turn.PublicJSON), now.UnixNano())
	if err != nil {
		return nil, fmt.Errorf("model history turn: %w", err)
	}
	for _, call := range calls {
		_, err = tx.ExecContext(ctx, m.rebind(`INSERT INTO ai_tool_calls
			(id, model_turn_id, student_id, turn_id, ordinal, tool_name, arguments_json, result_json, status, hidden, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			call.ID, call.ModelTurnID, call.StudentID, call.TurnID, call.Ordinal, call.ToolName,
			[]byte(call.Arguments), []byte(call.Result), call.Status, modelHistoryBoolInt(call.Hidden), now.UnixNano())
		if err != nil {
			return nil, fmt.Errorf("model history tool call: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return turn, nil
}

func (m *modelHistoryAccess) ListTurns(ctx context.Context, studentID, turnID string, limit int) ([]*modelhistory.ModelTurn, error) {
	if studentID == "" {
		return nil, nil
	}
	limit = modelhistory.ListLimit(limit)
	query := `SELECT id, student_id, turn_id, capability, sequence, provider, model, request_json, response_json, replay_json, public_json, created_at
		FROM ai_model_turns WHERE student_id = ?`
	args := []any{studentID}
	if turnID != "" {
		query += ` AND turn_id = ?`
		args = append(args, turnID)
	}
	query += ` ORDER BY sequence ASC, created_at ASC LIMIT ?`
	args = append(args, limit)
	rows, err := m.db.QueryContext(ctx, m.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*modelhistory.ModelTurn
	for rows.Next() {
		var turn modelhistory.ModelTurn
		var requestJSON, responseJSON, replayJSON []byte
		var publicJSON string
		var created int64
		if err := rows.Scan(&turn.ID, &turn.StudentID, &turn.TurnID, &turn.Capability, &turn.Sequence, &turn.Provider, &turn.Model,
			&requestJSON, &responseJSON, &replayJSON, &publicJSON, &created); err != nil {
			return nil, err
		}
		turn.RequestJSON = append(json.RawMessage(nil), requestJSON...)
		turn.ResponseJSON = append(json.RawMessage(nil), responseJSON...)
		turn.ReplayJSON = append(json.RawMessage(nil), replayJSON...)
		turn.PublicJSON = json.RawMessage(publicJSON)
		turn.CreatedAt = timeFromNano(created)
		out = append(out, &turn)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *modelHistoryAccess) ListToolCalls(ctx context.Context, studentID, modelTurnID string) ([]*modelhistory.ToolCall, error) {
	if studentID == "" || modelTurnID == "" {
		return nil, nil
	}
	rows, err := m.db.QueryContext(ctx, m.rebind(`SELECT id, model_turn_id, student_id, turn_id, ordinal, tool_name, arguments_json, result_json, status, hidden, created_at
		FROM ai_tool_calls WHERE student_id = ? AND model_turn_id = ? ORDER BY ordinal ASC`), studentID, modelTurnID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*modelhistory.ToolCall
	for rows.Next() {
		var call modelhistory.ToolCall
		var argumentsJSON, resultJSON []byte
		var hidden int
		var created int64
		if err := rows.Scan(&call.ID, &call.ModelTurnID, &call.StudentID, &call.TurnID, &call.Ordinal, &call.ToolName,
			&argumentsJSON, &resultJSON, &call.Status, &hidden, &created); err != nil {
			return nil, err
		}
		call.Arguments = append(json.RawMessage(nil), argumentsJSON...)
		call.Result = append(json.RawMessage(nil), resultJSON...)
		call.Hidden = hidden != 0
		call.CreatedAt = timeFromNano(created)
		out = append(out, &call)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *modelHistoryAccess) SaveSnapshot(ctx context.Context, snapshot modelhistory.Snapshot, now time.Time) (*modelhistory.Snapshot, error) {
	if err := modelhistory.ValidateSnapshot(snapshot); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	now = now.UTC()
	if snapshot.ID == "" {
		id, err := modelhistory.NewID("ahs_")
		if err != nil {
			return nil, err
		}
		snapshot.ID = id
	}
	snapshot.Content = nonEmptyJSON(snapshot.Content)
	snapshot.CreatedAt = now
	_, err := m.db.ExecContext(ctx, m.rebind(`INSERT INTO ai_history_snapshots
		(id, student_id, turn_id, name, revision, content_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`),
		snapshot.ID, snapshot.StudentID, snapshot.TurnID, snapshot.Name, snapshot.Revision, []byte(snapshot.Content), now.UnixNano())
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func (m *modelHistoryAccess) ListSnapshots(ctx context.Context, studentID, turnID string, limit int) ([]*modelhistory.Snapshot, error) {
	if studentID == "" {
		return nil, nil
	}
	limit = modelhistory.ListLimit(limit)
	query := `SELECT id, student_id, turn_id, name, revision, content_json, created_at
		FROM ai_history_snapshots WHERE student_id = ?`
	args := []any{studentID}
	if turnID != "" {
		query += ` AND turn_id = ?`
		args = append(args, turnID)
	}
	query += ` ORDER BY created_at ASC, revision ASC LIMIT ?`
	args = append(args, limit)
	rows, err := m.db.QueryContext(ctx, m.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*modelhistory.Snapshot
	for rows.Next() {
		var snapshot modelhistory.Snapshot
		var content []byte
		var created int64
		if err := rows.Scan(&snapshot.ID, &snapshot.StudentID, &snapshot.TurnID, &snapshot.Name, &snapshot.Revision, &content, &created); err != nil {
			return nil, err
		}
		snapshot.Content = append(json.RawMessage(nil), content...)
		snapshot.CreatedAt = timeFromNano(created)
		out = append(out, &snapshot)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func nonEmptyJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return append(json.RawMessage(nil), raw...)
}

func modelHistoryBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
