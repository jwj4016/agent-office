package providers

import (
	"testing"
	"time"
)

func TestParseLimit(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Skip(err)
	}
	now := time.Date(2026, 11, 3, 22, 45, 0, 0, seoul)
	for _, c := range []struct {
		msg  string
		want time.Time
	}{
		{"You've hit your session limit · resets 3:10am (Asia/Seoul)", time.Date(2026, 11, 4, 3, 11, 0, 0, seoul)},
		{"You've hit your weekly limit · resets 11pm (Asia/Seoul)", time.Date(2026, 11, 3, 23, 1, 0, 0, seoul)},
		{"You've hit your usage limit. Try again in 2h 5m.", now.Add(2*time.Hour + 6*time.Minute)},
		{"You've hit your limit", now.Add(limitCheckAgain)},
		{"Usage limit reached", now.Add(limitCheckAgain)},
	} {
		got, ok := ParseLimit(c.msg, now)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%q = %v, %v; want %v", c.msg, got, ok, c.want)
		}
	}
	for _, msg := range []string{"", "stream ended without a result", "세션 턴 상한(40회)에 닿아 멈췄습니다", "rate limiter module failed to compile"} {
		if _, ok := ParseLimit(msg, now); ok {
			t.Errorf("%q is not a usage limit", msg)
		}
	}
}

func TestRecordedTellsAboutALimitBeforeTheReaderSeesTheEnd(t *testing.T) {
	rec := newFakeRecorder()
	var told []string
	evs := []Event{event(KindCompleted, CompletedPayload{Status: StatusFailed, Error: "You've hit your session limit · resets 3:10am (Asia/Seoul)"})}
	p := Recorded(&stubProvider{events: evs}, rec, t.Logf, func(_ time.Time, reason string) { told = append(told, reason) })
	s, err := p.Start(t.Context(), recordedRequest())
	if err != nil {
		t.Fatal(err)
	}
	<-s.Events()
	if len(told) != 1 {
		t.Fatalf("told = %v when the completion arrived", told)
	}
	<-rec.done
}
