package work_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"agent-office/internal/design"
	"agent-office/internal/domain"
	"agent-office/internal/providers"
	"agent-office/internal/storage"
	"agent-office/internal/work"
)

const limitError = "You've hit your session limit · resets 3:10am (Asia/Seoul)"

type pilotFixture struct {
	*autoFixture
	checker  *work.Checker
	mu       sync.Mutex
	verdicts []string
	checks   int
	requests string
	work     string
	onCheck  func(n int)
}

// newPilotFixture is a service in review mode with a request left to run
// alone. verdicts answer the checking AI in order.
func newPilotFixture(t *testing.T, pilot domain.Autopilot, verdicts ...string) *pilotFixture {
	t.Helper()
	ctx := context.Background()
	f := &pilotFixture{autoFixture: newAutoFixture(t, domain.ModeReview), verdicts: verdicts}
	f.auto = work.NewAutoStarter(work.AutoConfig{DB: f.db,
		Start: func(ctx context.Context, projectID, workItemID string) (string, error) {
			return f.eng.StartWork(ctx, projectID, workItemID, "")
		},
		Rework: func(ctx context.Context, projectID, workItemID, feedback string) (string, error) {
			return f.eng.StartWork(ctx, projectID, workItemID, feedback)
		},
	})
	f.checker = work.NewChecker(work.CheckerConfig{DB: f.db,
		Providers: func(domain.ProviderConnection) (providers.Provider, error) { return nil, nil },
		Results: func(context.Context, string, string) ([]work.CheckedResult, error) {
			return []work.CheckedResult{{Key: "result", Text: "결과 내용"}}, nil
		},
		Call: func(_ context.Context, _ providers.Provider, c design.JSONCall) ([]byte, error) {
			if !strings.Contains(c.Prompt, "결과 내용") || !strings.Contains(c.Prompt, "별도의 검증자") {
				t.Errorf("check prompt:\n%s", c.Prompt)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.checks++
			if f.onCheck != nil {
				f.onCheck(f.checks)
			}
			v := f.verdicts[min(f.checks-1, len(f.verdicts)-1)]
			if v == limitError {
				return nil, errors.New(v)
			}
			return []byte(v), nil
		},
	})
	pilot.On = true
	r, err := f.db.SubmitRequest(ctx, domain.Request{ProjectID: f.p.ID, Body: "끝까지 해 줘", Autopilot: pilot})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.db.ClaimRequest(ctx, r.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := f.db.ApplyIntakeDecision(ctx, r.ID, domain.IntakeDecision{Outcome: domain.OutcomeWork, Reason: "맡는다", Work: []domain.WorkProposalPayload{
		{Title: "맡긴 일", Description: "한다", DoneCriteria: "결과가 있다", DepartmentID: f.dev.ID, Priority: "normal"}}}, true); err != nil {
		t.Fatal(err)
	}
	got, err := f.db.Request(ctx, f.p.ID, r.ID)
	if err != nil || len(got.Items) != 1 || got.Items[0].WorkItemID == "" {
		t.Fatalf("request = %+v (%v)", got, err)
	}
	f.requests, f.work = r.ID, got.Items[0].WorkItemID
	return f
}

func (f *pilotFixture) until(t *testing.T, cond func(storage.AutoStart, domain.WorkItem) bool) (storage.AutoStart, domain.WorkItem) {
	t.Helper()
	var a storage.AutoStart
	var w domain.WorkItem
	f.settle(t, func() bool {
		if _, err := f.checker.Drain(context.Background()); err != nil {
			t.Fatal(err)
		}
		a = f.autoStart(t, f.work)
		var err error
		if w, err = f.db.WorkItem(context.Background(), f.p.ID, f.work); err != nil {
			t.Fatal(err)
		}
		return cond(a, w)
	})
	return a, w
}

func (f *pilotFixture) kinds(t *testing.T) string {
	t.Helper()
	log, err := f.db.AutopilotLog(context.Background(), f.p.ID, f.requests)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range log {
		out = append(out, d.Kind)
	}
	return strings.Join(out, ",")
}

const (
	pass = `{"pass":true,"reason":"완료 조건을 채웠다"}`
	miss = `{"pass":false,"reason":"표가 없다","fixes":"표를 넣는다"}`
)

func TestAutopilotRunsAndClosesWithoutAPerson(t *testing.T) {
	f := newPilotFixture(t, domain.Autopilot{}, pass)
	a, w := f.until(t, func(a storage.AutoStart, _ domain.WorkItem) bool {
		return a.Status == storage.AutoFinished || a.Status == storage.AutoReview
	})
	if a.Status != storage.AutoFinished || w.Status != domain.WorkDone {
		t.Fatalf("auto = %+v, work = %s", a, w.Status)
	}
	if got := f.kinds(t); got != "check" {
		t.Fatalf("decisions = %q", got)
	}
	ds, err := f.db.Deliveries(context.Background(), f.p.ID, storage.DeliveryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.EventKind == domain.EventWorkCompleted {
			t.Fatalf("closing must not start judgments: %+v", d)
		}
	}
}

func TestAutopilotReworksWithTheFixes(t *testing.T) {
	f := newPilotFixture(t, domain.Autopilot{}, miss, pass)
	a, w := f.until(t, func(a storage.AutoStart, _ domain.WorkItem) bool {
		return a.Status == storage.AutoFinished || a.Status == storage.AutoReview
	})
	if a.Status != storage.AutoFinished || w.Status != domain.WorkDone {
		t.Fatalf("auto = %+v, work = %s", a, w.Status)
	}
	runs, err := f.db.WorkRunIDs(context.Background(), f.p.ID, f.work)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %v (%v)", runs, err)
	}
	if got := f.kinds(t); got != "rework,check" {
		t.Fatalf("decisions = %q", got)
	}
}

func TestAutopilotStopsAfterItsReworks(t *testing.T) {
	f := newPilotFixture(t, domain.Autopilot{MaxRework: 1}, miss)
	a, w := f.until(t, func(a storage.AutoStart, _ domain.WorkItem) bool { return a.Status == storage.AutoReview })
	if !strings.Contains(a.Reason, "재작업 1회") || !strings.Contains(a.Reason, "표가 없다") || w.Status == domain.WorkDone {
		t.Fatalf("auto = %+v, work = %s", a, w.Status)
	}
}

func TestAutopilotStopsAtItsBudget(t *testing.T) {
	f := newPilotFixture(t, domain.Autopilot{MaxCostUSD: 0.5}, miss)
	ctx := context.Background()
	f.onCheck = func(int) {
		runs, _ := f.db.WorkRunIDs(ctx, f.p.ID, f.work)
		id, err := f.db.StartCall(ctx, providers.CallRecord{ProjectID: f.p.ID, Kind: "run", RunID: runs[0], Provider: "test", Prompt: "p"})
		if err != nil {
			t.Error(err)
		}
		cost := 1.0
		if err := f.db.FinishCall(ctx, id, providers.CallResult{Status: "succeeded", InputTokens: 10, CostUSD: &cost}); err != nil {
			t.Error(err)
		}
	}
	a, _ := f.until(t, func(a storage.AutoStart, _ domain.WorkItem) bool { return a.Status == storage.AutoReview })
	if !strings.Contains(a.Reason, "맡긴 비용 $0.50") {
		t.Fatalf("auto = %+v", a)
	}
	if runs, _ := f.db.WorkRunIDs(ctx, f.p.ID, f.work); len(runs) != 1 {
		t.Fatalf("runs = %v", runs)
	}
}

// A check cut off by a usage limit waits for the reset and spends nothing.
func TestAutopilotCheckWaitsOutALimit(t *testing.T) {
	f := newPilotFixture(t, domain.Autopilot{}, limitError, limitError, limitError, limitError, pass)
	a, w := f.until(t, func(a storage.AutoStart, _ domain.WorkItem) bool {
		return a.Status == storage.AutoFinished || a.Status == storage.AutoReview
	})
	if a.Status != storage.AutoFinished || w.Status != domain.WorkDone {
		t.Fatalf("auto = %+v, work = %s", a, w.Status)
	}
}

// Without the setting, a review-mode service's work stays with the person.
func TestOrdinaryRequestsDoNotAutopilot(t *testing.T) {
	f := newAutoFixture(t, domain.ModeReview)
	ctx := context.Background()
	r, err := f.db.SubmitRequest(ctx, domain.Request{ProjectID: f.p.ID, Body: "해 줘"})
	if err != nil {
		t.Fatal(err)
	}
	f.db.ClaimRequest(ctx, r.ID)
	if err := f.db.ApplyIntakeDecision(ctx, r.ID, domain.IntakeDecision{Outcome: domain.OutcomeWork, Reason: "맡는다", Work: []domain.WorkProposalPayload{
		{Title: "일", DepartmentID: f.dev.ID, Priority: "normal"}}}, true); err != nil {
		t.Fatal(err)
	}
	if list, err := f.db.AutoStarts(ctx, f.p.ID, storage.AutoStartFilter{}); err != nil || len(list) != 0 {
		t.Fatalf("auto starts = %+v (%v)", list, err)
	}
}

// A job cut off by a limit returns to the queue without spending an
// attempt, and nothing starts on that connection until the limit resets.
func TestLimitedJobWaitsForTheReset(t *testing.T) {
	f := newAIFixture(t, "plan-ok")
	ctx := context.Background()
	job, err := work.RequestPlan(ctx, f.db, f.p.ID, f.item.ID, "click")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.HoldProvider(ctx, job.ConnectionID, limitError, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := f.ai.Drain(ctx, storage.LaneInteractive); err != nil || n != 0 {
		t.Fatalf("drained %d while held: %v", n, err)
	}
	held, err := f.db.ProviderHolds(ctx)
	if err != nil || len(held) != 1 {
		t.Fatalf("holds = %+v (%v)", held, err)
	}
	if err := f.db.HoldProvider(ctx, job.ConnectionID, limitError, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := f.ai.Drain(ctx, storage.LaneInteractive); err != nil || n != 1 {
		t.Fatalf("drained %d after the reset: %v", n, err)
	}
}

func TestRequeuedJobKeepsItsAttempts(t *testing.T) {
	f := newAIFixture(t, "plan-ok")
	ctx := context.Background()
	job, err := work.RequestPlan(ctx, f.db, f.p.ID, f.item.ID, "click")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.db.ClaimAIJob(ctx, job.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := f.db.RequeueAIJobAfterLimit(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := f.db.AIJob(ctx, f.p.ID, job.ID)
	if got.Status != storage.JobPending || got.MaxAttempts != job.MaxAttempts+1 {
		t.Fatalf("job = %+v", got)
	}
}
