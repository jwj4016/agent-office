package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agent-office/internal/domain"
	"agent-office/internal/storage"
)

// Every AI call an automatic chain makes can be read back: the decision,
// the plan and the run, each with the text that was sent, inside its service.
func TestBindingsAICallsShowWhatWasAsked(t *testing.T) {
	a := startApp(t)
	p := need(a.CreateProject(ProjectInput{Name: "캠페인", Mode: "auto"}))
	p.Budget = json.RawMessage(`{"maxTokens": 1000000}`)
	need(a.db.UpdateProject(a.ctx, p))
	other := need(a.CreateProject(ProjectInput{Name: "다른 서비스"}))
	conn := need(a.EnsureTestConnection())
	if err := a.SetAutoPolicy(p.ID, []string{conn.ID}); err != nil {
		t.Fatal(err)
	}
	mkt := aiDepartment(t, a, p.ID, "마케팅팀", "auto")
	dev := aiDepartment(t, a, p.ID, "개발팀", "dev-lead")
	role := need(a.SaveRole(domain.Role{Name: "개발 작업자"}))
	worker := need(a.SaveAssignment(domain.Assignment{ProjectID: p.ID, RoleID: role.ID, ActorKind: domain.ActorAI, DisplayName: "개발 작업자",
		ConnectionID: conn.ID, Model: "auto"}))
	dev.MemberIDs = append(dev.MemberIDs, worker.ID)
	dev = need(a.SaveDepartment(dev))
	need(a.SetDepartmentAutomation(p.ID, dev.ID, domain.DepartmentAutomation{AutoStart: true, AutoShare: true, AutoCollab: true}))
	scriptJudgment(t, a, "dev-lead", `{"decision":"accept","reason":"개발팀의 일이다","title":"캠페인 페이지 검토",
		"assignmentId":"`+worker.ID+`","instructions":"페이지 구현 범위를 정리한다","outputs":[{"key":"result","type":"markdown"}]}`)
	plan := need(a.CreateWorkItem(domain.WorkItem{ProjectID: p.ID, DepartmentID: mkt.ID, Title: "캠페인 기획"}))
	need(a.RequestCollab(p.ID, storage.NewCollabRequest{FromWorkItemID: plan.ID, ToDepartmentID: dev.ID, Question: "페이지 구현 검토를 부탁합니다"}))

	byKind := map[string]storage.AICall{}
	deadline := time.Now().Add(e2eWait)
	for {
		for _, c := range need(a.AICalls(p.ID, 0)).Calls {
			if c.Status != "working" {
				byKind[c.Kind] = c
			}
		}
		if len(byKind) >= 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("recorded calls: %+v", byKind)
		}
		time.Sleep(50 * time.Millisecond)
	}

	decision := need(a.AICallDetail(p.ID, byKind[storage.JobCollabDecision].ID))
	if !strings.Contains(decision.Prompt, "페이지 구현 검토를 부탁합니다") || decision.Provider != "test" || !strings.Contains(decision.Title, "협업 결정 AI") {
		t.Fatalf("decision call = %+v", decision)
	}
	if d := need(a.AICallDetail(p.ID, byKind[storage.JobPlan].ID)); !strings.Contains(d.Prompt, "# 작업 계획 제안") || d.JobID == "" {
		t.Fatalf("plan call = %+v", d)
	}
	run := need(a.AICallDetail(p.ID, byKind["run"].ID))
	if !strings.Contains(run.Instructions, "페이지 구현 범위를 정리한다") || run.RunID == "" || run.Status != "succeeded" {
		t.Fatalf("run call = %+v", run)
	}
	var given struct {
		Outputs []string `json:"outputs"`
	}
	if err := json.Unmarshal(run.Context, &given); err != nil || len(given.Outputs) != 1 || given.Outputs[0] != "result" {
		t.Fatalf("run context = %s (%v)", run.Context, err)
	}
	if _, err := a.AICallDetail(other.ID, run.ID); err == nil {
		t.Fatal("another service must not read this call")
	}
	if list := need(a.AICalls(other.ID, 0)).Calls; len(list) != 0 {
		t.Fatalf("other service's calls = %+v", list)
	}
}
