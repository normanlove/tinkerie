package updatie

// The System update tab on Linux: package updates for apt, dnf, zypper and
// pacman, and release upgrades for Ubuntu, Debian and Fedora. Everything goes
// through a runner, so tests feed it canned command output. The logic is not
// Linux-only code, which lets it be tested anywhere. Never restarts by itself.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type linuxOS struct {
	r         runner
	root      bool
	release   map[string]string // /etc/os-release
	have      func(string) bool // is this command installed?
	get       func(ctx context.Context, url string) (string, error)
	now       func() time.Time
	needsPkex bool
	fedora    bool // a Fedora upgrade has been downloaded and waits for the restart
	stamp     string
}

func parseOSRelease(s string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		m[k] = strings.Trim(v, `"'`)
	}
	return m
}

func httpGetString(ctx context.Context, url string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(b), err
}

func newLinuxOS() *linuxOS {
	b, _ := os.ReadFile("/etc/os-release")
	return &linuxOS{r: execRunner{}, root: os.Geteuid() == 0, release: parseOSRelease(string(b)),
		have: func(c string) bool { _, err := exec.LookPath(c); return err == nil }, get: httpGetString, now: time.Now}
}

func (l *linuxOS) Name() string { return "linux" }
func (l *linuxOS) Admin() bool  { return l.root }

func (l *linuxOS) id() string { return strings.ToLower(l.release["ID"]) }

func (l *linuxOS) like() string { return strings.ToLower(l.release["ID_LIKE"]) }

func (l *linuxOS) pm() string {
	for _, p := range []string{"apt-get", "dnf", "zypper", "pacman"} {
		if l.have(p) {
			return p
		}
	}
	return ""
}

// priv puts the privilege helper in front of a command when we aren't root.
func (l *linuxOS) priv(env []string, name string, args ...string) (string, []string) {
	var full []string
	if len(env) > 0 {
		full = append([]string{"env"}, env...)
		full = append(full, name)
	} else {
		full = []string{name}
	}
	full = append(full, args...)
	if l.root {
		return full[0], full[1:]
	}
	if l.have("pkexec") {
		return "pkexec", full
	}
	return "sudo", append([]string{"-n"}, full...)
}

var instLine = regexp.MustCompile(`^Inst (\S+)`)

// ubuntu and debian support dates (end of standard support), guidance only
var supportDates = map[string]time.Time{
	"ubuntu 18.04": d(2023, 5, 31), "ubuntu 20.04": d(2025, 5, 31), "ubuntu 22.04": d(2027, 4, 30), "ubuntu 24.04": d(2029, 4, 30),
	"debian 10": d(2024, 6, 30), "debian 11": d(2026, 8, 31), "debian 12": d(2028, 6, 30), "debian 13": d(2030, 6, 30),
}

