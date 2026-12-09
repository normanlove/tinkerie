package updatie

// The "System update" tab: find out which version of Windows, Linux or macOS
// this computer runs, why it may not be offered the next version, and fetch
// and install it without waiting for the operating system's own schedule.
// Like the Drivers tab, it never restarts the computer by itself.

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// OSInfo describes the system Updatie is running on.
type OSInfo struct {
	Family   string `json:"family"` // windows, linux, mac
	Name     string `json:"name"`   // "Windows 11 Pro", "Ubuntu 22.04.5 LTS", "macOS Sonoma"
	Version  string `json:"version"`
	Build    string `json:"build,omitempty"`
	Edition  string `json:"edition,omitempty"`
	Arch     string `json:"arch,omitempty"`
	Support  string `json:"support"` // supported, ended, unknown
	Note     string `json:"note,omitempty"`
	Newest   string `json:"newest,omitempty"` // newest version Updatie knows about / found
	UpToDate bool   `json:"upToDate"`
}

// Blocker is something that can stop the system being offered a newer version.
type Blocker struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	Severity string `json:"severity"` // block, warn, info
	Fixable  bool   `json:"fixable"`
	Fixed    bool   `json:"fixed"`
	Message  string `json:"message,omitempty"`
}

// Check is one line of the "is this computer ready" list (Windows 11 needs).
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// OSUpdate is one way to move the system forward.
type OSUpdate struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Kind        string  `json:"kind"` // feature (new version), release (distro upgrade), packages, quality, installer
	Version     string  `json:"version,omitempty"`
	SizeMB      float64 `json:"sizeMB,omitempty"`
	Method      string  `json:"method"` // what does the work: wu, assistant, apt, dnf-upgrade, softwareupdate...
	Note        string  `json:"note,omitempty"`
	Recommended bool    `json:"recommended"`
	Selected    bool    `json:"selected"`
	State       string  `json:"state"` // "", waiting, downloading, installing, done, failed, skipped
	Message     string  `json:"message,omitempty"`
	Restart     bool    `json:"restart,omitempty"`
}

// OSCheck is everything a backend learns in one look.
type OSCheck struct {
	Info     OSInfo     `json:"info"`
	Blockers []Blocker  `json:"blockers"`
	Checks   []Check    `json:"checks"`
	Updates  []OSUpdate `json:"updates"`
	Notes    []string   `json:"notes"`
	// FinalStep, when set, is a step only the person should take (Fedora's
	// "restart and install", opening the macOS installer).
	FinalStep string `json:"finalStep,omitempty"`
}

// osBackend is the part that differs per system.
type osBackend interface {
	Name() string
	Admin() bool
	Check(ctx context.Context, emit func(string)) (OSCheck, error)
	Fix(ctx context.Context, b Blocker) error
	// Install does the chosen updates, one at a time. It must never restart the computer.
	Install(ctx context.Context, ups []OSUpdate, emit func(Event)) error
	Restart(ctx context.Context, delaySec int) error
	CancelRestart(ctx context.Context) error
}

// OSState is what the System update tab shows.
type OSState struct {
	Phase         string     `json:"phase"` // idle, checking, fixing, installing, done, error
	Busy          bool       `json:"busy"`
	Checked       bool       `json:"checked"`
	Family        string     `json:"family"`
	Info          OSInfo     `json:"info"`
	Blockers      []Blocker  `json:"blockers"`
	Checks        []Check    `json:"checks"`
	Updates       []OSUpdate `json:"updates"`
	Notes         []string   `json:"notes"`
	FinalStep     string     `json:"finalStep,omitempty"`
	Log           []string   `json:"log"`
	Error         string     `json:"error,omitempty"`
	Summary       string     `json:"summary,omitempty"`
	RestartNeeded bool       `json:"restartNeeded"`
	RestartAt     string     `json:"restartAt,omitempty"`
	Admin         bool       `json:"admin"`
	Seq           int        `json:"seq"`
	Run           string     `json:"run"`     // check, fix or install
	Percent       int        `json:"percent"` // overall progress of the run, 0-100
	Stage         string     `json:"stage"`   // what it is doing now, in words
}

