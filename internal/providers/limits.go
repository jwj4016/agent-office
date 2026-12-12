package providers

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// limitCheckAgain is how long to wait when a limit message names no time.
const limitCheckAgain = 30 * time.Minute

var (
	limitMessage = regexp.MustCompile(`(?i)hit your [a-z0-9-]*\s*(session|usage|weekly|daily|monthly|rate)?\s*limit|(usage|session|weekly) limit (reached|exceeded)|limit reached.*resets?`)
	limitClock   = regexp.MustCompile(`(?i)resets?\s+(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)(?:\s*\(([^)]+)\))?`)
	limitAfter   = regexp.MustCompile(`(?i)(?:try again|resets?)\s+in\s+(?:(\d+)\s*h(?:ours?|rs?)?)?\s*(?:(\d+)\s*m(?:in(?:ute)?s?)?)?`)
)

// ParseLimit reads a provider's failure text. It reports whether the
// account hit a usage limit and when to try again.
func ParseLimit(msg string, now time.Time) (time.Time, bool) {
	if !limitMessage.MatchString(msg) {
		return time.Time{}, false
	}
	if m := limitClock.FindStringSubmatch(msg); m != nil {
		return nextClock(m, now), true
	}
	if m := limitAfter.FindStringSubmatch(msg); m != nil && (m[1] != "" || m[2] != "") {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		return now.Add(time.Duration(h)*time.Hour + time.Duration(min)*time.Minute + time.Minute), true
	}
	return now.Add(limitCheckAgain), true
}

// nextClock is the next time the named hour comes round, a minute late so
// the provider has really reset.
func nextClock(m []string, now time.Time) time.Time {
	h, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	h %= 12
	if strings.EqualFold(m[3], "pm") {
		h += 12
	}
	loc := now.Location()
	if m[4] != "" {
		if l, err := time.LoadLocation(strings.TrimSpace(m[4])); err == nil {
			loc = l
		}
	}
	local := now.In(loc)
	at := time.Date(local.Year(), local.Month(), local.Day(), h, minute, 0, 0, loc)
	if !at.After(local) {
		at = at.AddDate(0, 0, 1)
	}
	return at.Add(time.Minute)
}