func (l *linuxOS) Check(ctx context.Context, emit func(string)) (OSCheck, error) {
	rel := l.release
	info := OSInfo{Family: "linux", Name: orDefault(rel["PRETTY_NAME"], orDefault(rel["NAME"], "Linux")), Version: rel["VERSION_ID"],
		Support: "unknown", Arch: runtimeArch()}
	if t, ok := supportDates[l.id()+" "+rel["VERSION_ID"]]; ok {
		if l.now().After(t) {
			info.Support = "ended"
			info.Note = "Standard support for this release ended on " + t.Format("2 January 2006") + "."
		} else {
			info.Support = "supported"
			info.Note = "Standard support for this release runs until " + t.Format("2 January 2006") + "."
		}
	}
	out := OSCheck{Info: info}
	pm := l.pm()
	if pm == "" {
		out.Notes = append(out.Notes, "Updatie doesn't know this system's package manager (it handles apt, dnf, zypper and pacman).")
		return out, nil
	}
	if !l.root {
		out.Notes = append(out.Notes, "Updatie isn't running as root. It will ask for your password (through pkexec or sudo) when you install; checking needs none.")
	}

	// 1. package updates inside this release
	emit("Looking for package updates (" + pm + ")…")
	var names []string
	switch pm {
	case "apt-get":
		o, _, err := l.r.Run(ctx, "apt-get", "-s", "-o", "Debug::NoLocking=1", "dist-upgrade")
		if err != nil {
			return out, err
		}
		for _, ln := range strings.Split(o, "\n") {
			if m := instLine.FindStringSubmatch(ln); m != nil {
				names = append(names, m[1])
			}
		}
	case "dnf":
		o, code, err := l.r.Run(ctx, "dnf", "-q", "check-upgrade")
		if err != nil {
			return out, err
		}
		if code == 100 {
			for _, ln := range strings.Split(o, "\n") {
				f := strings.Fields(ln)
				if len(f) == 3 && strings.Contains(f[0], ".") {
					names = append(names, f[0])
				}
			}
		}
	case "zypper":
		o, _, err := l.r.Run(ctx, "zypper", "-q", "--non-interactive", "list-updates")
		if err != nil {
			return out, err
		}
		for _, ln := range strings.Split(o, "\n") {
			f := strings.Split(ln, "|")
			if len(f) >= 5 && strings.TrimSpace(f[0]) == "v" {
				names = append(names, strings.TrimSpace(f[2]))
			}
		}
	case "pacman":
		cmd := "checkupdates"
		args := []string{}
		if !l.have("checkupdates") {
			cmd, args = "pacman", []string{"-Qu"}
		}
		o, _, err := l.r.Run(ctx, cmd, args...)
		if err != nil {
			return out, err
		}
		for _, ln := range strings.Split(o, "\n") {
			if f := strings.Fields(ln); len(f) >= 1 && !strings.HasPrefix(ln, "error") {
				names = append(names, f[0])
			}
		}
	}
	if len(names) > 0 {
		sort.Strings(names)
		show := names
		if len(show) > 8 {
			show = append(append([]string{}, names[:8]...), fmt.Sprintf("and %d more", len(names)-8))
		}
		out.Updates = append(out.Updates, OSUpdate{ID: "packages", Title: fmt.Sprintf("%d package update%s", len(names), plural(len(names))), Kind: "packages",
			Method: pm, Recommended: true, Note: strings.Join(show, ", ") + ". Updatie refreshes the package lists first, so the real number may differ.", Restart: false})
	}

	// 2. a newer release of the distribution
	switch l.id() {
	case "ubuntu":
		if l.have("do-release-upgrade") {
			emit("Asking Ubuntu whether a new release is available…")
			o, _, err := l.r.Run(ctx, "do-release-upgrade", "-c")
			if err == nil {
				if m := regexp.MustCompile(`New release '([^']+)' available`).FindStringSubmatch(o); m != nil {
					out.Updates = append(out.Updates, OSUpdate{ID: "ubuntu-release", Title: "Upgrade Ubuntu to " + m[1], Kind: "release", Version: m[1],
						Method: "ubuntu-release", Recommended: len(names) == 0,
						Note: "Runs Ubuntu's own release upgrader without questions. It takes a long time: keep the computer on and plugged in. Update the packages first."})
				} else {
					info.UpToDate = true
					out.Notes = append(out.Notes, "Ubuntu reports no newer release for this one yet. LTS releases are normally offered to upgrade from the first point release (for example 24.04.1).")
				}
			}
		} else {
			out.Notes = append(out.Notes, "Install the update-manager-core package to let Updatie check for new Ubuntu releases.")
		}
	case "debian":
		emit("Asking Debian which release is current…")
		cur := rel["VERSION_CODENAME"]
		if txt, err := l.get(ctx, "https://deb.debian.org/debian/dists/stable/Release"); err == nil {
			if m := regexp.MustCompile(`(?m)^Codename:\s*(\S+)`).FindStringSubmatch(txt); m != nil && cur != "" && m[1] != cur {
				v := ""
				if vm := regexp.MustCompile(`(?m)^Version:\s*(\S+)`).FindStringSubmatch(txt); vm != nil {
					v = vm[1]
				}
				out.Updates = append(out.Updates, OSUpdate{ID: "debian-release:" + m[1], Title: "Upgrade Debian from " + cur + " to " + m[1] + ifStr(v != "", " ("+v+")"),
					Kind: "release", Version: m[1], Method: "debian-release", Recommended: len(names) == 0,
					Note: "Follows Debian's own steps: backs up /etc/apt, points the package sources at " + m[1] + ", then runs a minimal upgrade and a full upgrade. Read Debian's release notes first, and update the packages first."})
			} else if m != nil {
				info.UpToDate = true
			}
		} else {
			out.Notes = append(out.Notes, "Could not ask Debian which release is current: "+err.Error())
		}
	case "fedora":
		emit("Asking Fedora which release is current…")
		cur, _ := strconv.Atoi(rel["VERSION_ID"])
		if txt, err := l.get(ctx, "https://dl.fedoraproject.org/pub/fedora/linux/releases/"); err == nil {
			best := 0
			for _, m := range regexp.MustCompile(`href="(\d+)/"`).FindAllStringSubmatch(txt, -1) {
				if n, _ := strconv.Atoi(m[1]); n > best {
					best = n
				}
			}
			if best > cur && cur > 0 {
				out.Updates = append(out.Updates, OSUpdate{ID: "fedora-release:" + strconv.Itoa(best), Title: "Upgrade Fedora from " + strconv.Itoa(cur) + " to " + strconv.Itoa(best),
					Kind: "release", Version: strconv.Itoa(best), Method: "fedora-release", Recommended: len(names) == 0, Restart: true,
					Note: "Updatie downloads the new release. Fedora installs it during a restart that you start yourself."})
				out.FinalStep = "Fedora installs the new release while the computer restarts. After the download finishes, the Restart button starts that (it restarts right away)."
			} else {
				info.UpToDate = true
			}
		} else {
			out.Notes = append(out.Notes, "Could not ask Fedora which release is current: "+err.Error())
		}
	case "linuxmint":
		out.Notes = append(out.Notes, "Linux Mint upgrades between versions with its own Upgrade tool (Update Manager > Edit > Upgrade to ...). Updatie handles the package updates.")
	case "arch", "manjaro", "endeavouros":
		out.Notes = append(out.Notes, "This is a rolling-release system: package updates are the whole upgrade.")
	default:
		if strings.Contains(l.like(), "debian") || strings.Contains(l.like(), "ubuntu") || strings.Contains(l.id(), "suse") {
			out.Notes = append(out.Notes, "Updatie updates packages on this system. Moving to a new release is done with the distribution's own upgrade tool.")
		}
	}
	if _, err := os.Stat("/var/run/reboot-required"); err == nil {
		out.Blockers = append(out.Blockers, Blocker{ID: "reboot", Title: "A restart is waiting", Severity: "warn", Detail: "Earlier updates need a restart to finish."})
	}
	if len(out.Updates) == 0 && !info.UpToDate {
		info.UpToDate = true
	}
	info.Newest = info.Version
	for _, u := range out.Updates {
		if u.Kind == "release" {
			info.UpToDate = false
			info.Newest = u.Title
		}
	}
	out.Info = info
	return out, nil
}