type osEngine struct {
	be     backend2
	mu     sync.Mutex
	st     OSState
	cancel context.CancelFunc
}

// backend2 is just a shorter name used inside this file.
type backend2 = osBackend

func newOSEngine(be osBackend) *osEngine {
	e := &osEngine{be: be}
	e.st = OSState{Phase: "idle", Blockers: []Blocker{}, Checks: []Check{}, Updates: []OSUpdate{}, Notes: []string{}, Log: []string{}, Admin: be.Admin()}
	return e
}

func (e *osEngine) snapshot() OSState {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.st
	s.Blockers = append([]Blocker{}, e.st.Blockers...)
	s.Checks = append([]Check{}, e.st.Checks...)
	s.Updates = append([]OSUpdate{}, e.st.Updates...)
	s.Notes = append([]string{}, e.st.Notes...)
	s.Log = append([]string{}, e.st.Log...)
	s.Percent, s.Stage = osProgress(s)
	return s
}

func (e *osEngine) busy() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st.Busy
}

func (e *osEngine) set(f func(s *OSState)) {
	e.mu.Lock()
	f(&e.st)
	e.st.Seq++
	e.mu.Unlock()
}

func (e *osEngine) logf(format string, a ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, a...)
	e.set(func(s *OSState) {
		s.Log = append(s.Log, line)
		if len(s.Log) > 400 {
			s.Log = s.Log[len(s.Log)-400:]
		}
	})
}

