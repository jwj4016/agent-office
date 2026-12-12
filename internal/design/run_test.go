package design

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"agent-office/internal/providers"
)

// promptOnly behaves like a real CLI agent: it sees only the prompt
// (not OutputSpec), so it can write the result only if the prompt says
// where. It writes to the first path it finds after "결과 파일 경로:".
type promptOnly struct {
	*providers.TestProvider
	content string
	reply   string
}

func (p promptOnly) Start(ctx context.Context, req providers.StartRequest) (providers.Session, error) {
	req.OutputSpec = nil
	if i := strings.Index(req.Prompt, "결과 파일 경로: "); i >= 0 && p.content != "" {
		path := strings.TrimSpace(strings.SplitN(req.Prompt[i+len("결과 파일 경로: "):], "\n", 2)[0])
		os.WriteFile(path, []byte(p.content), 0o600)
	}
	p.TestProvider.Scripts = map[string][]providers.Step{"x": {{Complete: &providers.CompletedPayload{Status: providers.StatusSucceeded, Text: p.reply}}}}
	req.Model = "x"
	return p.TestProvider.Start(ctx, req)
}

// Real-AI finding: the designer prompt must say where to write.
func TestRunTellsAgentWhereToWrite(t *testing.T) {
	raw, err := Run(context.Background(), promptOnly{TestProvider: &providers.TestProvider{}, content: `{"ok":true}`}, "", "목표")
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("Run = %s, %v", raw, err)
	}
}

// An agent that answers in text with a fenced JSON block still works.
func TestRunAcceptsFencedJSONReply(t *testing.T) {
	reply := "설계안입니다.\n```json\n{\"ok\": true}\n```\n"
	raw, err := Run(context.Background(), promptOnly{TestProvider: &providers.TestProvider{}, reply: reply}, "", "목표")
	if err != nil || strings.TrimSpace(string(raw)) != `{"ok": true}` {
		t.Fatalf("Run = %q, %v", raw, err)
	}
}

// replyOnlyAgent can answer without tools, and refuses to if not asked to.
type replyOnlyAgent struct {
	*providers.TestProvider
	got *providers.StartRequest
}

func (p replyOnlyAgent) Capabilities() providers.Capabilities {
	c := p.TestProvider.Capabilities()
	c.ReplyOnly = true
	return c
}

func (p replyOnlyAgent) Start(ctx context.Context, req providers.StartRequest) (providers.Session, error) {
	*p.got = req
	p.TestProvider.Scripts = map[string][]providers.Step{"x": {{Complete: &providers.CompletedPayload{Status: providers.StatusSucceeded, Text: `{"ok":true}`}}}}
	req.Model = "x"
	return p.TestProvider.Start(ctx, req)
}

// A provider that can answer without tools is asked to, and no file is
// mentioned.
func TestJSONCallUsesAReplyWhenTheProviderCan(t *testing.T) {
	var got providers.StartRequest
	raw, err := RunJSONCall(context.Background(), replyOnlyAgent{TestProvider: &providers.TestProvider{}, got: &got}, JSONCall{What: "판단", Prompt: "질문", Timeout: time.Minute})
	if err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("RunJSONCall = %s, %v", raw, err)
	}
	if !got.ReplyOnly || strings.Contains(got.Prompt, "결과 파일 경로") {
		t.Fatalf("request = %+v", got)
	}
}
