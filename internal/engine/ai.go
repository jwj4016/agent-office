package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agent-office/internal/domain"
	"agent-office/internal/providers"
	"agent-office/internal/storage"
	"agent-office/internal/toolpolicy"
)

// outputPath is where a step's output file lives inside the attempt dir.
func outputPath(dir string, o domain.Output) string {
	ext := ".md"
	switch o.Type {
	case domain.OutJSON, domain.OutReport, domain.OutCodeChange:
		ext = ".json"
	case domain.OutFile:
		ext = ""
	case domain.OutDiagram:
		ext = ".html"
	}
	return filepath.Join(dir, "out", o.Key+ext)
}

// workspaceDir is where the provider works: the project's configured
// workspace, or a per-run scratch directory.
func (e *Engine) workspaceDir(st *runState) (string, error) {
	if p := st.version.Policy.WorkspacePath; p != "" {
		return p, nil
	}
	dir := filepath.Join(e.projectDir(st.run.ProjectID), "runs", st.run.ID, "work")
	return dir, os.MkdirAll(dir, 0o700)
}

// providerFor returns a ready provider for an AI assignment, or why not.
func (e *Engine) providerFor(ctx context.Context, snap domain.AssignmentSnapshot) (providers.Provider, error) {
	conn, ok := e.connectionReady(ctx, snap.ConnectionID)
	if !ok {
		return nil, fmt.Errorf("AI 연결이 없거나 확인되지 않았습니다")
	}
	return e.cfg.Providers(conn)
}

// aiRequest builds the start request for attempt a of step n done by
// snap: layered instructions with rework feedback, the prompt with inputs,
// related conversation and workspace, and the output paths. It creates
// the attempt's output folder.
// A step's session stops at these, so one step cannot use up the provider's
// limit. A step of the 2026-11-03 runs took at most 26 calls and $2.82.
const (
	stepMaxTurns     = 40
	stepMaxBudgetUSD = 3.0
)

// autopilotAnswer answers a question when nobody is there to.
const autopilotAnswer = "대표가 자리를 비웠습니다. 합리적인 가정을 정해 계속 진행하고, 정한 가정을 결과물에 적어 주세요."

// maxLimitAttempts bounds re-runs of a step cut off by usage limits.
const maxLimitAttempts = 5

// queueAttemptAfterLimit adds the attempt that runs once the limit resets.
func queueAttemptAfterLimit(ctx context.Context, c *storage.Change, a *activeAttempt, row attemptRow) error {
	if _, err := c.Tx.ExecContext(ctx, `INSERT INTO step_attempts (id, project_id, run_id, step_id, revision_round, attempt, generation, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?)`, storage.NewID("att"), a.projectID, a.runID, row.StepID, row.Round, row.Attempt+1, row.Generation, storage.Now()); err != nil {
		return err
	}
	return c.Emit(a.projectID, a.runID, a.id, "step.retry_requested", map[string]any{"stepId": row.StepID, "attempt": row.Attempt + 1, "reason": "limit"})
}