func (e *osEngine) start(phase, run string) (context.Context, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.st.Busy {
		return nil, false
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	e.st.Busy = true
	e.st.Phase = phase
	e.st.Run = run
	e.st.Error = ""
	e.st.Seq++
	return ctx, true
}

func (e *osEngine) finish(phase, errText string) {
	e.mu.Lock()
	e.st.Busy = false
	e.st.Phase = phase
	e.st.Error = errText
	e.st.Seq++
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	e.mu.Unlock()
}

// Cancel stops after the update being installed now.
func (e *osEngine) Cancel() {
	e.mu.Lock()
	c, busy := e.cancel, e.st.Busy
	e.mu.Unlock()
	if busy && c != nil {
		e.logf("Stopping after the update being installed now…")
		c()
	}
}

func (e *osEngine) doCheck(ctx context.Context) error {
	e.set(func(s *OSState) { s.Phase = "checking" })
	e.logf("Looking at this computer's system and asking for updates…")
	res, err := e.be.Check(ctx, func(m string) { e.logf("%s", m) })
	if err != nil {
		return err
	}
	e.set(func(s *OSState) {
		keep := map[string]OSUpdate{}
		for _, u := range s.Updates {
			keep[u.ID] = u
		}
		for i := range res.Updates {
			u := &res.Updates[i]
			u.Selected = u.Recommended || u.Kind == "packages" || u.Kind == "quality"
			if old, ok := keep[u.ID]; ok && (old.State == "done") {
				u.State, u.Message = old.State, old.Message
			}
		}
		s.Info, s.Blockers, s.Checks, s.Updates, s.Notes = res.Info, nonNilB(res.Blockers), nonNilC(res.Checks), nonNilU(res.Updates), nonNilS(res.Notes)
		s.FinalStep = res.FinalStep
		s.Family = res.Info.Family
		s.Checked = true
	})
	nb := 0
	for _, b := range res.Blockers {
		if b.Severity == "block" && !b.Fixed {
			nb++
		}
	}
	e.logf("%s %s: %d update option%s found, %d thing%s that can hold updates back.", res.Info.Name, res.Info.Version, len(res.Updates), plural(len(res.Updates)), nb, plural(nb))
	return nil
}

func nonNilB(x []Blocker) []Blocker {
	if x == nil {
		return []Blocker{}
	}
	return x
}
func nonNilC(x []Check) []Check {
	if x == nil {
		return []Check{}
	}
	return x
}
func nonNilU(x []OSUpdate) []OSUpdate {
	if x == nil {
		return []OSUpdate{}
	}
	return x
}
func nonNilS(x []string) []string {
	if x == nil {
		return []string{}
	}
	return x
}

// Check looks at the system and installs nothing.
func (e *osEngine) Check() bool {
	ctx, ok := e.start("checking", "check")
	if !ok {
		return false
	}
	go func() {
		if err := e.doCheck(ctx); err != nil {
			e.finish("error", err.Error())
			return
		}
		e.finish("done", "")
	}()
	return true
}

// FixBlockers removes the chosen blockers (all fixable ones when ids is empty), then checks again.
func (e *osEngine) FixBlockers(ids []string) bool {
	ctx, ok := e.start("fixing", "fix")
	if !ok {
		return false
	}
	go func() {
		want := map[string]bool{}
		for _, id := range ids {
			want[id] = true
		}
		st := e.snapshot()
		n, failed := 0, 0
		for _, b := range st.Blockers {
			if !b.Fixable || b.Fixed || (len(want) > 0 && !want[b.ID]) {
				continue
			}
			e.logf("Fixing: %s", b.Title)
			err := e.be.Fix(ctx, b)
			e.set(func(s *OSState) {
				for i := range s.Blockers {
					if s.Blockers[i].ID == b.ID {
						if err != nil {
							s.Blockers[i].Message = explain(err.Error())
						} else {
							s.Blockers[i].Fixed = true
							s.Blockers[i].Message = "Fixed"
						}
					}
				}
			})
			if err != nil {
				failed++
				e.logf("Could not fix %q: %v", b.Title, err)
			} else {
				n++
			}
		}
		e.logf("Fixed %d, could not fix %d. Checking again…", n, failed)
		if err := e.doCheck(ctx); err != nil {
			e.finish("error", err.Error())
			return
		}
		e.finish("done", "")
	}()
	return true
}

// Install does the selected updates (all selected ones when ids is empty). Never restarts.
func (e *osEngine) Install(ids []string) bool {
	ctx, ok := e.start("installing", "install")
	if !ok {
		return false
	}
	go func() {
		if !e.be.Admin() && e.be.Name() != "linux" && e.be.Name() != "mac" {
			e.finish("error", "Updatie needs to run as administrator to install system updates. Close it and open it again, then choose Yes when Windows asks.")
			return
		}
		want := map[string]bool{}
		for _, id := range ids {
			want[id] = true
		}
		var todo []OSUpdate
		e.set(func(s *OSState) {
			s.RestartNeeded = false
			s.RestartAt = ""
			s.Summary = ""
			for i := range s.Updates {
				u := &s.Updates[i]
				sel := u.Selected
				if len(want) > 0 {
					sel = want[u.ID]
				}
				u.Selected = sel
				u.Message = ""
				if sel && u.State != "done" {
					u.State = "waiting"
					todo = append(todo, *u)
				} else if !sel {
					u.State = ""
				}
			}
		})
		if len(todo) == 0 {
			e.set(func(s *OSState) { s.Summary = "Nothing was chosen to install." })
			e.finish("done", "")
			return
		}
		e.logf("Installing %d item%s. The computer will NOT restart.", len(todo), plural(len(todo)))
		err := e.be.Install(ctx, todo, func(ev Event) { e.applyOS(ev) })
		if err != nil {
			e.logf("Install stopped: %v", explain(err.Error()))
		}
		e.set(func(s *OSState) {
			for i := range s.Updates {
				u := &s.Updates[i]
				if u.State == "waiting" || u.State == "downloading" || u.State == "installing" {
					if ctx.Err() != nil {
						u.State, u.Message = "skipped", "Stopped before this one."
					} else {
						u.State, u.Message = "failed", "Nothing came back for this one. See the activity log (Save log)."
					}
				}
			}
		})
		done, failed := 0, 0
		e.set(func(s *OSState) {
			for _, u := range s.Updates {
				switch u.State {
				case "done":
					done++
				case "failed":
					failed++
				}
			}
			s.Summary = fmt.Sprintf("Finished: %d installed", done)
			if failed > 0 {
				s.Summary += fmt.Sprintf(", %d failed", failed)
			}
			s.Summary += "."
			if s.RestartNeeded {
				s.Summary += " Restart the computer when you're ready to finish the job."
			}
		})
		e.logf("%s", e.snapshot().Summary)
		e.finish("done", "")
	}()
	return true
}

func (e *osEngine) applyOS(ev Event) {
	if ev.Stage == "log" {
		e.logf("%s", ev.Message)
		return
	}
	if ev.Stage == "failed" || ev.Stage == "skipped" {
		ev.Message = explain(ev.Message)
	}
	title := ""
	e.set(func(s *OSState) {
		for i := range s.Updates {
			u := &s.Updates[i]
			if u.ID != ev.ID {
				continue
			}
			title = u.Title
			u.State = ev.Stage
			if ev.Message != "" {
				u.Message = ev.Message
			}
			if ev.Reboot {
				u.Restart = true
				s.RestartNeeded = true
			}
			break
		}
	})
	if title == "" {
		return
	}
	switch ev.Stage {
	case "downloading":
		e.logf("Downloading %s", title)
	case "installing":
		e.logf("Installing %s", title)
	case "done":
		e.logf("Done: %s%s %s", title, ifStr(ev.Reboot, " (needs a restart to finish)"), ev.Message)
	case "failed":
		e.logf("Failed: %s — %s", title, ev.Message)
	case "skipped":
		e.logf("Skipped: %s — %s", title, ev.Message)
	}
}

// Restart schedules a cancellable restart. Only ever called because the person pressed the button.
func (e *osEngine) Restart(delay int) error {
	if delay < 10 {
		delay = 10
	}
	if delay > 600 {
		delay = 600
	}
	if err := e.be.Restart(context.Background(), delay); err != nil {
		return err
	}
	if im, ok := e.be.(interface{ immediateRestart() bool }); ok && im.immediateRestart() {
		e.logf("Restarting now to install the upgrade.")
		return nil
	}
	at := time.Now().Add(time.Duration(delay) * time.Second).Format(time.RFC3339)
	e.set(func(s *OSState) { s.RestartAt = at })
	e.logf("Restart scheduled in %d seconds (you can cancel it).", delay)
	return nil
}

func (e *osEngine) CancelRestart() error {
	err := e.be.CancelRestart(context.Background())
	e.set(func(s *OSState) { s.RestartAt = "" })
	if err == nil {
		e.logf("Restart cancelled.")
	}
	return err
}

// ---- running commands (so the Linux and Mac code can be tested with canned output) ----

type runner interface {
	// Run runs a command and returns its output and exit code. err is set only
	// when the command could not be started at all.
	Run(ctx context.Context, name string, args ...string) (out string, code int, err error)
	// Stream runs a command, calling line for each line of output.
	Stream(ctx context.Context, line func(string), name string, args ...string) (code int, err error)
}

type execRunner struct{ env []string }

func (r execRunner) cmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.Env = append(c.Environ(), r.env...)
	return c
}

func (r execRunner) Run(ctx context.Context, name string, args ...string) (string, int, error) {
	out, err := r.cmd(ctx, name, args...).CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return string(out), ee.ExitCode(), nil
		}
		return string(out), -1, err
	}
	return string(out), 0, nil
}

func (r execRunner) Stream(ctx context.Context, line func(string), name string, args ...string) (int, error) {
	c := r.cmd(ctx, name, args...)
	pr, pw := pipePair()
	c.Stdout, c.Stderr = pw, pw
	if err := c.Start(); err != nil {
		pw.Close()
		return -1, err
	}
	done := make(chan struct{})
	go func() {
		readLines(pr, line)
		close(done)
	}()
	err := c.Wait()
	pw.Close()
	<-done
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), nil
		}
		return -1, err
	}
	return 0, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
