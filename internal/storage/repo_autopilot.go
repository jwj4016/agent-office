package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"agent-office/internal/domain"
)

// holdTime is sortable as text, unlike RFC3339Nano's trimmed fractions.
const holdTime = "2006-01-02T15:04:05Z"

func holdNow() string { return time.Now().UTC().Format(holdTime) }

// ProviderHold says a connection waits for its provider's limit to reset.
type ProviderHold struct {
	ConnectionID string `json:"connectionId"`
	Name         string `json:"name"`
	Reason       string `json:"reason"`
	Until        string `json:"until"`
}

// HoldProvider stops new AI work on a connection until a time.
func (db *DB) HoldProvider(ctx context.Context, connectionID, reason string, until time.Time) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO provider_holds (connection_id, reason, until, created_at) VALUES (?, ?, ?, ?)
			ON CONFLICT(connection_id) DO UPDATE SET reason = excluded.reason, until = excluded.until, created_at = excluded.created_at`,
			connectionID, reason, until.UTC().Format(holdTime), Now())
		return err
	})
}

// ProviderHoldReason says why a connection may not start work now, or "".
func (db *DB) ProviderHoldReason(ctx context.Context, connectionID string) (string, error) {
	var until string
	err := db.sql.QueryRowContext(ctx, `SELECT until FROM provider_holds WHERE connection_id = ? AND until > ?`, connectionID, holdNow()).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	at, err := time.Parse(holdTime, until)
	if err != nil {
		return "", err
	}
	return "AI 사용 한도에 닿아 " + at.Local().Format("1월 2일 15:04") + "까지 기다린 뒤 자동으로 이어갑니다", nil
}

// ProviderHolds lists the connections waiting for a limit to reset.
func (db *DB) ProviderHolds(ctx context.Context) ([]ProviderHold, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT h.connection_id, COALESCE(c.name, ''), h.reason, h.until FROM provider_holds h
		LEFT JOIN provider_connections c ON c.id = h.connection_id WHERE h.until > ? ORDER BY h.until`, holdNow())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProviderHold{}
	for rows.Next() {
		var h ProviderHold
		if err := rows.Scan(&h.ConnectionID, &h.Name, &h.Reason, &h.Until); err != nil {
			return out, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// RequeueAIJobAfterLimit returns a job cut off by a usage limit to the
// queue without spending one of its attempts.
func (db *DB) RequeueAIJobAfterLimit(ctx context.Context, id string) error {
	if err := db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE work_ai_jobs SET max_attempts = max_attempts + 1 WHERE id = ?`, id)
		return err
	}); err != nil {
		return err
	}
	return db.FinishAIJob(ctx, id, JobPending, nil, "", "")
}

// GiveRequestAnotherAttempt keeps a usage limit from counting against a
// request's attempts.
func (db *DB) GiveRequestAnotherAttempt(ctx context.Context, id string) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE requests SET max_attempts = max_attempts + 1 WHERE id = ?`, id)
		return err
	})
}

// ---- 끝까지 맡기기 ----

// AutopilotAuthor is who the app records as closing work a request left
// to run on its own.
const AutopilotAuthor = "autopilot"

// EventAutopilotDecided records one thing decided in the person's place.
const EventAutopilotDecided = "autopilot.decided"

func autopilotOf(raw string) domain.Autopilot {
	var a domain.Autopilot
	json.Unmarshal([]byte(raw), &a)
	return a
}

func requestAutopilotTx(ctx context.Context, q queryer, requestID string) (domain.Autopilot, error) {
	if requestID == "" {
		return domain.Autopilot{}, nil
	}
	var raw string
	err := q.QueryRowContext(ctx, `SELECT autopilot FROM requests WHERE id = ?`, requestID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Autopilot{}, nil
	}
	return autopilotOf(raw), err
}

