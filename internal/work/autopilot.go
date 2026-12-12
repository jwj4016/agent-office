package work

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"agent-office/internal/design"
	"agent-office/internal/domain"
	"agent-office/internal/providers"
	"agent-office/internal/storage"
)

// maxCheckMaterial bounds the results shown to the checking AI.
const maxCheckMaterial = 48 << 10

// CheckedResult is one output of the run being checked.
type CheckedResult struct{ Key, Text string }

// CheckerConfig wires the result checker to the app.
type CheckerConfig struct {
	DB        *storage.DB
	Providers func(domain.ProviderConnection) (providers.Provider, error)
	// Results reads a run's valid outputs as text.
	Results func(ctx context.Context, projectID, runID string) ([]CheckedResult, error)
	Call    Caller // design.RunJSONCall when nil
	// Wake tells the auto starter a verdict is in.
	Wake func()
}

// Checker has a separate AI compare finished runs of requests left to run
// alone with their work's done criteria, in the person's place.
type Checker struct {
	cfg  CheckerConfig
	wake chan struct{}
	tick time.Duration
}

func NewChecker(cfg CheckerConfig) *Checker {
	if cfg.Call == nil {
		cfg.Call = design.RunJSONCall
	}
	return &Checker{cfg: cfg, wake: make(chan struct{}, 1), tick: 2 * time.Second}
}

// Wake asks the checker to look soon; it never blocks.
func (k *Checker) Wake() {
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// Run recovers cut-off checks and serves new ones until ctx ends.
func (k *Checker) Run(ctx context.Context) error {
	if err := k.cfg.DB.RecoverChecks(ctx); err != nil {
		return err
	}
	tick := time.NewTicker(k.tick)
	defer tick.Stop()
	for {
		if _, err := k.Drain(ctx); err != nil && ctx.Err() == nil {
			log.Printf("work check: %v", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-k.wake:
		case <-tick.C:
		}
	}
}

// Drain handles waiting checks and reports how many it finished.
func (k *Checker) Drain(ctx context.Context) (int, error) {
	n := 0
	for ctx.Err() == nil {
		c, ok, err := k.cfg.DB.NextCheck(ctx)
		if err != nil || !ok {
			return n, err
		}
		if err := k.process(ctx, c); err != nil {
			return n, err
		}
		n++
	}
	return n, ctx.Err()
}

func (k *Checker) process(ctx context.Context, c storage.AutopilotCheck) error {
	db := k.cfg.DB
	verdict, err := k.judge(ctx, c)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		_, limited := providers.ParseLimit(err.Error(), time.Now())
		return db.RetryCheck(ctx, c, err.Error(), limited)
	}
	status := storage.CheckFailed
	if verdict.Pass {
		status = storage.CheckPassed
	}
	if err := db.FinishCheck(ctx, c, status, verdict.Reason, verdict.Fixes); err != nil {
		return err
	}
	if k.cfg.Wake != nil {
		k.cfg.Wake()
	}
	return nil
}

type checkVerdict struct {
	Pass   bool   `json:"pass"`
	Reason string `json:"reason"`
	Fixes  string `json:"fixes"`
}

func (k *Checker) judge(ctx context.Context, c storage.AutopilotCheck) (checkVerdict, error) {
	var v checkVerdict
	db := k.cfg.DB
	w, err := db.WorkItem(ctx, c.ProjectID, c.WorkItemID)
	if err != nil {
		return v, err
	}
	results, err := k.cfg.Results(ctx, c.ProjectID, c.RunID)
	if err != nil {
		return v, err
	}
	conn, err := db.Connection(ctx, c.ConnectionID)
	if err != nil {
		return v, err
	}
	prov, err := k.cfg.Providers(conn)
	if err != nil {
		return v, err
	}
	call := design.JSONCall{What: "결과 검증 AI: " + w.Title, Prompt: checkPrompt(w, results), Model: c.Model, Timeout: 10 * time.Minute,
		Schema: checkSchema(), Answer: "질문하지 말고 보이는 결과로 판단하세요."}
	raw, err := k.cfg.Call(providers.WithCallSource(ctx, providers.CallSource{ProjectID: c.ProjectID, Kind: "result_check", JobID: c.ID}), prov, call)
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("검증 결과를 읽을 수 없습니다: %w", err)
	}
	v.Reason, v.Fixes = strings.TrimSpace(v.Reason), strings.TrimSpace(v.Fixes)
	if v.Reason == "" {
		return v, errors.New("검증 결과에 이유가 없습니다")
	}
	return v, nil
}

