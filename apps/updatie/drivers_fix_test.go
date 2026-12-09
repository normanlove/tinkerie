package updatie

import (
	"context"
	"strings"
	"testing"
)

// The Surface Go 3 bug: the installer answered for nothing it was asked about, and
// every driver was left "waiting" while the summary looked like a calm "0 installed".
type silentDrivers struct{ *demoBackend }

func (s *silentDrivers) Install(ctx context.Context, ups []Update, emit func(Event)) error {
	emit(Event{ID: "some-id-that-matches-nothing", Stage: "skipped", Message: "x"})
	emit(Event{Stage: "log", Message: "installer said hello"})
	return nil
}

func TestDriversWithNoAnswerAreFailuresNotWaiting(t *testing.T) {
	d := fastDemo()
	e := newEngine(&silentDrivers{d})
	e.Fix(nil)
	waitIdle(t, e)
	s := e.snapshot()
	if s.Summary == nil || s.Summary.Installed != 0 || s.Summary.Failed != len(demoUpdates) {
		t.Fatalf("summary %+v", s.Summary)
	}
	for _, u := range s.Updates {
		if u.State != "failed" || !strings.Contains(u.Message, "Save log") {
			t.Errorf("%s: state %q message %q", u.ID, u.State, u.Message)
		}
	}
	joined := strings.Join(s.Log, "\n")
	if !strings.Contains(joined, "installer said hello") {
		t.Error("installer log lines should reach the activity log")
	}
}

func TestFailureTextGetsPlainWordsHint(t *testing.T) {
	d := fastDemo()
	d.failID = "u-wifi"
	e := newEngine(d)
	e.apply(Event{ID: "u-wifi", Stage: "failed", Message: "Windows could not install this driver (result 4, 0x80240016)."})
	for _, u := range e.snapshot().Updates {
		_ = u
	}
	if !strings.Contains(explain("code 0x80240016"), "Restart the computer") {
		t.Error("no hint for 0x80240016")
	}
}
