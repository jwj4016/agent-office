package engine_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agent-office/internal/domain"
	"agent-office/internal/engine"
	"agent-office/internal/providers"
	"agent-office/internal/storage"
)

const limitText = "You've hit your session limit · resets 3:10am (Asia/Seoul)"

func limitStep(t *testing.T) providers.Step {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"complete": map[string]string{"status": "failed", "error": limitText}})
	return step(t, string(b))
}

func writeResult(t *testing.T) []providers.Step {
	t.Helper()
	return []providers.Step{step(t, `{"write": {"key": "result", "content": "# 결과"}}`), done(t)}
}

// connectionOf finds the connection a work setup's assignee uses.
func connectionOf(t *testing.T, h *harness, s workSetup) string {
	t.Helper()
	team, err := h.db.Assignments(h.ctx, s.p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range team {
		if a.ID == s.asg {
			return a.ConnectionID
		}
	}
	t.Fatal("assignee not found")
	return ""
}

// A step cut off by a usage limit is not a failure: the run waits and the
// step runs again by itself once the limit resets.
func TestStepCutOffByALimitRunsAgainAfterTheReset(t *testing.T) {
	// As in the app, a limit in a provider's answer puts the connection on hold.
	h := newHarness(t, func(cfg *engine.Config) {
		base, db, logf := cfg.Providers, cfg.DB, cfg.Logf
		cfg.Providers = func(c domain.ProviderConnection) (providers.Provider, error) {
			p, err := base(c)
			if err != nil {
				return nil, err
			}
			return providers.Recorded(p, db, logf, func(until time.Time, reason string) {
				if err := db.HoldProvider(context.Background(), c.ID, reason, until); err != nil {
					logf("hold: %v", err)
				}
			}), nil
		}
	})
	s := newWorkSetup(t, h)
	conn := connectionOf(t, h, s)
	h.prov.Scripts["limited"] = []providers.Step{limitStep(t)}
	h.useScenario(domain.WorkStepID, "limited")
	runID, err := h.eng.StartWork(h.ctx, s.p.ID, s.item.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	d := h.waitRun(s.p.ID, runID, engine.RunWaiting)
	time.Sleep(300 * time.Millisecond) // the engine would have tried again by now
	if n := len(h.started(domain.WorkStepID)); n != 1 {
		t.Fatalf("started %d times while held: %s", n, describe(d))
	}
	h.prov.Scripts["fine"] = writeResult(t)
	h.useScenario(domain.WorkStepID, "fine")
	if err := h.db.HoldProvider(h.ctx, conn, limitText, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	d = h.waitRun(s.p.ID, runID, engine.RunSucceeded)
	if len(d.Step(domain.WorkStepID).Artifacts) == 0 {
		t.Fatalf("no result: %s", describe(d))
	}
}

// pilotedWork makes the setup's work belong to a request left to run alone.
func pilotedWork(t *testing.T, h *harness, s workSetup) (string, string) {
	t.Helper()
	r, err := h.db.SubmitRequest(h.ctx, domain.Request{ProjectID: s.p.ID, Body: "끝까지 해 줘", Autopilot: domain.Autopilot{On: true}})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := h.db.ClaimRequest(h.ctx, r.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := h.db.ApplyIntakeDecision(h.ctx, r.ID, domain.IntakeDecision{Outcome: domain.OutcomeWork, Reason: "맡는다", Work: []domain.WorkProposalPayload{
		{Title: "맡긴 일", DoneCriteria: "결과가 있다", DepartmentID: s.dev.ID, Priority: "normal"}}}, true); err != nil {
		t.Fatal(err)
	}
	got, err := h.db.Request(h.ctx, s.p.ID, r.ID)
	if err != nil || len(got.Items) != 1 || got.Items[0].WorkItemID == "" {
		t.Fatalf("request = %+v (%v)", got, err)
	}
	workID := got.Items[0].WorkItemID
	if _, err := h.db.SaveWorkPlan(h.ctx, domain.WorkPlan{ProjectID: s.p.ID, WorkItemID: workID, AssignmentID: s.asg, Instructions: "한다"}); err != nil {
		t.Fatal(err)
	}
	return r.ID, workID
}

func decisions(t *testing.T, h *harness, s workSetup, requestID string) []storage.AutopilotDecision {
	t.Helper()
	log, err := h.db.AutopilotLog(h.ctx, s.p.ID, requestID)
	if err != nil {
		t.Fatal(err)
	}
	return log
}

// Left to run alone, a waivable risk and a question do not wait for the
// person, and both are written down. A risk that may never be waived
// still stops.
func TestAutopilotDecidesWaivableThingsAndStopsAtTheRest(t *testing.T) {
	h := newHarness(t)
	s := newWorkSetup(t, h)
	requestID, workID := pilotedWork(t, h, s)
	h.prov.Scripts["piloted"] = []providers.Step{
		bashRequest(t, "r1", "npm install"),
		step(t, `{"request": "question", "payload": {"requestId": "q1", "action": "question", "detail": "어느 쪽으로 할까요?"}}`),
		bashRequest(t, "r2", "sudo rm -rf /var/log"),
		step(t, `{"write": {"key": "result", "content": "# 결과"}}`),
		done(t),
	}
	h.useScenario(domain.WorkStepID, "piloted")
	runID, err := h.eng.StartWork(h.ctx, s.p.ID, workID, "")
	if err != nil {
		t.Fatal(err)
	}
	h.waitStep(s.p.ID, runID, domain.WorkStepID, engine.StWaitingApproval)
	log := decisions(t, h, s, requestID)
	if len(log) != 2 || log[0].Kind != "tool" || !strings.Contains(log[0].Detail, "npm install") || log[1].Kind != "question" {
		t.Fatalf("decisions = %+v", log)
	}
}

// An ordinary run's risky command still waits for the person.
func TestWithoutAutopilotARiskStillWaits(t *testing.T) {
	h := newHarness(t)
	s := newWorkSetup(t, h)
	h.prov.Scripts["plain"] = []providers.Step{bashRequest(t, "r1", "npm install"), step(t, `{"write": {"key": "result", "content": "# 결과"}}`), done(t)}
	h.useScenario(domain.WorkStepID, "plain")
	runID, err := h.eng.StartWork(h.ctx, s.p.ID, s.item.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	h.waitStep(s.p.ID, runID, domain.WorkStepID, engine.StWaitingApproval)
}
