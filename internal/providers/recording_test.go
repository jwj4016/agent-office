package providers

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

type fakeRecorder struct {
	mu       sync.Mutex
	started  []CallRecord
	finished map[string]CallResult
	done     chan struct{}
	startErr error
}

func newFakeRecorder() *fakeRecorder {
	return &fakeRecorder{finished: map[string]CallResult{}, done: make(chan struct{}, 8)}
}

func (f *fakeRecorder) StartCall(_ context.Context, c CallRecord) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return "", f.startErr
	}
	f.started = append(f.started, c)
	return "call-1", nil
}

func (f *fakeRecorder) FinishCall(_ context.Context, id string, r CallResult) error {
	f.mu.Lock()
	f.finished[id] = r
	f.mu.Unlock()
	f.done <- struct{}{}
	return nil
}

// stubProvider replays events; a closed release lets them go.
type stubProvider struct {
	events  []Event
	release chan struct{}
	err     error
}

func (p *stubProvider) Name() string               { return "stub" }
func (p *stubProvider) Capabilities() Capabilities { return Capabilities{} }
func (p *stubProvider) Resume(context.Context, StartRequest, string) (Session, error) {
	return nil, ErrUnsupported
}
func (p *stubProvider) Start(context.Context, StartRequest) (Session, error) {
	if p.err != nil {
		return nil, p.err
	}
	ch := make(chan Event)
	go func() {
		defer close(ch)
		if p.release != nil {
			<-p.release
		}
		for _, ev := range p.events {
			ch <- ev
		}
	}()
	return &stubSession{ch: ch, onCancel: p.release}, nil
}

type stubSession struct {
	ch       chan Event
	onCancel chan struct{}
	once     sync.Once
}

func (s *stubSession) Events() <-chan Event                    { return s.ch }
func (s *stubSession) Respond(context.Context, Response) error { return nil }
func (s *stubSession) Cancel(context.Context) error {
	s.once.Do(func() {
		if s.onCancel != nil {
			close(s.onCancel)
		}
	})
	return nil
}

func event(kind string, payload any) Event {
	raw, _ := json.Marshal(payload)
	return Event{Kind: kind, Payload: raw}
}

func finished(status string) []Event {
	cost := 0.5
	return []Event{
		event(KindStarted, StartedPayload{Model: "used-model"}),
		event(KindUsage, UsagePayload{InputTokens: 1, OutputTokens: 1}),
		event(KindUsage, UsagePayload{InputTokens: 10, OutputTokens: 2, CostUSD: &cost}),
		event(KindCompleted, CompletedPayload{Status: status, Error: "이유"}),
	}
}

func recordedRequest() StartRequest {
	return StartRequest{ProjectID: "prj", RunID: "run", StepAttemptID: "att", StepID: "work", Model: "asked", Instructions: "지시", Prompt: "질문",
		Workspace: "/work", OutputSpec: []OutputSpec{{Key: "report"}}}
}

func drainEvents(s Session) []Event {
	var out []Event
	for ev := range s.Events() {
		out = append(out, ev)
	}
	return out
}

func TestRecordedKeepsWhatWasSentAndHowItEnded(t *testing.T) {
	rec := newFakeRecorder()
	p := Recorded(&stubProvider{events: finished(StatusFailed)}, rec, t.Logf, nil)
	s, err := p.Start(context.Background(), recordedRequest())
	if err != nil {
		t.Fatal(err)
	}
	if evs := drainEvents(s); len(evs) != 4 || evs[3].Kind != KindCompleted {
		t.Fatalf("events must pass through unchanged: %+v", evs)
	}
	<-rec.done
	c := rec.started[0]
	if c.Instructions != "지시" || c.Prompt != "질문" || c.ProjectID != "prj" || c.RunID != "run" || c.Kind != CallKindRun || c.Provider != "stub" {
		t.Fatalf("record = %+v", c)
	}
	var details struct {
		Workspace string   `json:"workspace"`
		Outputs   []string `json:"outputs"`
	}
	if err := json.Unmarshal(c.Context, &details); err != nil || details.Workspace != "/work" || details.Outputs[0] != "report" {
		t.Fatalf("context = %s (%v)", c.Context, err)
	}
	r := rec.finished["call-1"]
	if r.Status != StatusFailed || r.Error != "이유" || r.Model != "used-model" || r.InputTokens != 10 || r.OutputTokens != 2 || *r.CostUSD != 0.5 {
		t.Fatalf("result = %+v", r)
	}
}

