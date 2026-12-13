package updatie

import (
	"context"
	"strings"
	"testing"
	"time"
)

func fastOS(kind string) *demoOS {
	d := newDemoOS(kind)
	d.delay = 5 * time.Millisecond
	return d
}

func waitOS(t *testing.T, e *osEngine) {
	t.Helper()
	for i := 0; i < 800; i++ {
		if !e.busy() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("OS engine never finished")
}

// ---- Windows knowledge ----

func TestWindowsStuckOn21H2(t *testing.T) {
	be := fastOS("windows")
	res, _ := be.Check(context.Background(), func(string) {})
	if res.Info.Version != "21H2" || res.Info.Support != "ended" {
		t.Errorf("info %+v", res.Info)
	}
	ids := map[string]bool{}
	for _, b := range res.Blockers {
		ids[b.ID] = true
		if b.Severity == "block" && !b.Fixable {
			t.Errorf("blocker %q should be fixable", b.Title)
		}
	}
	for _, want := range []string{
		`reg:HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|TargetReleaseVersion`,
		`reg:HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|DeferFeatureUpdates`, "svc:wuauserv"} {
		if !ids[want] {
			t.Errorf("missing blocker %s; have %v", want, ids)
		}
	}
	var assistant bool
	for _, u := range res.Updates {
		if u.ID == "assistant11" {
			assistant = true
		}
	}
	if assistant {
		t.Errorf("the Installation Assistant must not be offered on a PC already running Windows 11: %+v", res.Updates)
	}
}

func TestWindows10CannotGoTo11(t *testing.T) {
	raw := winRaw{Build: "19044", DisplayVersion: "21H2", Edition: "Professional", TpmPresent: false, UEFI: true, RAMGB: 8, DiskFreeGB: 50, DiskTotalGB: 256, CPU64: true, CPUCores: 4, CPUMHz: 2000}
	res := buildWindows(raw, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if len(res.Updates) != 1 || res.Updates[0].ID != "assistant10" {
		t.Fatalf("updates %+v", res.Updates)
	}
	if !strings.Contains(strings.Join(res.Notes, " "), "TPM 2.0") {
		t.Errorf("notes should say why Windows 11 is out: %v", res.Notes)
	}
	raw.TpmPresent, raw.TpmSpec = true, "2.0, 0, 1.38"
	res = buildWindows(raw, time.Now())
	if res.Updates[0].ID != "assistant11" {
		t.Errorf("a ready Windows 10 PC should be offered Windows 11: %+v", res.Updates)
	}
}

func TestWindowsUpToDateAndLowDisk(t *testing.T) {
	res := buildWindows(winRaw{Build: "26200", DisplayVersion: "25H2", DiskFreeGB: 9, DiskTotalGB: 128}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if !res.Info.UpToDate || res.Info.Support != "supported" {
		t.Errorf("info %+v", res.Info)
	}
	found := false
	for _, b := range res.Blockers {
		if b.ID == "disk" && !b.Fixable {
			found = true
		}
	}
	if !found {
		t.Error("low disk space should be reported as a blocker that can't be auto-fixed")
	}
}

func TestOnlyKnownSettingsCanBeChanged(t *testing.T) {
	good := `reg:HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|TargetReleaseVersion`
	if _, _, ok := splitRegBlocker(good); !ok {
		t.Error("known policy rejected")
	}
	for _, bad := range []string{
		`reg:HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run|TargetReleaseVersion`,
		`reg:HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|SomethingElse`,
		`reg:HKLM:\SYSTEM\CurrentControlSet|DeferFeatureUpdates`,
		`svc:foo`, `reg:nonsense`} {
		if _, _, ok := splitRegBlocker(bad); ok {
			t.Errorf("%q should not be changeable", bad)
		}
	}
}

func TestPowerShellListQuirk(t *testing.T) {
	var l objList[struct {
		Name string `json:"name"`
	}]
	if err := l.UnmarshalJSON([]byte(`{"name":"a"}`)); err != nil || len(l) != 1 {
		t.Errorf("single object: %v %v", l, err)
	}
	if err := l.UnmarshalJSON([]byte(`[{"name":"a"},{"name":"b"}]`)); err != nil || len(l) != 2 {
		t.Errorf("list: %v %v", l, err)
	}
}

// ---- the tab's flow ----

func TestSystemUpdateFlow(t *testing.T) {
	be := fastOS("windows")
	e := newOSEngine(be)
	e.Check()
	waitOS(t, e)
	s := e.snapshot()
	nb := 0
	for _, b := range s.Blockers {
		if b.Fixable {
			nb++
		}
	}
	if !s.Checked || nb < 3 {
		t.Fatalf("checked=%v fixable=%d err=%q", s.Checked, nb, s.Error)
	}
	e.FixBlockers(nil)
	waitOS(t, e)
	s = e.snapshot()
	for _, b := range s.Blockers {
		if b.Severity == "block" {
			t.Errorf("blocker still there after fixing: %+v", b)
		}
	}
	if !e.Install(nil) || e.Install(nil) {
		t.Error("install should start once, and refuse a second at the same time")
	}
	waitOS(t, e)
	s = e.snapshot()
	if s.Phase != "done" || !strings.Contains(s.Summary, "installed") {
		t.Fatalf("phase %q summary %q err %q", s.Phase, s.Summary, s.Error)
	}
	if !s.RestartNeeded || s.RestartAt != "" || be.restarting {
		t.Fatal("must wait for the person to restart")
	}
	if err := e.Restart(60); err != nil || e.snapshot().RestartAt == "" {
		t.Fatalf("restart: %v", err)
	}
	if err := e.CancelRestart(); err != nil || e.snapshot().RestartAt != "" {
		t.Fatalf("cancel: %v", err)
	}
	// after the new version is in, the next check says up to date
	e.Check()
	waitOS(t, e)
	if s = e.snapshot(); !s.Info.UpToDate || s.Info.Version != "25H2" {
		t.Errorf("after update: %+v", s.Info)
	}
}

func TestSystemUpdateFailureAndUnanswered(t *testing.T) {
	be := fastOS("ubuntu")
	be.failID = "packages"
	e := newOSEngine(be)
	e.Check()
	waitOS(t, e)
	e.Install(nil)
	waitOS(t, e)
	s := e.snapshot()
	var pk OSUpdate
	for _, u := range s.Updates {
		if u.ID == "packages" {
			pk = u
		}
	}
	if pk.State != "failed" || !strings.Contains(pk.Message, "0x80240016") || !strings.Contains(pk.Message, "restart") {
		t.Errorf("failure not explained: %+v", pk)
	}
}

// a backend that reports nothing back must never leave items "waiting" or look successful
type silentBackend struct{ *demoOS }

func (s *silentBackend) Install(ctx context.Context, ups []OSUpdate, emit func(Event)) error {
	return nil
}

func TestNoAnswerIsAFailure(t *testing.T) {
	sb := &silentBackend{fastOS("windows")}
	e := newOSEngine(sb)
	e.Check()
	waitOS(t, e)
	e.Install(nil)
	waitOS(t, e)
	for _, u := range e.snapshot().Updates {
		if u.Selected && u.State != "failed" {
			t.Errorf("%s is %q, want failed", u.ID, u.State)
		}
	}
	if strings.Contains(e.snapshot().Summary, "1 installed") {
		t.Errorf("summary claims success: %q", e.snapshot().Summary)
	}
}

func TestExplainCodes(t *testing.T) {
	if !strings.Contains(explain("failed (0x80240016)"), "restart") {
		t.Error("0x80240016 not explained")
	}
	if explain("plain") != "plain" {
		t.Error("plain text must pass through")
	}
}

// ---- Linux and macOS with canned output ----

type fakeRunner struct {
	out   map[string]string
	code  map[string]int
	calls []string
}

func (f *fakeRunner) key(name string, args []string) string {
	return strings.TrimSpace(name + " " + strings.Join(args, " "))
}
func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, int, error) {
	k := f.key(name, args)
	f.calls = append(f.calls, k)
	return f.out[k], f.code[k], nil
}
func (f *fakeRunner) Stream(ctx context.Context, line func(string), name string, args ...string) (int, error) {
	k := f.key(name, args)
	f.calls = append(f.calls, k)
	if o := f.out[k]; o != "" {
		for _, l := range strings.Split(o, "\n") {
			line(l)
		}
	}
	return f.code[k], nil
}

func testLinux(osrel string, fr *fakeRunner, have ...string) *linuxOS {
	h := map[string]bool{}
	for _, x := range have {
		h[x] = true
	}
	return &linuxOS{r: fr, root: true, release: parseOSRelease(osrel), have: func(c string) bool { return h[c] },
		get: func(ctx context.Context, url string) (string, error) {
			switch {
			case strings.Contains(url, "debian"):
				return "Origin: Debian\nVersion: 13.1\nCodename: trixie\n", nil
			case strings.Contains(url, "fedora"):
				return `<a href="40/">40/</a> <a href="41/">41/</a> <a href="42/">42/</a>`, nil
			}
			return "", nil
		}, now: func() time.Time { return time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC) }}
}

const aptSim = `Reading package lists...
Inst libc6 [2.36-9] (2.36-9+deb12u7 Debian-Security:12/stable-security [amd64])
Inst openssl [3.0.11-1] (3.0.15-1 Debian-Security:12/stable-security [amd64])
Conf libc6 (2.36-9+deb12u7 Debian-Security)
`

func TestLinuxDebianReleaseUpgrade(t *testing.T) {
	fr := &fakeRunner{out: map[string]string{"apt-get -s -o Debug::NoLocking=1 dist-upgrade": aptSim}}
	l := testLinux("ID=debian\nVERSION_ID=\"12\"\nVERSION_CODENAME=bookworm\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\n", fr, "apt-get")
	res, err := l.Check(context.Background(), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	var pk, rel *OSUpdate
	for i := range res.Updates {
		switch res.Updates[i].Kind {
		case "packages":
			pk = &res.Updates[i]
		case "release":
			rel = &res.Updates[i]
		}
	}
	if pk == nil || !strings.HasPrefix(pk.Title, "2 package updates") {
		t.Fatalf("packages: %+v", res.Updates)
	}
	if rel == nil || rel.Version != "trixie" || rel.Recommended {
		t.Fatalf("release: %+v", rel)
	}
	if res.Info.Support != "supported" {
		t.Errorf("support %q", res.Info.Support)
	}
	// installing: backs up first, never touches reboot, runs update before upgrade
	var evs []Event
	l.Install(context.Background(), []OSUpdate{*pk, *rel}, func(e Event) { evs = append(evs, e) })
	joined := strings.Join(fr.calls, "\n")
	for _, want := range []string{"cp -a /etc/apt /var/backups/updatie-", "full-upgrade", "dist-upgrade"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing step %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "reboot") || strings.Contains(joined, "shutdown") {
		t.Errorf("an install step restarted the computer:\n%s", joined)
	}
	if strings.Index(joined, "cp -a /etc/apt") > strings.Index(joined, "sed -i") && strings.Contains(joined, "sed") {
		t.Error("sources were changed before they were backed up")
	}
}

func TestLinuxDebianCurrent(t *testing.T) {
	fr := &fakeRunner{out: map[string]string{}}
	l := testLinux("ID=debian\nVERSION_ID=\"13\"\nVERSION_CODENAME=trixie\n", fr, "apt-get")
	res, _ := l.Check(context.Background(), func(string) {})
	if !res.Info.UpToDate || len(res.Updates) != 0 {
		t.Errorf("expected up to date: %+v %+v", res.Info, res.Updates)
	}
}

func TestLinuxUbuntuAndFedora(t *testing.T) {
	fr := &fakeRunner{out: map[string]string{"do-release-upgrade -c": "Checking for a new Ubuntu release\nNew release '24.04.2 LTS' available.\nRun 'do-release-upgrade' to upgrade to it.\n"}}
	l := testLinux("ID=ubuntu\nVERSION_ID=\"22.04\"\nPRETTY_NAME=\"Ubuntu 22.04.5 LTS\"\n", fr, "apt-get", "do-release-upgrade")
	res, _ := l.Check(context.Background(), func(string) {})
	if len(res.Updates) != 1 || res.Updates[0].ID != "ubuntu-release" || !res.Updates[0].Recommended {
		t.Errorf("ubuntu: %+v", res.Updates)
	}

	fr = &fakeRunner{out: map[string]string{"dnf -q check-upgrade": "bash.x86_64   5.2.26-3.fc40   updates\nkernel.x86_64   6.8.9-300.fc40   updates\n"}, code: map[string]int{"dnf -q check-upgrade": 100}}
	l = testLinux("ID=fedora\nVERSION_ID=40\n", fr, "dnf")
	res, _ = l.Check(context.Background(), func(string) {})
	if len(res.Updates) != 2 || res.Updates[0].Title != "2 package updates" || res.Updates[1].Version != "42" || res.FinalStep == "" {
		t.Errorf("fedora: %+v final=%q", res.Updates, res.FinalStep)
	}
	var evs []Event
	l.Install(context.Background(), []OSUpdate{res.Updates[1]}, func(e Event) { evs = append(evs, e) })
	if !l.fedora || !l.immediateRestart() {
		t.Error("fedora download should arm the restart step")
	}
	if strings.Contains(strings.Join(fr.calls, "\n"), "system-upgrade reboot") {
		t.Error("install must not restart")
	}
	l.Restart(context.Background(), 60)
	if !strings.Contains(strings.Join(fr.calls, "\n"), "dnf -y system-upgrade reboot") {
		t.Errorf("restart step missing: %v", fr.calls)
	}
}

func TestLinuxNonRootUsesPrivilegeHelper(t *testing.T) {
	fr := &fakeRunner{out: map[string]string{}}
	l := testLinux("ID=debian\nVERSION_CODENAME=trixie\n", fr, "apt-get", "pkexec")
	l.root = false
	l.Install(context.Background(), []OSUpdate{{ID: "packages", Kind: "packages", Method: "apt-get"}}, func(Event) {})
	if len(fr.calls) == 0 || !strings.HasPrefix(fr.calls[0], "pkexec env DEBIAN_FRONTEND=noninteractive") {
		t.Errorf("calls %v", fr.calls)
	}
}

const macList = `Software Update Tool

Finding available software
Software Update found the following new or updated software:
* Label: macOS Sonoma 14.7.3-23H417
	Title: macOS Sonoma 14.7.3, Version: 14.7.3, Size: 2508386KiB, Recommended: YES, Action: restart,
* Label: Safari17.6CatalinaAuto-17.6
	Title: Safari, Version: 17.6, Size: 189842KiB, Recommended: YES,
`

const macFull = `Finding available software
Software Update found the following full installers:
* Title: macOS Sequoia, Version: 15.3, Size: 14288544KiB, Build: 24D60, Deferred: NO
* Title: macOS Sonoma, Version: 14.7.3, Size: 13000000KiB, Build: 23H417, Deferred: NO
`

func TestMacParsersAndFlow(t *testing.T) {
	ups := parseSoftwareUpdate(macList)
	if len(ups) != 2 || ups[0].Label != "macOS Sonoma 14.7.3-23H417" || ups[0].Version != "14.7.3" || ups[0].Action != "restart" || !ups[0].Recommended {
		t.Fatalf("%+v", ups)
	}
	fi := parseFullInstallers(macFull)
	if len(fi) != 2 || fi[0].Version != "15.3" || fi[0].Build != "24D60" {
		t.Fatalf("%+v", fi)
	}
	if !versionLess("14.7.3", "15.3") || versionLess("15.3", "15.3") || !versionLess("14.5", "14.10") {
		t.Error("versionLess")
	}
	fr := &fakeRunner{out: map[string]string{"sw_vers -productName": "macOS\n", "sw_vers -productVersion": "14.5\n", "sw_vers -buildVersion": "23F79\n",
		"softwareupdate -l": macList, "softwareupdate --list-full-installers": macFull,
		"sh -c ls -dt /Applications/Install\\ macOS*.app 2>/dev/null | head -1": "/Applications/Install macOS Sequoia.app\n"}}
	m := &macOS{r: fr, root: true, have: func(string) bool { return true }}
	res, err := m.Check(context.Background(), func(string) {})
	if err != nil || len(res.Updates) != 3 {
		t.Fatalf("%v %+v", err, res.Updates)
	}
	if res.Updates[2].Version != "15.3" || res.Updates[2].Method != "fetch-installer" {
		t.Errorf("installer: %+v", res.Updates[2])
	}
	var evs []Event
	m.Install(context.Background(), res.Updates, func(e Event) { evs = append(evs, e) })
	joined := strings.Join(fr.calls, "\n")
	if !strings.Contains(joined, "softwareupdate -i 'macOS Sonoma 14.7.3-23H417'") || strings.Contains(joined, " -R") {
		t.Errorf("update command wrong (it must not pass -R, which restarts):\n%s", joined)
	}
	if !strings.Contains(joined, "--fetch-full-installer --full-installer-version 15.3") || !strings.Contains(joined, "open /Applications/Install macOS Sequoia.app") {
		t.Errorf("installer steps missing:\n%s", joined)
	}
}
