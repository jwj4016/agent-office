package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"agent-office/internal/providers"
)

func TestAICallsKeepTheTextAndStayInTheirService(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t, filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	f := &schemaFixture{db: db}
	now := Now()
	for _, p := range []string{"game", "estate"} {
		f.mustExec(t, `INSERT INTO projects (id, organization_id, name, created_at, updated_at) VALUES (?, 'org-default', ?, ?, ?)`, p, p, now, now)
	}
	id, err := db.StartCall(ctx, providers.CallRecord{ProjectID: "game", Kind: "judgment", Title: "판단 AI", Provider: "claude", Model: "asked",
		Instructions: "지시문", Prompt: "질문입니다", Context: json.RawMessage(`{"workspace":"/w"}`)})
	if err != nil {
		t.Fatal(err)
	}
	company, err := db.StartCall(ctx, providers.CallRecord{Kind: "intake", Provider: "claude", Prompt: "회사"})
	if err != nil {
		t.Fatal(err)
	}
	cost := 0.25
	if err := db.FinishCall(ctx, id, providers.CallResult{Status: "failed", Error: "한도", Model: "used", InputTokens: 100, OutputTokens: 7, CostUSD: &cost}); err != nil {
		t.Fatal(err)
	}

	page, err := db.AICalls(ctx, "game", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Calls) != 1 || page.Calls[0].ID != id {
		t.Fatalf("page = %+v", page)
	}
	c := page.Calls[0]
	if c.Status != "failed" || c.Error != "한도" || c.Model != "used" || c.InputTokens != 100 || c.OutputTokens != 7 || *c.CostUSD != 0.25 || c.PromptChars != 5 || c.InstructionChars != 3 || c.EndedAt == "" {
		t.Fatalf("call = %+v", c)
	}
	d, err := db.AICallDetail(ctx, "game", id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Prompt != "질문입니다" || d.Instructions != "지시문" || string(d.Context) != `{"workspace":"/w"}` {
		t.Fatalf("detail = %+v", d)
	}
	if _, err := db.AICallDetail(ctx, "estate", id); !errors.Is(err, ErrNotInProject) {
		t.Fatalf("another service must not read it: %v", err)
	}
	if page, err := db.AICalls(ctx, "", 0); err != nil || len(page.Calls) != 1 || page.Calls[0].ID != company || page.Calls[0].CostUSD != nil {
		t.Fatalf("company page = %+v (%v)", page, err)
	}

	if err := db.RecoverAICalls(ctx); err != nil {
		t.Fatal(err)
	}
	if d, err := db.AICallDetail(ctx, "", company); err != nil || d.Status != "interrupted" || d.EndedAt == "" {
		t.Fatalf("recovered = %+v (%v)", d, err)
	}
	if d, _ := db.AICallDetail(ctx, "game", id); d.Status != "failed" {
		t.Fatalf("a finished call must stay as it ended: %+v", d)
	}
}

func TestAICallsPageNewestFirst(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t, filepath.Join(t.TempDir(), "a.db"))
	defer db.Close()
	for i := range aiCallPageSize + 5 {
		if _, err := db.StartCall(ctx, providers.CallRecord{Kind: "plan", Provider: "claude", Prompt: fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := db.AICalls(ctx, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !first.HasMore || len(first.Calls) != aiCallPageSize || first.Calls[0].Sequence <= first.Calls[1].Sequence {
		t.Fatalf("first page: more=%v n=%d", first.HasMore, len(first.Calls))
	}
	second, err := db.AICalls(ctx, "", first.Calls[len(first.Calls)-1].Sequence)
	if err != nil {
		t.Fatal(err)
	}
	if second.HasMore || len(second.Calls) != 5 {
		t.Fatalf("second page: more=%v n=%d", second.HasMore, len(second.Calls))
	}
}