func checkPrompt(w domain.WorkItem, results []CheckedResult) string {
	var b strings.Builder
	b.WriteString("# 결과 검증\n너는 이 업무를 수행하지 않은 별도의 검증자다. 아래 결과물이 완료 조건을 충족하는지만 판단한다.\n")
	b.WriteString("결과물에 보이지 않는 것을 있다고 추측하지 않는다. 충족을 확인할 수 없는 조건은 미충족으로 본다. 완료 조건에 없는 개선을 요구하지 않는다.\n\n")
	fmt.Fprintf(&b, "## 업무\n%s\n\n%s\n\n## 완료 조건\n%s\n\n## 결과물\n", w.Title, orNone(w.Description), orNone(w.DoneCriteria))
	if len(results) == 0 {
		b.WriteString("없음\n")
	} else {
		each := maxCheckMaterial / len(results)
		for _, r := range results {
			digest, _ := digestDocument(r.Text, each)
			fmt.Fprintf(&b, "### %s\n````\n%s\n````\n\n", r.Key, digest)
		}
	}
	b.WriteString(`
## 출력
결과는 JSON 객체 하나로 낸다.
{"pass": 완료 조건을 모두 충족하면 true, "reason": 판단 이유, "fixes": pass가 false일 때 고쳐야 할 점을 수행자가 바로 고칠 수 있게 적는다}
`)
	return b.String()
}

func checkSchema() json.RawMessage {
	b, _ := json.Marshal(map[string]any{"type": "object", "required": []string{"pass", "reason"}, "properties": map[string]any{
		"pass": map[string]any{"type": "boolean"}, "reason": map[string]any{"type": "string"}, "fixes": map[string]any{"type": "string"}}})
	return b
}

// pickChecker chooses who checks a run: another AI than its executor,
// on another connection when there is one.
func pickChecker(team []domain.Assignment, conns func(string) bool, executor domain.Assignment) (domain.Assignment, bool) {
	var other, same *domain.Assignment
	for i := range team {
		a := &team[i]
		if a.ActorKind != domain.ActorAI || a.ID == executor.ID || a.ConnectionID == "" || !conns(a.ConnectionID) {
			continue
		}
		if a.ConnectionID != executor.ConnectionID && other == nil {
			other = a
		}
		if same == nil {
			same = a
		}
	}
	switch {
	case other != nil:
		return *other, true
	case same != nil:
		return *same, true
	case executor.ConnectionID != "" && conns(executor.ConnectionID):
		return executor, true
	}
	return domain.Assignment{}, false
}

// pilotBudgetIssue says why a request has used up what it was given.
func (s *AutoStarter) pilotBudgetIssue(ctx context.Context, pilot domain.Autopilot, requestID string) (string, error) {
	tokens, cost, err := s.cfg.DB.AutopilotUsage(ctx, requestID)
	if err != nil {
		return "", err
	}
	p := pilot.Normalized()
	switch {
	case cost >= p.MaxCostUSD:
		return fmt.Sprintf("맡긴 비용 $%.2f에 닿아 멈췄습니다(사용 $%.2f). 이어서 하려면 직접 시작하세요", p.MaxCostUSD, cost), nil
	case tokens >= p.MaxTokens:
		return fmt.Sprintf("맡긴 토큰 %d개에 닿아 멈췄습니다(사용 %d개). 이어서 하려면 직접 시작하세요", p.MaxTokens, tokens), nil
	}
	return "", nil
}