func TestRecordedUsesTheCallersSourceForCallsOutsideRuns(t *testing.T) {
	rec := newFakeRecorder()
	p := Recorded(&stubProvider{events: finished(StatusSucceeded)}, rec, t.Logf, nil)
	ctx := WithCallSource(context.Background(), CallSource{ProjectID: "prj-real", Kind: "judgment", JobID: "job"})
	ctx = WithCallSource(ctx, CallSource{Title: "판단 AI"})
	s, err := p.Start(ctx, StartRequest{ProjectID: jobProject, RunID: jobProject, StepAttemptID: "design-1", StepID: "result", Prompt: "질문"})
	if err != nil {
		t.Fatal(err)
	}
	drainEvents(s)
	<-rec.done
	c := rec.started[0]
	if c.ProjectID != "prj-real" || c.Kind != "judgment" || c.Title != "판단 AI" || c.JobID != "job" || c.RunID != "" {
		t.Fatalf("record = %+v", c)
	}
}

func TestRecordedSkipsTheConnectionCheck(t *testing.T) {
	rec := newFakeRecorder()
	p := Recorded(&stubProvider{}, rec, t.Logf, nil)
	s, err := p.Start(context.Background(), StartRequest{ProjectID: connectionTestProject, RunID: "x", StepAttemptID: "y"})
	if err != nil {
		t.Fatal(err)
	}
	drainEvents(s)
	if len(rec.started) != 0 {
		t.Fatalf("recorded %+v", rec.started)
	}
}

func TestRecordingFailureDoesNotStopTheCall(t *testing.T) {
	rec := newFakeRecorder()
	rec.startErr = errors.New("disk full")
	p := Recorded(&stubProvider{events: finished(StatusSucceeded)}, rec, t.Logf, nil)
	s, err := p.Start(context.Background(), recordedRequest())
	if err != nil {
		t.Fatal(err)
	}
	if evs := drainEvents(s); len(evs) != 4 {
		t.Fatalf("the call should still run: %+v", evs)
	}
}

func TestRecordedNotesACallThatCouldNotStart(t *testing.T) {
	rec := newFakeRecorder()
	p := Recorded(&stubProvider{err: errors.New("no node")}, rec, t.Logf, nil)
	if _, err := p.Start(context.Background(), recordedRequest()); err == nil {
		t.Fatal("want the start error")
	}
	<-rec.done
	if r := rec.finished["call-1"]; r.Status != StatusFailed || r.Error != "no node" {
		t.Fatalf("result = %+v", r)
	}
}

// A reader that stops after cancelling must not leave the record open.
func TestRecordedFinishesAfterTheReaderLeaves(t *testing.T) {
	rec := newFakeRecorder()
	evs := make([]Event, 0, 601)
	for range 600 {
		evs = append(evs, event(KindMessage, TextPayload{Text: "x"}))
	}
	evs = append(evs, event(KindCompleted, CompletedPayload{Status: StatusCancelled}))
	p := Recorded(&stubProvider{events: evs, release: make(chan struct{})}, rec, t.Logf, nil)
	s, err := p.Start(context.Background(), recordedRequest())
	if err != nil {
		t.Fatal(err)
	}
	s.Cancel(context.Background())
	<-rec.done
	if st := rec.finished["call-1"].Status; st != StatusCancelled {
		t.Fatalf("status = %q", st)
	}
}
