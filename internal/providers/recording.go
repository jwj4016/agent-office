package providers

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// connectionTestProject marks the connection check's one-word call, which
// is not work anyone needs to review.
const connectionTestProject = "connection-test"

// jobProject is the placeholder project of calls made outside a run; their
// real service comes from the CallSource.
const jobProject = "design"

// CallSource says what a provider call is for. Callers that are not a
// run's step put it on the context; a run's identity comes from the request.
type CallSource struct {
	ProjectID string
	Kind      string
	Title     string
	JobID     string
}

// Kinds of call recorded when the caller does not say otherwise.
const (
	CallKindRun   = "run"
	CallKindOther = "other"
)

type callSourceKey struct{}

// WithCallSource adds to the context's source; empty fields keep what an
// outer caller already said.
func WithCallSource(ctx context.Context, s CallSource) context.Context {
	cur := callSourceOf(ctx)
	if s.ProjectID != "" {
		cur.ProjectID = s.ProjectID
	}
	if s.Kind != "" {
		cur.Kind = s.Kind
	}
	if s.Title != "" {
		cur.Title = s.Title
	}
	if s.JobID != "" {
		cur.JobID = s.JobID
	}
	return context.WithValue(ctx, callSourceKey{}, cur)
}

func callSourceOf(ctx context.Context) CallSource {
	s, _ := ctx.Value(callSourceKey{}).(CallSource)
	return s
}

// CallRecord is what was sent. Context holds the folders and outputs the
// call was given, which are part of the question too.
type CallRecord struct {
	ProjectID, Kind, Title, RunID, StepAttemptID, JobID string
	Provider, Model, Instructions, Prompt               string
	Context                                             json.RawMessage
}

// CallResult is how a recorded call ended.
type CallResult struct {
	Status, Error, Model      string
	InputTokens, OutputTokens int64
	CostUSD                   *float64
}

// CallRecorder stores calls. Failing to record never stops the call.
type CallRecorder interface {
	StartCall(ctx context.Context, c CallRecord) (string, error)
	FinishCall(ctx context.Context, id string, r CallResult) error
}

// Recorded makes p store every call's instructions, prompt and outcome.
func Recorded(p Provider, rec CallRecorder, logf func(string, ...any), onLimit func(until time.Time, reason string)) Provider {
	return &recordedProvider{Provider: p, rec: rec, logf: logf, onLimit: onLimit}
}

type recordedProvider struct {
	Provider
	rec  CallRecorder
	logf func(string, ...any)
	// onLimit hears that the account hit a usage limit.
	onLimit func(until time.Time, reason string)
}

func (p *recordedProvider) Start(ctx context.Context, req StartRequest) (Session, error) {
	return p.record(ctx, req, func() (Session, error) { return p.Provider.Start(ctx, req) })
}

func (p *recordedProvider) Resume(ctx context.Context, req StartRequest, sessionID string) (Session, error) {
	return p.record(ctx, req, func() (Session, error) { return p.Provider.Resume(ctx, req, sessionID) })
}

func (p *recordedProvider) record(ctx context.Context, req StartRequest, start func() (Session, error)) (Session, error) {
	if req.ProjectID == connectionTestProject {
		return start()
	}
	// The call's own context may already be ending; its record must not.
	store := context.WithoutCancel(ctx)
	id, err := p.rec.StartCall(store, callRecordFor(ctx, p.Name(), req))
	if err != nil {
		p.logf("ai call record: %v", err)
		return start()
	}
	s, err := start()
	if err != nil {
		if ferr := p.rec.FinishCall(store, id, CallResult{Status: StatusFailed, Error: err.Error()}); ferr != nil {
			p.logf("ai call record: %v", ferr)
		}
		return nil, err
	}
	return watchCall(store, s, id, p.rec, p.logf, p.onLimit), nil
}

func callRecordFor(ctx context.Context, provider string, req StartRequest) CallRecord {
	src := callSourceOf(ctx)
	c := CallRecord{ProjectID: src.ProjectID, Kind: src.Kind, Title: src.Title, JobID: src.JobID,
		Provider: provider, Model: req.Model, Instructions: req.Instructions, Prompt: req.Prompt}
	if req.ProjectID != jobProject {
		if c.ProjectID == "" {
			c.ProjectID = req.ProjectID
		}
		c.RunID, c.StepAttemptID = req.RunID, req.StepAttemptID
	}
	if c.Kind == "" {
		c.Kind = CallKindOther
		if c.RunID != "" {
			c.Kind = CallKindRun
		}
	}
	if c.Title == "" {
		c.Title = req.StepID
	}
	outputs := make([]string, 0, len(req.OutputSpec))
	for _, o := range req.OutputSpec {
		outputs = append(outputs, o.Key)
	}
	inputs := make([]string, 0, len(req.InputManifest))
	for _, in := range req.InputManifest {
		inputs = append(inputs, in.Name)
	}
	c.Context, _ = json.Marshal(map[string]any{"workspace": req.Workspace, "writableDirs": req.WritableDirs, "readableDirs": req.ReadableDirs,
		"sandbox": req.Policy.Sandbox, "inputs": inputs, "outputs": outputs})
	return c
}

// recordedSession passes events on unchanged while noting how the call goes.
type recordedSession struct {
	Session
	out       chan Event
	cancelled chan struct{}
	once      sync.Once
}

func (s *recordedSession) Events() <-chan Event { return s.out }

func (s *recordedSession) Cancel(ctx context.Context) error {
	s.once.Do(func() { close(s.cancelled) })
	return s.Session.Cancel(ctx)
}

func watchCall(store context.Context, inner Session, id string, rec CallRecorder, logf func(string, ...any), onLimit func(time.Time, string)) Session {
	s := &recordedSession{Session: inner, out: make(chan Event, 256), cancelled: make(chan struct{})}
	go func() {
		defer close(s.out)
		r := CallResult{Status: StatusInterrupted}
		for ev := range inner.Events() {
			noteEvent(&r, ev)
			// Before the reader hears of the end, so it finds the hold.
			if ev.Kind == KindCompleted && r.Status == StatusFailed && onLimit != nil {
				if until, ok := ParseLimit(r.Error, time.Now()); ok {
					onLimit(until, r.Error)
				}
			}
			s.forward(ev)
		}
		if err := rec.FinishCall(store, id, r); err != nil {
			logf("ai call record: %v", err)
		}
	}()
	return s
}

// forward waits for the reader until the call is cancelled. After that the
// reader may already be gone, so a full buffer drops the event instead of
// leaving the call's record unfinished.
func (s *recordedSession) forward(ev Event) {
	select {
	case s.out <- ev:
		return
	case <-s.cancelled:
	}
	select {
	case s.out <- ev:
	default:
	}
}

func noteEvent(r *CallResult, ev Event) {
	switch ev.Kind {
	case KindStarted:
		var p StartedPayload
		if json.Unmarshal(ev.Payload, &p) == nil && p.Model != "" {
			r.Model = p.Model
		}
	case KindUsage:
		var p UsagePayload
		if json.Unmarshal(ev.Payload, &p) == nil {
			// Providers report running totals for the session.
			r.InputTokens, r.OutputTokens, r.CostUSD = p.InputTokens, p.OutputTokens, p.CostUSD
		}
	case KindCompleted:
		var p CompletedPayload
		if json.Unmarshal(ev.Payload, &p) == nil && p.Status != "" {
			r.Status, r.Error = p.Status, p.Error
		}
	}
}