// RunAutopilot is the setting of the request a run's work came from.
func RunAutopilot(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, runID string) (domain.Autopilot, string, error) {
	var raw, requestID string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(q.autopilot, '{}'), COALESCE(q.id, '') FROM runs r JOIN work_items w ON w.id = r.work_item_id
		LEFT JOIN requests q ON q.id = w.origin_request_id WHERE r.id = ?`, runID).Scan(&raw, &requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Autopilot{}, "", nil
	}
	return autopilotOf(raw), requestID, err
}

// WorkAutopilot is the setting of the request a work item came from.
func (db *DB) WorkAutopilot(ctx context.Context, workItemID string) (domain.Autopilot, string, error) {
	var raw, requestID string
	err := db.sql.QueryRowContext(ctx, `SELECT COALESCE(q.autopilot, '{}'), COALESCE(q.id, '') FROM work_items w
		LEFT JOIN requests q ON q.id = w.origin_request_id WHERE w.id = ?`, workItemID).Scan(&raw, &requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Autopilot{}, "", nil
	}
	return autopilotOf(raw), requestID, err
}

// AutopilotUsage sums what the work of a request has used so far.
func (db *DB) AutopilotUsage(ctx context.Context, requestID string) (int64, float64, error) {
	const work = `(SELECT id FROM work_items WHERE origin_request_id = ?)`
	var tokens int64
	var cost float64
	err := db.sql.QueryRowContext(ctx, `SELECT COALESCE(SUM(input_tokens + output_tokens), 0), COALESCE(SUM(cost_usd), 0) FROM ai_calls
		WHERE (run_id <> '' AND run_id IN (SELECT id FROM runs WHERE work_item_id IN `+work+`))
		OR (job_id <> '' AND (job_id IN (SELECT id FROM work_ai_jobs WHERE work_item_id IN `+work+`)
			OR job_id IN (SELECT id FROM autopilot_checks WHERE work_item_id IN `+work+`)))`,
		requestID, requestID, requestID).Scan(&tokens, &cost)
	return tokens, cost, err
}

// AutopilotDecision is one thing the app decided in the person's place.
type AutopilotDecision struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	At     string `json:"at"`
}

// AddAutopilotDecision records a decision outside another change.
func (db *DB) AddAutopilotDecision(ctx context.Context, projectID, requestID, kind, detail string) error {
	_, err := db.Change(ctx, func(c *Change) error {
		return c.Emit(projectID, "", "", EventAutopilotDecided, AutopilotPayload(requestID, kind, detail))
	})
	return err
}

// AutopilotPayload is the event payload of a decision.
func AutopilotPayload(requestID, kind, detail string) map[string]string {
	return map[string]string{"requestId": requestID, "kind": kind, "detail": detail}
}

// AutopilotLog lists what was decided for a request, oldest first.
func (db *DB) AutopilotLog(ctx context.Context, projectID, requestID string) ([]AutopilotDecision, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT json_extract(payload, '$.kind'), json_extract(payload, '$.detail'), created_at FROM execution_events
		WHERE project_id = ? AND kind = ? AND json_extract(payload, '$.requestId') = ? ORDER BY sequence`, projectID, EventAutopilotDecided, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutopilotDecision{}
	for rows.Next() {
		var d AutopilotDecision
		if err := rows.Scan(&d.Kind, &d.Detail, &d.At); err != nil {
			return out, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CompleteAutopilotWork closes work a separate AI found finished. It does
// not start other departments' judgments: a request left to run alone
// must not spend more than it was given.
func (db *DB) CompleteAutopilotWork(ctx context.Context, projectID, id, reason string) error {
	_, err := db.Change(ctx, func(c *Change) error {
		if err := writableProjectTx(ctx, c.Tx, projectID); err != nil {
			return err
		}
		cur, err := workTx(ctx, c.Tx, projectID, id)
		if err != nil {
			return err
		}
		return setWorkStatusTx(ctx, c, cur, domain.WorkDone, reason, AutopilotAuthor)
	})
	return err
}

// Check states.
const (
	CheckPending = "pending"
	CheckWorking = "working"
	CheckPassed  = "passed"
	CheckFailed  = "failed"
	CheckError   = "error"
)

// maxCheckAttempts bounds retries of a check whose call keeps failing.
const maxCheckAttempts = 3

// AutopilotCheck is one finished run being checked.
type AutopilotCheck struct {
	ID, ProjectID, WorkItemID, RunID, AssignmentID, ConnectionID, Model string
	Status, Reason, Fixes                                               string
	Attempts                                                            int
}

const checkCols = `id, project_id, work_item_id, run_id, assignment_id, connection_id, model, status, reason, fixes, attempts`

func scanCheck(row *sql.Row) (AutopilotCheck, bool, error) {
	var k AutopilotCheck
	err := row.Scan(&k.ID, &k.ProjectID, &k.WorkItemID, &k.RunID, &k.AssignmentID, &k.ConnectionID, &k.Model, &k.Status, &k.Reason, &k.Fixes, &k.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return k, false, nil
	}
	return k, err == nil, err
}

// RunCheck reads the check of a run.
func (db *DB) RunCheck(ctx context.Context, runID string) (AutopilotCheck, bool, error) {
	return scanCheck(db.sql.QueryRowContext(ctx, `SELECT `+checkCols+` FROM autopilot_checks WHERE run_id = ?`, runID))
}

// CreateCheck queues the check of a run, once.
func (db *DB) CreateCheck(ctx context.Context, k AutopilotCheck) error {
	now := Now()
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO autopilot_checks (id, project_id, work_item_id, run_id, assignment_id, connection_id, model, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(run_id) DO NOTHING`,
			NewID("chk"), k.ProjectID, k.WorkItemID, k.RunID, k.AssignmentID, k.ConnectionID, k.Model, now, now)
		return err
	})
}

// NextCheck claims the oldest check whose connection may work now.
func (db *DB) NextCheck(ctx context.Context) (AutopilotCheck, bool, error) {
	var k AutopilotCheck
	found := false
	err := db.Write(ctx, func(tx *sql.Tx) error {
		var err error
		row := tx.QueryRowContext(ctx, `SELECT `+checkCols+` FROM autopilot_checks WHERE status = 'pending'
			AND connection_id NOT IN (SELECT connection_id FROM provider_holds WHERE until > ?) ORDER BY created_at, rowid LIMIT 1`, holdNow())
		if k, found, err = scanCheck(row); err != nil || !found {
			return err
		}
		k.Attempts++
		k.Status = CheckWorking
		_, err = tx.ExecContext(ctx, `UPDATE autopilot_checks SET status = 'working', attempts = ?, updated_at = ? WHERE id = ?`, k.Attempts, Now(), k.ID)
		return err
	})
	return k, found, err
}

// FinishCheck stores a verdict and tells the auto starter's event stream.
func (db *DB) FinishCheck(ctx context.Context, k AutopilotCheck, status, reason, fixes string) error {
	_, err := db.Change(ctx, func(c *Change) error {
		if _, err := c.Tx.ExecContext(ctx, `UPDATE autopilot_checks SET status = ?, reason = ?, fixes = ?, updated_at = ? WHERE id = ?`, status, reason, fixes, Now(), k.ID); err != nil {
			return err
		}
		return c.Emit(k.ProjectID, "", "", "autopilot.checked", map[string]string{"workItemId": k.WorkItemID, "status": status})
	})
	return err
}

// RetryCheck returns a check to the queue; limitHit spends no attempt.
// Past its attempts it ends in error, for a person.
func (db *DB) RetryCheck(ctx context.Context, k AutopilotCheck, errText string, limitHit bool) error {
	if !limitHit && k.Attempts >= maxCheckAttempts {
		return db.FinishCheck(ctx, k, CheckError, errText, "")
	}
	attempts := k.Attempts
	if limitHit {
		attempts--
	}
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE autopilot_checks SET status = 'pending', attempts = ?, updated_at = ? WHERE id = ?`, attempts, Now(), k.ID)
		return err
	})
}

// RecoverChecks returns checks a previous stop cut off to the queue.
func (db *DB) RecoverChecks(ctx context.Context) error {
	return db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE autopilot_checks SET status = 'pending', updated_at = ? WHERE status = 'working'`, Now())
		return err
	})
}
