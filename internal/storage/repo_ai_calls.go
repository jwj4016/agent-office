package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"agent-office/internal/providers"
)

// AICall is one recorded provider call, without its text.
type AICall struct {
	Sequence         int64    `json:"sequence"`
	ID               string   `json:"id"`
	ProjectID        string   `json:"projectId"`
	Kind             string   `json:"kind"`
	Title            string   `json:"title"`
	RunID            string   `json:"runId"`
	StepAttemptID    string   `json:"stepAttemptId"`
	JobID            string   `json:"jobId"`
	Provider         string   `json:"provider"`
	Model            string   `json:"model"`
	Status           string   `json:"status"`
	Error            string   `json:"error"`
	PromptChars      int      `json:"promptChars"`
	InstructionChars int      `json:"instructionChars"`
	InputTokens      int64    `json:"inputTokens"`
	OutputTokens     int64    `json:"outputTokens"`
	CostUSD          *float64 `json:"costUsd"`
	StartedAt        string   `json:"startedAt"`
	EndedAt          string   `json:"endedAt"`
}

// AICallDetail adds what was sent.
type AICallDetail struct {
	AICall
	Instructions string          `json:"instructions"`
	Prompt       string          `json:"prompt"`
	Context      json.RawMessage `json:"context"`
}

// AICallPage is the newest page of calls before a sequence.
type AICallPage struct {
	Calls   []AICall `json:"calls"`
	HasMore bool     `json:"hasMore"`
}

const aiCallPageSize = 100

const aiCallCols = `sequence, id, COALESCE(project_id, ''), kind, title, run_id, step_attempt_id, job_id, provider, model, status, error,
	length(prompt), length(instructions), input_tokens, output_tokens, cost_usd, started_at, COALESCE(ended_at, '')`

func scanAICall(scan func(...any) error, extra ...any) (AICall, error) {
	var c AICall
	var cost sql.NullFloat64
	dest := append([]any{&c.Sequence, &c.ID, &c.ProjectID, &c.Kind, &c.Title, &c.RunID, &c.StepAttemptID, &c.JobID, &c.Provider, &c.Model, &c.Status, &c.Error,
		&c.PromptChars, &c.InstructionChars, &c.InputTokens, &c.OutputTokens, &cost, &c.StartedAt, &c.EndedAt}, extra...)
	if err := scan(dest...); err != nil {
		return c, err
	}
	if cost.Valid {
		c.CostUSD = &cost.Float64
	}
	return c, nil
}

// StartCall stores what is about to be sent (providers.CallRecorder).
func (db *DB) StartCall(ctx context.Context, c providers.CallRecord) (string, error) {
	id := NewID("call")
	details := string(c.Context)
	if details == "" {
		details = "{}"
	}
	var project any
	if c.ProjectID != "" {
		project = c.ProjectID
	}
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO ai_calls (id, project_id, kind, title, run_id, step_attempt_id, job_id, provider, model, instructions, prompt, context, started_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, project, c.Kind, c.Title, c.RunID, c.StepAttemptID, c.JobID, c.Provider, c.Model, c.Instructions, c.Prompt, details, Now())
		return err
	})
	return id, err
}

// FinishCall stores how a call ended (providers.CallRecorder). The model
// the provider says it used replaces the one that was asked for.
func (db *DB) FinishCall(ctx context.Context, id string, r providers.CallResult) error {
	var cost any
	if r.CostUSD != nil {
		cost = *r.CostUSD
	}
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ai_calls SET status = ?, error = ?, model = CASE WHEN ? <> '' THEN ? ELSE model END,
			input_tokens = ?, output_tokens = ?, cost_usd = ?, ended_at = ? WHERE id = ?`,
			r.Status, r.Error, r.Model, r.Model, r.InputTokens, r.OutputTokens, cost, Now(), id)
		return err
	})
}

// RecoverAICalls ends calls a previous stop cut off.
func (db *DB) RecoverAICalls(ctx context.Context) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE ai_calls SET status = 'interrupted', error = '앱이 다시 시작되어 중단되었습니다', ended_at = ? WHERE status = 'working'`, Now())
		return err
	})
}

// AICalls lists a service's calls, newest first; an empty projectID lists
// the company's own.
func (db *DB) AICalls(ctx context.Context, projectID string, before int64) (AICallPage, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT `+aiCallCols+` FROM ai_calls
		WHERE COALESCE(project_id, '') = ? AND (? = 0 OR sequence < ?) ORDER BY sequence DESC LIMIT ?`, projectID, before, before, aiCallPageSize+1)
	if err != nil {
		return AICallPage{}, err
	}
	defer rows.Close()
	page := AICallPage{Calls: []AICall{}}
	for rows.Next() {
		c, err := scanAICall(rows.Scan)
		if err != nil {
			return page, err
		}
		page.Calls = append(page.Calls, c)
	}
	if len(page.Calls) > aiCallPageSize {
		page.HasMore, page.Calls = true, page.Calls[:aiCallPageSize]
	}
	return page, rows.Err()
}

// AICallDetail reads one call with its text, inside the given service.
func (db *DB) AICallDetail(ctx context.Context, projectID, id string) (AICallDetail, error) {
	var d AICallDetail
	var raw string
	row := db.sql.QueryRowContext(ctx, `SELECT `+aiCallCols+`, instructions, prompt, context FROM ai_calls WHERE id = ? AND COALESCE(project_id, '') = ?`, id, projectID)
	c, err := scanAICall(row.Scan, &d.Instructions, &d.Prompt, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return d, fmt.Errorf("AI 요청 기록 %q: %w", id, ErrNotInProject)
	}
	if err != nil {
		return d, err
	}
	d.AICall, d.Context = c, json.RawMessage(raw)
	return d, nil
}