func truncateText(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func (e *Engine) aiRequest(ctx context.Context, q querier, st *runState, n *domain.Node, snap domain.AssignmentSnapshot, a attemptRow, ws stepWorkspace, askable []domain.AssignmentSnapshot) (providers.StartRequest, error) {
	dir := e.attemptDir(st.run.ProjectID, st.run.ID, a.ID)
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o700); err != nil {
		return providers.StartRequest{}, err
	}
	var manifest []ManifestEntry
	json.Unmarshal(a.InputManifest, &manifest)
	feedback, err := feedbackFor(ctx, q, st, n.ID)
	if err != nil {
		return providers.StartRequest{}, err
	}
	notes, err := stepContext(ctx, q, st, n, manifest, a.ID)
	if err != nil {
		return providers.StartRequest{}, err
	}
	policy := providers.Policy{Sandbox: "workspace-write", AskApproval: true}
	if ws.ReadOnly() {
		policy.Sandbox = "read-only"
	}
	req := providers.StartRequest{
		ProjectID: st.run.ProjectID, RunID: st.run.ID, StepAttemptID: a.ID, StepID: n.ID, Generation: a.Generation,
		Instructions: domain.ComposeInstructions(instructionLayers(snap, n, feedback)),
		Prompt:       buildPrompt(e.cfg.DataDir, st, n, manifest, notes, askable, e.cfg.MaxConsults, ws, dir, e.cfg.Diagram),
		Workspace:    ws.Dir,
		WritableDirs: []string{filepath.Join(dir, "out")},
		Model:        snap.Model,
		Policy:       policy,
	}
	for _, m := range manifest {
		if m.ArtifactID != "" {
			req.InputManifest = append(req.InputManifest, providers.InputRef{Name: m.Name, ArtifactID: m.ArtifactID, Path: filepath.Join(e.cfg.DataDir, m.Path), Hash: m.Hash})
		}
	}
	if req.ReadableDirs, err = e.inputDirs(ctx, q, st.run.ID, manifest); err != nil {
		return providers.StartRequest{}, err
	}
	for _, o := range n.Outputs {
		req.OutputSpec = append(req.OutputSpec, providers.OutputSpec{Key: o.Key, Type: string(o.Type), Required: o.IsRequired() && !(o.Type == domain.OutCodeChange && ws.Kind == WsCode), Schema: o.Schema, Path: outputPath(dir, o)})
	}
	if hasDiagram(n) {
		e.cfg.Diagram.Grant(&req)
	}
	if n.Limits != nil && n.Limits.Timeout != "" {
		req.Limits.Timeout, _ = time.ParseDuration(n.Limits.Timeout)
	}
	req.Limits.MaxTurns, req.Limits.MaxBudgetUSD = stepMaxTurns, stepMaxBudgetUSD
	return req, nil
}

