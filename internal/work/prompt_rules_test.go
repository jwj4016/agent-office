package work_test

import (
	"context"
	"strings"
	"testing"

	"agent-office/internal/domain"
	"agent-office/internal/storage"
	"agent-office/internal/work"
)

func (f *judgeFixture) prompts(t *testing.T) *[]string {
	t.Helper()
	var seen []string
	f.answer = func(dept, prompt string) (string, error) {
		f.mu.Lock()
		seen = append(seen, prompt)
		f.mu.Unlock()
		return none, nil
	}
	return &seen
}

func batchVersion(owner, title, hash string) storage.NewDocumentVersion {
	return storage.NewDocumentVersion{Title: title, OwnerDepartmentID: owner, Categories: []string{"기획"}, SourceKind: "workspace",
		SourcePath: "a", FileName: "a.md", Path: "p/" + hash, Hash: hash, Size: 1, Batch: "run-1"}
}

// One run's results reach each department as one judgment that names them
// all, not one judgment per document.
func TestAResultBatchIsJudgedOncePerDepartment(t *testing.T) {
	f := newJudgeFixture(t)
	ctx := context.Background()
	seen := f.prompts(t)
	added, err := f.db.AddDocumentVersions(ctx, f.p.ID, []storage.NewDocumentVersion{
		batchVersion(f.mkt.ID, "결과 하나", "h1"), batchVersion(f.mkt.ID, "결과 둘", "h2"), batchVersion(f.mkt.ID, "결과 셋", "h3"),
	})
	if err != nil || added[2] == "" {
		t.Fatalf("added %v: %v", added, err)
	}
	f.settle(t)
	if len(f.calls) != 2 { // development and finance, once each
		t.Fatalf("calls = %v", f.calls)
	}
	for _, p := range *seen {
		for _, title := range []string{"결과 하나", "결과 둘", "결과 셋"} {
			if !strings.Contains(p, title) {
				t.Fatalf("prompt misses %q:\n%s", title, p)
			}
		}
	}
	all, err := f.db.Deliveries(ctx, f.p.ID, storage.DeliveryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 6 {
		t.Fatalf("deliveries = %d", len(all))
	}
	for _, d := range all {
		if d.Status != domain.DeliveryDone {
			t.Fatalf("delivery left %s: %+v", d.Status, d)
		}
	}
}

// A version unchanged since the last one is left out without stopping the
// others in its batch.
func TestABatchSkipsAnUnchangedVersion(t *testing.T) {
	f := newJudgeFixture(t)
	ctx := context.Background()
	f.prompts(t)
	first, err := f.db.AddDocumentVersions(ctx, f.p.ID, []storage.NewDocumentVersion{batchVersion(f.mkt.ID, "결과", "same")})
	if err != nil || first[0] == "" {
		t.Fatal(first, err)
	}
	v, _, err := f.db.DocumentVersion(ctx, f.p.ID, first[0])
	if err != nil {
		t.Fatal(err)
	}
	again := batchVersion(f.mkt.ID, "결과", "same")
	again.DocumentID = v.DocumentID
	out, err := f.db.AddDocumentVersions(ctx, f.p.ID, []storage.NewDocumentVersion{again, batchVersion(f.mkt.ID, "새 결과", "new")})
	if err != nil || out[0] != "" || out[1] == "" {
		t.Fatalf("out = %v, %v", out, err)
	}
}

// The work made from a judged document is handed that document, so its
// run does not have to go looking for it.
func TestAcceptedWorkGetsTheDocumentItCameFrom(t *testing.T) {
	f := newJudgeFixture(t)
	ctx := context.Background()
	f.answer = func(dept, prompt string) (string, error) {
		if dept == "개발팀" {
			return propose("페이지 구현"), nil
		}
		return none, nil
	}
	v := f.share(t, "기획안", "h")
	f.settle(t)
	props, err := f.db.Proposals(ctx, f.p.ID, "proposed")
	if err != nil || len(props) != 1 {
		t.Fatalf("proposals = %+v, %v", props, err)
	}
	w, err := f.db.AcceptProposal(ctx, f.p.ID, props[0].ID, storage.ProposalEdit{})
	if err != nil {
		t.Fatal(err)
	}
	links, err := f.db.WorkDocuments(ctx, f.p.ID, w.ID)
	if err != nil || len(links) != 1 || links[0].Version.ID != v.ID {
		t.Fatalf("links = %+v, %v", links, err)
	}
}

func TestJudgmentPromptShowsOtherDepartmentsAndTheRules(t *testing.T) {
	f := newJudgeFixture(t)
	ctx := context.Background()
	seen := f.prompts(t)
	if _, err := f.db.CreateWorkItem(ctx, domain.WorkItem{ProjectID: f.p.ID, DepartmentID: f.leg.ID, Title: "약관 검토"}); err != nil {
		t.Fatal(err)
	}
	f.share(t, "기획안", "h")
	f.settle(t)
	if len(*seen) == 0 {
		t.Fatal("no judgment ran")
	}
	p := (*seen)[0]
	for _, want := range []string{"법무팀 · 업무: 약관 검토", "합의나 전달을 완료 조건으로 쓰지 않는다", "의 대표로서"} {
		if !strings.Contains(p, want) {
			t.Fatalf("prompt misses %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "결과 파일에") {
		t.Fatalf("prompt still speaks of a result file:\n%s", p)
	}
}

// The plan prompt says what is really linked and makes no promise of a
// person reading it.
func TestPlanPromptListsLinkedDocuments(t *testing.T) {
	f := newJudgeFixture(t)
	ctx := context.Background()
	w, err := f.db.CreateWorkItem(ctx, domain.WorkItem{ProjectID: f.p.ID, DepartmentID: f.dev.ID, Title: "페이지 구현"})
	if err != nil {
		t.Fatal(err)
	}
	v := f.share(t, "기획안", "h")
	if err := f.db.LinkDocument(ctx, f.p.ID, w.ID, v.ID); err != nil {
		t.Fatal(err)
	}
	job, err := work.RequestPlan(ctx, f.db, f.p.ID, w.ID, "click")
	if err != nil {
		t.Fatal(err)
	}
	call, err := work.PlanKind{DB: f.db}.Prepare(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call.Prompt, "기획안 1판 (plan.md)") || strings.Contains(call.Prompt, "사람이 확인한 뒤") || !strings.Contains(call.Prompt, "연락할 수 없다") {
		t.Fatalf("prompt:\n%s", call.Prompt)
	}
}
