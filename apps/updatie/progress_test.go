package updatie

import (
	"testing"
	"time"
)

func TestDriverProgressIsMonotonicAndCompletes(t *testing.T) {
	be := fastDemo()
	be.delay = 25 * time.Millisecond
	e := newEngine(be)
	e.Fix(nil)
	last, seenMid, stages := -1, false, map[string]bool{}
	for i := 0; i < 2000; i++ {
		s := e.snapshot()
		if s.Percent < last {
			t.Fatalf("bar went backwards: %d -> %d (phase %s)", last, s.Percent, s.Phase)
		}
		last = s.Percent
		if s.Busy {
			stages[s.Stage] = true
			if s.Percent > 30 && s.Percent < 90 {
				seenMid = true
			}
		}
		if !s.Busy && s.Phase == "done" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if last != 100 {
		t.Errorf("finished at %d%%, want 100", last)
	}
	if !seenMid || len(stages) < 4 {
		t.Errorf("bar should move through the install: mid=%v stages=%v", seenMid, stages)
	}
}

func TestDriverCheckRunUsesWholeBar(t *testing.T) {
	be := fastDemo()
	be.delay = 20 * time.Millisecond
	e := newEngine(be)
	e.Check()
	max := 0
	for i := 0; i < 1000; i++ {
		s := e.snapshot()
		if s.Percent > max {
			max = s.Percent
		}
		if !s.Busy && s.Phase == "done" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if max < 30 || e.snapshot().Percent != 100 {
		t.Errorf("check run peaked at %d, ended %d", max, e.snapshot().Percent)
	}
}

func TestOSProgressForInstallAndFix(t *testing.T) {
	be := fastOS("windows")
	be.delay = 25 * time.Millisecond
	e := newOSEngine(be)
	e.Check()
	waitOS(t, e)
	e.FixBlockers(nil)
	last, sawFix := -1, false
	for i := 0; i < 2000; i++ {
		s := e.snapshot()
		if s.Percent < last {
			t.Fatalf("fix bar went backwards %d -> %d (%s)", last, s.Percent, s.Phase)
		}
		last = s.Percent
		if s.Busy && s.Phase == "fixing" && s.Percent > 0 && s.Percent <= 80 {
			sawFix = true
		}
		if !s.Busy {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !sawFix || last != 100 {
		t.Errorf("fix run: sawFix=%v last=%d", sawFix, last)
	}
	e.Install(nil)
	last, mid := -1, false
	for i := 0; i < 2000; i++ {
		s := e.snapshot()
		if s.Percent < last {
			t.Fatalf("install bar went backwards %d -> %d", last, s.Percent)
		}
		last = s.Percent
		if s.Busy && s.Percent > 10 && s.Percent < 90 {
			mid = true
		}
		if !s.Busy {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !mid || last != 100 {
		t.Errorf("install run: mid=%v last=%d", mid, last)
	}
}

func TestIdleBarIsEmpty(t *testing.T) {
	if p, _ := driverProgress(State{Phase: "idle"}); p != 0 {
		t.Error("idle drivers bar should be empty")
	}
	if p, _ := osProgress(OSState{Phase: "error"}); p != 0 {
		t.Error("error bar should be empty")
	}
}