// inputDirs are the folders holding what the step is given to read: its
// input results and the shared documents pinned to the run. The AI reads
// them without asking; writing there stays refused.
func (e *Engine) inputDirs(ctx context.Context, q querier, runID string, manifest []ManifestEntry) ([]string, error) {
	var rels []string
	for _, m := range manifest {
		if m.ArtifactID != "" && m.Path != "" {
			rels = append(rels, m.Path)
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT v.path FROM document_pins p JOIN shared_document_versions v ON v.id = p.version_id
		WHERE p.run_id = ?`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return nil, err
		}
		rels = append(rels, rel)
	}
	var dirs []string
	seen := map[string]bool{}
	for _, rel := range rels {
		dir := filepath.Dir(filepath.Join(e.cfg.DataDir, filepath.FromSlash(rel)))
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	return dirs, rows.Err()
}

// failStart records a provider that could not be started as an ordinary
// step failure, never an engine crash.
func (e *Engine) failStart(ctx context.Context, runID, stepID string, startErr error) error {
	reason := "공급자 시작 실패: " + startErr.Error()
	_, err := e.db.Change(ctx, func(c *storage.Change) error {
		st, err := loadState(ctx, c.Tx, runID)
		if err != nil {
			return err
		}
		if _, err := setAttemptStatus(ctx, c, st, st.attempts[stepID], StFailed, reason, StRunning); err != nil {
			return err
		}
		return saveRunStatus(ctx, c, st)
	})
	return err
}

// failNew records a step that cannot start (no usable connection) as a
// failed attempt with the reason.
func (e *Engine) failNew(ctx context.Context, seen *runState, n *domain.Node, reason error) error {
	_, err := e.createAttempt(ctx, seen, n, StFailed, func(c *storage.Change, st *runState, a attemptRow) error {
		_, err := c.Tx.ExecContext(ctx, `UPDATE step_attempts SET error = ? WHERE id = ?`, reason.Error(), a.ID)
		return err
	})
	return err
}

// startAI creates a running attempt and launches it in the background:
// preparing a worktree can take a while and must not hold up scheduling.
// Caller holds e.mu.
func (e *Engine) startAI(ctx context.Context, seen *runState, n *domain.Node, snap domain.AssignmentSnapshot) error {
	prov, perr := e.providerFor(ctx, snap)
	if perr != nil {
		return e.failNew(ctx, seen, n, perr)
	}
	id, err := e.createAttempt(ctx, seen, n, StRunning, nil)
	if err != nil || id == "" {
		return err
	}
	a := e.newActive(id, seen, n.ID, seen.run.Gens[n.ID].G)
	a.code = isCodeStep(n)
	e.active[id] = a
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.launchAI(a, n, snap, prov)
	}()
	return nil
}

// launchAI prepares the attempt's workspace and request, starts the
// provider and relays its events until it completes.
func (e *Engine) launchAI(a *activeAttempt, n *domain.Node, snap domain.AssignmentSnapshot, prov providers.Provider) {
	ctx := context.Background()
	fail := func(err error) {
		if e.ctx.Err() != nil { // shutting down: start-up recovery marks it interrupted
			e.retire(a)
			return
		}
		if err := e.failStart(ctx, a.runID, n.ID, err); err != nil {
			e.cfg.Logf("engine: attempt %s: %v", a.id, err)
		}
		e.retire(a)
	}
	st, err := loadState(ctx, e.db.Read(), a.runID)
	if err != nil {
		fail(err)
		return
	}
	row, _, err := loadAttempt(ctx, e.db.Read(), a.id)
	if err != nil {
		fail(err)
		return
	}
	if a.isStopped() || !st.isCurrent(row) {
		e.endStopped(ctx, a)
		e.retire(a)
		return
	}
	ws, err := e.prepareWorkspace(ctx, st, n, row)
	if err != nil {
		fail(fmt.Errorf("작업 공간 준비 실패: %w", err))
		return
	}
	var askable []domain.AssignmentSnapshot
	if prov.Capabilities().Question {
		askable = peers(st, n.AssignmentID)
	}
	req, err := e.aiRequest(ctx, e.db.Read(), st, n, snap, row, ws, askable)
	if err != nil {
		fail(err)
		return
	}
	a.mu.Lock()
	a.folders = toolpolicy.Request{Workspace: req.Workspace, Writable: req.WritableDirs, Readable: req.ReadableDirs}
	a.mu.Unlock()
	session, err := prov.Start(providers.WithCallSource(e.ctx, providers.CallSource{Title: n.Title}), req)
	if err != nil {
		fail(err)
		return
	}
	a.setSession(session) // cancels it at once if the attempt was stopped meanwhile
	e.pump(a, n, session)
}

// prepareHumanWorkspace gives a person's task or review a workspace (in a
// Git run: its own worktree for code, a read-only checkout otherwise).
func (e *Engine) prepareHumanWorkspace(runID string, n *domain.Node, attemptID string) {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		ctx := context.Background()
		st, err := loadState(ctx, e.db.Read(), runID)
		if err != nil {
			return
		}
		row, _, err := loadAttempt(ctx, e.db.Read(), attemptID)
		if err != nil || !st.isCurrent(row) {
			return
		}
		if rr, ok := loadRunRepo(ctx, e.db.Read(), runID); !ok || rr.Kind == WsShared {
			if ok {
				e.linkWorkspace(ctx, attemptID, rr.ID)
			}
			return
		}
		if _, err := e.prepareWorkspace(ctx, st, n, row); err != nil {
			e.cfg.Logf("engine: workspace for %s: %v", attemptID, err)
			e.sideEvent(&activeAttempt{id: attemptID, projectID: st.run.ProjectID, runID: runID}, "workspace.failed", map[string]string{"error": err.Error()})
		}
	}()
}

// pump relays one session's events until it completes, then retires the
// attempt from the active set.
func (e *Engine) pump(a *activeAttempt, n *domain.Node, session providers.Session) {
	recorder := storage.NewOutputRecorder(func(text string) error {
		_, err := e.db.Change(context.Background(), func(c *storage.Change) error {
			return c.Emit(a.projectID, a.runID, a.id, "activity.output", providers.TextPayload{Text: text})
		})
		return err
	})
	defer func() {
		if err := recorder.Close(); err != nil {
			e.cfg.Logf("engine: output %s: %v", a.id, err)
		}
	}()
	for ev := range session.Events() {
		if err := recorder.Add(ev); err != nil {
			e.cfg.Logf("engine: output %s: %v", a.id, err)
		}
		if err := e.safeEvent(a, n, ev); err != nil {
			e.cfg.Logf("engine: attempt %s event %s: %v", a.id, ev.Kind, err)
		}
	}
	e.retire(a)
}

// retire removes a finished attempt from the active set.
func (e *Engine) retire(a *activeAttempt) {
	a.stop()
	e.mu.Lock()
	delete(e.active, a.id)
	e.mu.Unlock()
	e.Wake()
}

// safeEvent handles one provider event, turning a panic into an error so
// a malformed event cannot crash the app.
func (e *Engine) safeEvent(a *activeAttempt, n *domain.Node, ev providers.Event) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return e.onEvent(a, n, ev)
}

func (e *Engine) onEvent(a *activeAttempt, n *domain.Node, ev providers.Event) error {
	ctx := context.Background()
	if ev.Kind == providers.KindMessageDelta {
		if e.cfg.Ephemeral != nil {
			e.cfg.Ephemeral(a.projectID, ev)
		}
		return nil
	}
	if ev.Kind == providers.KindCompleted {
		var p providers.CompletedPayload
		json.Unmarshal(ev.Payload, &p)
		return e.complete(ctx, a, n, p)
	}
	var after func() // runs once the change is committed
	_, err := e.db.Change(ctx, func(c *storage.Change) error {
		st, err := loadState(ctx, c.Tx, a.runID)
		if err != nil {
			return err
		}
		row, _, err := loadAttempt(ctx, c.Tx, a.id)
		if err != nil {
			return err
		}
		if !st.isCurrent(row) || !isLive(row.Status) {
			// Late event from a superseded or cancelled attempt: keep it as
			// history only (T11).
			return c.Emit(a.projectID, a.runID, a.id, "provider.late", map[string]any{"kind": ev.Kind, "payload": ev.Payload})
		}
		switch ev.Kind {
		case providers.KindStarted:
			var p providers.StartedPayload
			json.Unmarshal(ev.Payload, &p)
			if _, err := c.Tx.ExecContext(ctx, `UPDATE step_attempts SET provider_session = ? WHERE id = ?`, p.SessionID, a.id); err != nil {
				return err
			}
		case providers.KindApprovalRequest:
			var p providers.RequestPayload
			json.Unmarshal(ev.Payload, &p)
			apr := storage.NewID("apr")
			verdict, err := toolVerdict(ctx, c.Tx, a, p)
			if err != nil {
				return err
			}
			target, _ := json.Marshal(map[string]any{"action": p.Action, "detail": p.Detail, "input": p.Input, "verdict": verdict})
			pilot, requestID, err := storage.RunAutopilot(ctx, c.Tx, a.runID)
			if err != nil {
				return err
			}
			piloted := false
			if _, waivable := verdict.Rules(); !verdict.Allow && pilot.On && waivable {
				piloted = true
			}
			if verdict.Allow || piloted {
				// Safe, or allowed by the service's rules: recorded as
				// approved by the app and answered at once (6th revision).
				reason := "자동 허용: " + verdict.Summary
				if len(verdict.Waived) > 0 {
					reason += " (서비스 규칙: " + strings.Join(verdict.Waived, ", ") + ")"
				}
				if piloted {
					reason = "끝까지 맡기기로 허용: " + verdict.Summary + " — " + verdict.Risks[0].Reason
					if err := c.Emit(a.projectID, a.runID, a.id, storage.EventAutopilotDecided, storage.AutopilotPayload(requestID, "tool", reason+" ("+truncateText(p.Detail, 120)+")")); err != nil {
						return err
					}
				}
				now := storage.Now()
				if _, err := c.Tx.ExecContext(ctx, `INSERT INTO approvals (id, project_id, run_id, step_attempt_id, generation, kind, request_key, target_manifest,
					decision, reason, created_at, decided_at) VALUES (?, ?, ?, ?, ?, 'tool', ?, ?, 'approved', ?, ?, ?)`,
					apr, a.projectID, a.runID, a.id, a.generation, p.RequestID, string(target), reason, now, now); err != nil {
					return err
				}
				requestID := p.RequestID
				after = func() {
					if err := a.respond(context.Background(), providers.Response{RequestID: requestID, Decision: providers.DecisionAccept}); err != nil {
						e.cfg.Logf("engine: auto approval %s: %v", apr, err)
					}
				}
				return c.Emit(a.projectID, a.runID, a.id, "approval.auto", map[string]any{"approvalId": apr, "action": p.Action, "detail": p.Detail, "reason": reason})
			}
			if _, err := c.Tx.ExecContext(ctx, `INSERT INTO approvals (id, project_id, run_id, step_attempt_id, generation, kind, request_key, target_manifest, created_at)
				VALUES (?, ?, ?, ?, ?, 'tool', ?, ?, ?)`, apr, a.projectID, a.runID, a.id, a.generation, p.RequestID, string(target), storage.Now()); err != nil {
				return err
			}
			a.mu.Lock()
			a.toolReqs[apr] = p.RequestID
			a.mu.Unlock()
			if _, err := setAttemptStatus(ctx, c, st, row, StWaitingApproval, "", StRunning, StWaitingInput); err != nil {
				return err
			}
			if err := c.Emit(a.projectID, a.runID, a.id, "approval.requested", map[string]any{"approvalId": apr, "kind": "tool", "action": p.Action, "detail": p.Detail}); err != nil {
				return err
			}
			return saveRunStatus(ctx, c, st)
		case providers.KindQuestion:
			var p providers.RequestPayload
			json.Unmarshal(ev.Payload, &p)
			target, question := questionTarget(st, n.AssignmentID, p.Detail)
			recipient, blocked := domain.LocalOwner, ""
			if target != "" {
				recipient = target
				blocked = e.consultBlocked(ctx, c.Tx, st, a.id, n.AssignmentID, target)
			}
			msg, err := addMessage(ctx, c, a.projectID, newMessage{
				RunID: a.runID, AttemptID: a.id, Sender: n.AssignmentID, Recipient: recipient, Kind: MsgQuestion, Body: p.Detail,
			})
			if err != nil {
				return err
			}
			a.mu.Lock()
			a.questions[msg] = p.RequestID
			a.mu.Unlock()
			pilot, requestID, err := storage.RunAutopilot(ctx, c.Tx, a.runID)
			if err != nil {
				return err
			}
			if target == "" && pilot.On {
				requestRef := p.RequestID
				after = func() {
					if err := a.respond(context.Background(), providers.Response{RequestID: requestRef, Answer: autopilotAnswer}); err != nil {
						e.cfg.Logf("engine: autopilot answer %s: %v", a.id, err)
					}
				}
				return c.Emit(a.projectID, a.runID, a.id, storage.EventAutopilotDecided, storage.AutopilotPayload(requestID, "question", "AI의 질문에 가정을 세워 진행하게 했습니다: "+truncateText(p.Detail, 200)))
			}
			switch {
			case target != "" && blocked == "":
				// Another AI answers; the attempt keeps running and
				// nothing waits for the person.
				after = func() { e.startConsult(a, n, msg, target, question) }
				return nil
			case blocked != "":
				if err := escalate(ctx, c, st, row, msg, actorName(st, target), blocked); err != nil {
					return err
				}
			default:
				if _, err := setAttemptStatus(ctx, c, st, row, StWaitingInput, "", StRunning, StWaitingApproval); err != nil {
					return err
				}
			}
			return saveRunStatus(ctx, c, st)
		}
		return c.Emit(a.projectID, a.runID, a.id, "provider."+ev.Kind, json.RawMessage(ev.Payload))
	})
	if err == nil && after != nil {
		after()
	}
	return err
}

// complete records a provider's end. A provider "success" only starts
// verification; the step succeeds only if its outputs check out (T15).
// A session that ends without success while the app is shutting down was
// stopped by the shutdown, not by the person or the provider, so the
// attempt is left for start-up recovery to mark interrupted.
func (e *Engine) complete(ctx context.Context, a *activeAttempt, n *domain.Node, p providers.CompletedPayload) error {
	// Preserve the public final response even for text-only providers and failures.
	if _, err := e.db.Change(ctx, func(c *storage.Change) error {
		return c.Emit(a.projectID, a.runID, a.id, "provider.completed", p)
	}); err != nil {
		return err
	}
	if e.ctx.Err() != nil && p.Status != providers.StatusSucceeded {
		return nil
	}
	dir := e.attemptDir(a.projectID, a.runID, a.id)
	current := false
	_, err := e.db.Change(ctx, func(c *storage.Change) error {
		st, err := loadState(ctx, c.Tx, a.runID)
		if err != nil {
			return err
		}
		row, _, err := loadAttempt(ctx, c.Tx, a.id)
		if err != nil {
			return err
		}
		if !st.isCurrent(row) {
			// Superseded by rework or run cancelled while running.
			next := StSuperseded
			if st.run.Status == RunCancelled {
				next = StCancelled
			}
			if _, err := setAttemptStatus(ctx, c, st, row, next, "", StRunning, StVerifying, StWaitingApproval, StWaitingInput); err != nil {
				return err
			}
			return c.Emit(a.projectID, a.runID, a.id, "provider.late", map[string]any{"kind": "completed", "status": p.Status})
		}
		switch p.Status {
		case providers.StatusSucceeded:
			current = true
			_, err = setAttemptStatus(ctx, c, st, row, StVerifying, "", StRunning, StWaitingApproval, StWaitingInput)
		case providers.StatusCancelled:
			_, err = setAttemptStatus(ctx, c, st, row, StCancelled, "", StRunning, StWaitingApproval, StWaitingInput)
		case providers.StatusInterrupted:
			_, err = setAttemptStatus(ctx, c, st, row, StInterrupted, p.Error, StRunning, StWaitingApproval, StWaitingInput)
		default:
			msg := p.Error
			if msg == "" {
				msg = "공급자가 실패를 보고했습니다"
			}
			if _, err = setAttemptStatus(ctx, c, st, row, StFailed, msg, StRunning, StWaitingApproval, StWaitingInput); err != nil {
				return err
			}
			if _, limited := providers.ParseLimit(msg, time.Now()); limited && row.Attempt < maxLimitAttempts {
				if err := queueAttemptAfterLimit(ctx, c, a, row); err != nil {
					return err
				}
				fresh, err := loadState(ctx, c.Tx, a.runID)
				if err != nil {
					return err
				}
				st = fresh
				st.budgetHold = msg // waits, not failed
			}
		}
		if err != nil {
			return err
		}
		return saveRunStatus(ctx, c, st)
	})
	if err != nil || !current {
		return err
	}
	fallbackText(dir, n, p.Text)
	st, err := loadState(ctx, e.db.Read(), a.runID)
	if err != nil {
		return err
	}
	ws, err := e.attemptWorkspace(ctx, e.db.Read(), st, a.id)
	if err != nil {
		return err
	}
	var results []verifiedOutput
	verr := e.captureCode(ctx, st, n, a.id, dir)
	if verr == nil {
		results, verr = e.verifyOutputs(ctx, n, dir, ws.Dir)
	}
	if verr == nil {
		results, verr = e.freeze(a.projectID, a.runID, a.id, results)
	}
	return e.finishVerification(ctx, a.runID, a.id, n, results, p.Text, verr)
}

func (e *Engine) versionFor(ctx context.Context, runID string) domain.WorkflowVersion {
	r, err := loadRunRow(ctx, e.db.Read(), runID)
	if err != nil {
		return domain.WorkflowVersion{}
	}
	v, _ := loadVersion(ctx, e.db.Read(), r.VersionID)
	return v
}

// fallbackText lets a text-only provider satisfy a single required text
// output: its final message becomes the file if the file is missing.
func fallbackText(dir string, n *domain.Node, text string) {
	if text == "" {
		return
	}
	var required []domain.Output
	for _, o := range n.Outputs {
		if o.IsRequired() {
			required = append(required, o)
		}
	}
	if len(required) != 1 {
		return
	}
	o := required[0]
	path := outputPath(dir, o)
	if _, err := os.Lstat(path); err == nil {
		return
	}
	switch o.Type {
	case domain.OutMarkdown:
	case domain.OutJSON, domain.OutReport:
		if !json.Valid([]byte(text)) {
			return
		}
	default:
		return
	}
	os.MkdirAll(filepath.Dir(path), 0o700)
	os.WriteFile(path, []byte(text), 0o600)
}

// finishVerification stores artifacts and marks the attempt succeeded,
// or fails it with the verification problems. Nothing is stored if the
// attempt stopped being current while verifying. note is the provider's
// final message, handed to the steps that use these results.
func (e *Engine) finishVerification(ctx context.Context, runID, attemptID string, n *domain.Node, results []verifiedOutput, note string, verr error) error {
	_, err := e.db.Change(ctx, func(c *storage.Change) error {
		st, err := loadState(ctx, c.Tx, runID)
		if err != nil {
			return err
		}
		row, _, err := loadAttempt(ctx, c.Tx, attemptID)
		if err != nil {
			return err
		}
		if !st.isCurrent(row) {
			next := StSuperseded
			if st.run.Status == RunCancelled {
				next = StCancelled
			}
			_, err := setAttemptStatus(ctx, c, st, row, next, "", StVerifying, StWaitingHuman)
			return err
		}
		if verr != nil {
			if _, err := setAttemptStatus(ctx, c, st, row, StFailed, "완료 기준 미충족: "+verr.Error(), StVerifying, StWaitingHuman); err != nil {
				return err
			}
			return saveRunStatus(ctx, c, st)
		}
		refs, err := storeArtifacts(ctx, c, st, row, results)
		if err != nil {
			return err
		}
		if err := postHandoffs(ctx, c, st, row, refs, note); err != nil {
			return err
		}
		if _, err := setAttemptStatus(ctx, c, st, row, StSucceeded, "", StVerifying, StWaitingHuman); err != nil {
			return err
		}
		return saveRunStatus(ctx, c, st)
	})
	e.Wake()
	return err
}

func storeArtifacts(ctx context.Context, c *storage.Change, st *runState, a attemptRow, results []verifiedOutput) ([]ArtifactRef, error) {
	var refs []ArtifactRef
	for _, r := range results {
		var version int
		c.Tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(a.version), 0) + 1 FROM artifacts a JOIN step_attempts s ON s.id = a.step_attempt_id
			WHERE a.run_id = ? AND s.step_id = ? AND a.output_key = ?`, st.run.ID, a.StepID, r.Key).Scan(&version)
		id := storage.NewID("art")
		if _, err := c.Tx.ExecContext(ctx, `INSERT INTO artifacts (id, project_id, run_id, step_attempt_id, output_key, version, type, path, hash, size, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, st.run.ProjectID, st.run.ID, a.ID, r.Key, version, r.Type, r.RelPath, r.Hash, r.Size, storage.Now()); err != nil {
			return nil, err
		}
		if err := c.Emit(st.run.ProjectID, st.run.ID, a.ID, "artifact.created", map[string]any{
			"artifactId": id, "stepId": a.StepID, "outputKey": r.Key, "version": version, "type": r.Type, "hash": r.Hash,
		}); err != nil {
			return nil, err
		}
		refs = append(refs, ArtifactRef{ID: id, StepID: a.StepID, OutputKey: r.Key, Version: version, Hash: r.Hash})
	}
	return refs, nil
}
