package engine_test

import (
	"strings"
	"testing"

	"agent-office/internal/domain"
	"agent-office/internal/engine"
)

func splitPlan(s workSetup) domain.WorkPlan {
	return domain.WorkPlan{ProjectID: s.p.ID, WorkItemID: s.item.ID, AssignmentID: s.asg, Instructions: "모든 단계의 공통 지침",
		Steps: []domain.WorkPlanStep{
			{Title: "조사", Instructions: "현황을 조사한다", Outputs: []domain.Output{{Key: "survey", Type: domain.OutMarkdown}}},
			{Title: "기획안", Instructions: "기획안을 쓴다", Outputs: []domain.Output{{Key: "brief", Type: domain.OutMarkdown}}},
			{Title: "보고", Instructions: "보고서를 쓴다", Outputs: []domain.Output{{Key: "report", Type: domain.OutMarkdown}}, Uses: []string{"survey"}},
		}}
}

// A split plan runs as one session per step, each handed only the results
// it uses and told only its own part.
func TestSplitPlanRunsOneSessionPerStep(t *testing.T) {
	h := newHarness(t)
	s := newWorkSetup(t, h)
	saved, err := h.db.SaveWorkPlan(h.ctx, splitPlan(s))
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Outputs) != 3 || len(saved.Steps) != 3 {
		t.Fatalf("saved = %+v", saved)
	}
	runID, err := h.eng.StartWork(h.ctx, s.p.ID, s.item.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	d := h.waitRun(s.p.ID, runID, engine.RunSucceeded)
	for _, id := range []string{"step-1", "step-2", "step-3"} {
		if len(d.Step(id).Artifacts) != 1 {
			t.Fatalf("step %s: %s", id, describe(d))
		}
	}

	second := h.started("step-2")[0]
	if len(second.InputManifest) != 1 || second.InputManifest[0].Name != "survey" {
		t.Fatalf("second step's inputs = %+v", second.InputManifest)
	}
	third := h.started("step-3")[0]
	if len(third.InputManifest) != 1 || third.InputManifest[0].Name != "survey" {
		t.Fatalf("third step must get only what it uses: %+v", third.InputManifest)
	}
	if !strings.Contains(second.Instructions, "이번 단계 (2/3): 기획안") || !strings.Contains(second.Instructions, "모든 단계의 공통 지침") ||
		strings.Contains(second.Instructions, "현황을 조사한다") {
		t.Fatalf("second step's instructions:\n%s", second.Instructions)
	}
	if len(second.OutputSpec) != 1 || second.OutputSpec[0].Key != "brief" {
		t.Fatalf("second step's outputs = %+v", second.OutputSpec)
	}
}

func TestSplitPlanIsCheckedWhenSaved(t *testing.T) {
	h := newHarness(t)
	s := newWorkSetup(t, h)
	for name, change := range map[string]func(*domain.WorkPlan){
		"code changes stay together": func(p *domain.WorkPlan) { p.Steps[0].Outputs[0].Type = domain.OutCodeChange },
		"a key used twice":           func(p *domain.WorkPlan) { p.Steps[1].Outputs[0].Key = "survey" },
		"a later step's result":      func(p *domain.WorkPlan) { p.Steps[0].Uses = []string{"report"} },
		"one step is no split":       func(p *domain.WorkPlan) { p.Steps = p.Steps[:1] },
		"a step without a result":    func(p *domain.WorkPlan) { p.Steps[1].Outputs = nil },
	} {
		plan := splitPlan(s)
		change(&plan)
		if _, err := h.db.SaveWorkPlan(h.ctx, plan); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
}

// Sessions are capped, so one step cannot use up the provider's limit.
func TestStepSessionsAreCapped(t *testing.T) {
	h := newHarness(t)
	s := newWorkSetup(t, h)
	runID, err := h.eng.StartWork(h.ctx, s.p.ID, s.item.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	h.waitRun(s.p.ID, runID, engine.RunSucceeded)
	req := h.started(domain.WorkStepID)[0]
	if req.Limits.MaxTurns != 40 || req.Limits.MaxBudgetUSD != 3 {
		t.Fatalf("limits = %+v", req.Limits)
	}
}