func (l *linuxOS) Fix(ctx context.Context, b Blocker) error {
	return errors.New("nothing to fix on this system")
}

func (l *linuxOS) stream(ctx context.Context, emit func(Event), env []string, name string, args ...string) error {
	n, a := l.priv(env, name, args...)
	emit(Event{Stage: "log", Message: "$ " + strings.Join(append([]string{n}, a...), " ")})
	code, err := l.r.Stream(ctx, func(s string) { emit(Event{Stage: "log", Message: s}) }, n, a...)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s exited with code %d", name, code)
	}
	return nil
}

func (l *linuxOS) Install(ctx context.Context, ups []OSUpdate, emit func(Event)) error {
	noninteractive := []string{"DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=l"}
	for _, u := range ups {
		if ctx.Err() != nil {
			emit(Event{ID: u.ID, Stage: "skipped", Message: "Stopped before this one."})
			continue
		}
		emit(Event{ID: u.ID, Stage: "installing"})
		var err error
		switch {
		case u.Kind == "packages" && u.Method == "apt-get":
			if err = l.stream(ctx, emit, noninteractive, "apt-get", "update"); err == nil {
				err = l.stream(ctx, emit, noninteractive, "apt-get", "-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "dist-upgrade")
			}
		case u.Kind == "packages" && u.Method == "dnf":
			err = l.stream(ctx, emit, nil, "dnf", "-y", "upgrade", "--refresh")
		case u.Kind == "packages" && u.Method == "zypper":
			if err = l.stream(ctx, emit, nil, "zypper", "--non-interactive", "refresh"); err == nil {
				err = l.stream(ctx, emit, nil, "zypper", "--non-interactive", "update")
			}
		case u.Kind == "packages" && u.Method == "pacman":
			err = l.stream(ctx, emit, nil, "pacman", "-Syu", "--noconfirm")
		case u.Method == "ubuntu-release":
			err = l.stream(ctx, emit, noninteractive, "do-release-upgrade", "-f", "DistUpgradeViewNonInteractive")
		case u.Method == "debian-release":
			err = l.debianUpgrade(ctx, emit, u, noninteractive)
		case u.Method == "fedora-release":
			err = l.stream(ctx, emit, nil, "dnf", "-y", "upgrade", "--refresh")
			if err == nil {
				err = l.stream(ctx, emit, nil, "dnf", "-y", "system-upgrade", "download", "--releasever="+u.Version)
			}
			if err == nil {
				l.fedora = true
			}
		default:
			err = errors.New("Updatie doesn't know how to install this")
		}
		if err != nil {
			emit(Event{ID: u.ID, Stage: "failed", Message: err.Error()})
			// a failed package update makes a later release upgrade pointless
			if u.Kind == "packages" {
				for _, rest := range ups {
					if rest.Kind == "release" {
						emit(Event{ID: rest.ID, Stage: "skipped", Message: "Skipped because the package update failed."})
					}
				}
				return nil
			}
			continue
		}
		_, statErr := os.Stat("/var/run/reboot-required")
		emit(Event{ID: u.ID, Stage: "done", Reboot: statErr == nil || u.Kind == "release"})
	}
	return nil
}

func (l *linuxOS) debianUpgrade(ctx context.Context, emit func(Event), u OSUpdate, env []string) error {
	cur := l.release["VERSION_CODENAME"]
	if cur == "" || u.Version == "" || cur == u.Version {
		return errors.New("can't work out the release names")
	}
	if !regexp.MustCompile(`^[a-z]+$`).MatchString(cur + u.Version) {
		return errors.New("unexpected release name")
	}
	stamp := l.now().Format("20060102-150405")
	backup := "/var/backups/updatie-" + stamp + "-apt"
	if err := l.stream(ctx, emit, nil, "cp", "-a", "/etc/apt", backup); err != nil {
		return fmt.Errorf("could not back up /etc/apt: %v", err)
	}
	emit(Event{Stage: "log", Message: "Backed up /etc/apt to " + backup + " (copy it back to undo the source change)."})
	script := fmt.Sprintf(`for f in /etc/apt/sources.list /etc/apt/sources.list.d/*.list /etc/apt/sources.list.d/*.sources; do [ -f "$f" ] && sed -i 's/\b%s\b/%s/g' "$f"; done; true`, cur, u.Version)
	if err := l.stream(ctx, emit, nil, "sh", "-c", script); err != nil {
		return err
	}
	for _, step := range [][]string{
		{"apt-get", "update"},
		{"apt-get", "-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "upgrade", "--without-new-pkgs"},
		{"apt-get", "-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "full-upgrade"},
	} {
		if err := l.stream(ctx, emit, env, step[0], step[1:]...); err != nil {
			return err
		}
	}
	return nil
}

func (l *linuxOS) Restart(ctx context.Context, delaySec int) error {
	if l.fedora {
		n, a := l.priv(nil, "dnf", "-y", "system-upgrade", "reboot")
		_, code, err := l.r.Run(ctx, n, a...)
		if err != nil || code != 0 {
			return fmt.Errorf("could not start the Fedora upgrade restart (exit %d)", code)
		}
		return nil
	}
	mins := (delaySec + 59) / 60
	n, a := l.priv(nil, "shutdown", "-r", "+"+strconv.Itoa(mins), "Updatie: restarting to finish updates")
	_, code, err := l.r.Run(ctx, n, a...)
	if err != nil || code != 0 {
		return fmt.Errorf("could not schedule the restart (exit %d)", code)
	}
	return nil
}

func (l *linuxOS) CancelRestart(ctx context.Context) error {
	n, a := l.priv(nil, "shutdown", "-c")
	_, code, err := l.r.Run(ctx, n, a...)
	if err != nil || code != 0 {
		return fmt.Errorf("no restart to cancel (exit %d)", code)
	}
	return nil
}

// immediateRestart: Fedora's offline upgrade restarts at once, with no countdown.
func (l *linuxOS) immediateRestart() bool { return l.fedora }