// finishPiloted moves a run of a request left to run alone along after it
// ends: a separate AI checks it, and it closes, runs again with the fixes,
// or goes to the person with the reason.
func (s *AutoStarter) finishPiloted(ctx context.Context, a storage.AutoStart, w domain.WorkItem, status string, pilot domain.Autopilot, requestID string) (bool, error) {
	db := s.cfg.DB
	if domain.WorkClosed(w.Status) {
		return s.move(ctx, a, storage.AutoStartUpdate{Status: storage.AutoFinished, Note: "사람이 먼저 업무를 닫았습니다"})
	}
	if status != "succeeded" {
		return s.review(ctx, a, fmt.Sprintf("실행이 끝까지 가지 못했습니다(%s). 원인을 확인한 뒤 직접 시작하세요", status))
	}
	check, found, err := db.RunCheck(ctx, a.RunID)
	if err != nil {
		return false, err
	}
	if !found {
		return s.queueCheck(ctx, a, w, pilot, requestID)
	}
	note := func(kind, detail string) error {
		return db.AddAutopilotDecision(ctx, a.ProjectID, requestID, kind, detail)
	}
	switch check.Status {
	case storage.CheckPassed:
		if err := db.CompleteAutopilotWork(ctx, a.ProjectID, w.ID, "AI 검증 통과: "+check.Reason); err != nil {
			if errors.Is(err, storage.ErrInvalid) {
				return s.review(ctx, a, "검증은 통과했지만 업무를 닫지 못했습니다: "+uiReason(err))
			}
			return false, err
		}
		if err := note("check", fmt.Sprintf("‘%s’ 결과를 AI가 검증해 완료했습니다: %s", w.Title, check.Reason)); err != nil {
			return false, err
		}
		return s.move(ctx, a, storage.AutoStartUpdate{Status: storage.AutoFinished, Note: "AI 검증을 통과해 완료했습니다"})
	case storage.CheckFailed:
		return s.reworkPiloted(ctx, a, w, check, pilot, requestID, note)
	case storage.CheckError:
		return s.review(ctx, a, "결과를 검증하지 못했습니다: "+check.Reason)
	}
	return false, nil
}

func (s *AutoStarter) queueCheck(ctx context.Context, a storage.AutoStart, w domain.WorkItem, pilot domain.Autopilot, requestID string) (bool, error) {
	db := s.cfg.DB
	plan, _, err := db.WorkPlan(ctx, a.ProjectID, w.ID)
	if err != nil {
		return false, err
	}
	team, err := db.Assignments(ctx, a.ProjectID)
	if err != nil {
		return false, err
	}
	var executor domain.Assignment
	for _, m := range team {
		if m.ID == plan.AssignmentID {
			executor = m
		}
	}
	verified := func(id string) bool {
		c, err := db.Connection(ctx, id)
		return err == nil && (c.Provider == "test" || c.Verified())
	}
	checker, ok := pickChecker(team, verified, executor)
	if !ok {
		return s.review(ctx, a, "결과를 검증할 AI가 없어 사람이 확인합니다")
	}
	if err := db.CreateCheck(ctx, storage.AutopilotCheck{ProjectID: a.ProjectID, WorkItemID: w.ID, RunID: a.RunID,
		AssignmentID: checker.ID, ConnectionID: checker.ConnectionID, Model: checker.Model}); err != nil {
		return false, err
	}
	if s.cfg.WakeCheck != nil {
		s.cfg.WakeCheck()
	}
	return true, db.NoteAutoStart(ctx, a.ID, checker.DisplayName+"이(가) 결과를 검증합니다")
}

func (s *AutoStarter) reworkPiloted(ctx context.Context, a storage.AutoStart, w domain.WorkItem, check storage.AutopilotCheck, pilot domain.Autopilot,
	requestID string, note func(kind, detail string) error) (bool, error) {
	db := s.cfg.DB
	runs, err := db.WorkRunIDs(ctx, a.ProjectID, w.ID)
	if err != nil {
		return false, err
	}
	p := pilot.Normalized()
	if len(runs)-1 >= p.MaxRework {
		return s.review(ctx, a, fmt.Sprintf("재작업 %d회 뒤에도 완료 조건을 채우지 못했습니다: %s", p.MaxRework, check.Reason))
	}
	if issue, err := s.pilotBudgetIssue(ctx, pilot, requestID); err != nil || issue != "" {
		return s.reviewOrErr(ctx, a, issue, err)
	}
	if s.cfg.Rework == nil {
		return s.review(ctx, a, "다시 실행할 수 없어 사람이 확인합니다")
	}
	feedback := strings.TrimSpace(check.Fixes)
	if feedback == "" {
		feedback = check.Reason
	}
	runID, err := s.cfg.Rework(ctx, a.ProjectID, w.ID, feedback)
	if err != nil {
		return s.reviewOrErr(ctx, a, "다시 실행하지 못했습니다: "+uiReason(err), nil)
	}
	if err := note("rework", fmt.Sprintf("‘%s’ 결과가 완료 조건에 못 미쳐 다시 실행했습니다: %s", w.Title, check.Reason)); err != nil {
		return false, err
	}
	return s.move(ctx, a, storage.AutoStartUpdate{Status: storage.AutoStarted, RunID: runID, Note: "검증 의견을 담아 다시 실행했습니다"})
}
