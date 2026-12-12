package work_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"agent-office/internal/domain"
	"agent-office/internal/work"
)

func acceptPlan(t *testing.T, f *judgeFixture, raw string) work.ProposedPlan {
	t.Helper()
	ctx := context.Background()
	w, err := f.db.CreateWorkItem(ctx, domain.WorkItem{ProjectID: f.p.ID, DepartmentID: f.dev.ID, Title: "개정"})
	if err != nil {
		t.Fatal(err)
	}
	job, err := work.RequestPlan(ctx, f.db, f.p.ID, w.ID, "click")
	if err != nil {
		t.Fatal(err)
	}
	out, err := work.PlanKind{DB: f.db}.Accept(ctx, job, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var p work.ProposedPlan
	if err := json.Unmarshal(out, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func stepPlanJSON(t *testing.T, f *judgeFixture, steps []map[string]any) string {
	t.Helper()
	team, err := f.db.Assignments(context.Background(), f.p.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"assignmentId": team[0].ID, "instructions": "공통", "steps": steps})
	return string(b)
}

func planStep(title, key, typ string, uses ...string) map[string]any {
	return map[string]any{"title": title, "instructions": title + " 한다", "uses": uses, "outputs": []map[string]string{{"key": key, "type": typ}}}
}

func TestPlanProposalKeepsSteps(t *testing.T) {
	f := newJudgeFixture(t)
	p := acceptPlan(t, f, stepPlanJSON(t, f, []map[string]any{planStep("조사", "survey", "markdown"), planStep("보고", "report", "report", "survey", "없는결과")}))
	if len(p.Steps) != 2 || len(p.Outputs) != 2 || p.Outputs[1].Key != "report" {
		t.Fatalf("plan = %+v", p)
	}
	if len(p.Steps[1].Uses) != 1 || p.Steps[1].Uses[0] != "survey" {
		t.Fatalf("an unknown result must be dropped from uses: %+v", p.Steps[1].Uses)
	}
}

// Code changes need one working folder, so the plan is folded into one
// session rather than refused.
func TestPlanProposalWithCodeChangeStaysOneSession(t *testing.T) {
	f := newJudgeFixture(t)
	p := acceptPlan(t, f, stepPlanJSON(t, f, []map[string]any{planStep("설계", "design", "markdown"), planStep("구현", "change", string(domain.OutCodeChange))}))
	if len(p.Steps) != 0 || len(p.Outputs) != 2 {
		t.Fatalf("plan = %+v", p)
	}
	for _, want := range []string{"공통", "설계 한다", "구현 한다"} {
		if !strings.Contains(p.Instructions, want) {
			t.Fatalf("instructions lost %q:\n%s", want, p.Instructions)
		}
	}
}

// Changing a step after a start was approved voids the approval.
func TestChangedStepVoidsTheStartApproval(t *testing.T) {
	f := newJudgeFixture(t)
	ctx := context.Background()
	team, _ := f.db.Assignments(ctx, f.p.ID)
	w, err := f.db.CreateWorkItem(ctx, domain.WorkItem{ProjectID: f.p.ID, DepartmentID: f.dev.ID, Title: "개정"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SaveWorkPlan(ctx, domain.WorkPlan{ProjectID: f.p.ID, WorkItemID: w.ID, AssignmentID: team[0].ID, Steps: []domain.WorkPlanStep{
		{Title: "조사", Instructions: "조사한다", Outputs: []domain.Output{{Key: "survey", Type: domain.OutMarkdown}}},
		{Title: "보고", Instructions: "보고한다", Outputs: []domain.Output{{Key: "report", Type: domain.OutMarkdown}}},
	}}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.db.WorkPlan(ctx, f.p.ID, w.ID)
	if err != nil || !ok || len(got.Steps) != 2 || len(got.Outputs) != 2 {
		t.Fatalf("plan = %+v (%v)", got, err)
	}
	before, err := f.db.WorkStartHash(ctx, f.p.ID, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	got.Steps[0].Instructions = "다르게 조사한다"
	if _, err := f.db.SaveWorkPlan(ctx, got); err != nil {
		t.Fatal(err)
	}
	after, err := f.db.WorkStartHash(ctx, f.p.ID, w.ID)
	if err != nil || before == after {
		t.Fatalf("a changed step must void an approval (%v)", err)
	}
}
