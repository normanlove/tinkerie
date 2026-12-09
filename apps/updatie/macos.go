package updatie

// The System update tab on macOS: softwareupdate for point updates, and the
// full installer for a new macOS version. The parsers are not Mac-only code, so
// they are tested here with real softwareupdate output. Never restarts by itself.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type macOS struct {
	r    runner
	root bool
	have func(string) bool
}

func newMacOS() *macOS {
	return &macOS{r: execRunner{}, root: os.Geteuid() == 0, have: func(c string) bool { _, err := exec.LookPath(c); return err == nil }}
}

func (m *macOS) Name() string { return "mac" }
func (m *macOS) Admin() bool  { return m.root }

type macUpdate struct {
	Label, Title, Version, Action string
	SizeKB                        float64
	Recommended                   bool
}

var macField = regexp.MustCompile(`(\w[\w ]*?):\s*([^,]*)`)

// parseSoftwareUpdate reads `softwareupdate -l`: "* Label: X" lines followed by
// a "Title: ..., Version: ..., Size: ...K, Recommended: YES, Action: restart," line.
func parseSoftwareUpdate(out string) []macUpdate {
	var ups []macUpdate
	var cur *macUpdate
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		switch {
		case strings.HasPrefix(t, "* Label:"):
			ups = append(ups, macUpdate{Label: strings.TrimSpace(strings.TrimPrefix(t, "* Label:"))})
			cur = &ups[len(ups)-1]
		case strings.HasPrefix(t, "Title:") && cur != nil:
			for _, f := range macField.FindAllStringSubmatch(t, -1) {
				k, v := strings.TrimSpace(f[1]), strings.TrimSpace(f[2])
				switch k {
				case "Title":
					cur.Title = v
				case "Version":
					cur.Version = v
				case "Size":
					cur.SizeKB, _ = strconv.ParseFloat(strings.TrimRight(v, "KiB"), 64)
				case "Recommended":
					cur.Recommended = strings.EqualFold(v, "YES")
				case "Action":
					cur.Action = v
				}
			}
		}
	}
	return ups
}

type macInstaller struct {
	Title, Version, Build string
	SizeKB                float64
}

// parseFullInstallers reads `softwareupdate --list-full-installers`.
func parseFullInstallers(out string) []macInstaller {
	var res []macInstaller
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if !strings.HasPrefix(t, "* Title:") {
			continue
		}
		var m macInstaller
		for _, f := range macField.FindAllStringSubmatch(strings.TrimPrefix(t, "* "), -1) {
			k, v := strings.TrimSpace(f[1]), strings.TrimSpace(f[2])
			switch k {
			case "Title":
				m.Title = v
			case "Version":
				m.Version = v
			case "Build":
				m.Build = v
			case "Size":
				m.SizeKB, _ = strconv.ParseFloat(strings.TrimRight(v, "KiB"), 64)
			}
		}
		if m.Version != "" {
			res = append(res, m)
		}
	}
	return res
}

// versionLess compares dotted versions like 14.6.1 and 15.1.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func (m *macOS) Check(ctx context.Context, emit func(string)) (OSCheck, error) {
	name, _, _ := m.r.Run(ctx, "sw_vers", "-productName")
	ver, _, _ := m.r.Run(ctx, "sw_vers", "-productVersion")
	build, _, _ := m.r.Run(ctx, "sw_vers", "-buildVersion")
	info := OSInfo{Family: "mac", Name: orDefault(strings.TrimSpace(name), "macOS"), Version: strings.TrimSpace(ver), Build: strings.TrimSpace(build),
		Arch: runtimeArch(), Support: "unknown"}
	out := OSCheck{Info: info}
	emit("Asking Apple for software updates…")
	lo, _, err := m.r.Run(ctx, "softwareupdate", "-l")
	if err != nil {
		return out, err
	}
	for _, u := range parseSoftwareUpdate(lo) {
		out.Updates = append(out.Updates, OSUpdate{ID: "label:" + u.Label, Title: orDefault(u.Title, u.Label), Kind: "quality", Version: u.Version,
			SizeMB: u.SizeKB / 1024, Method: "softwareupdate", Recommended: u.Recommended, Restart: strings.Contains(u.Action, "restart")})
	}
	emit("Asking Apple which full macOS installers it offers…")
	fo, _, err := m.r.Run(ctx, "softwareupdate", "--list-full-installers")
	if err == nil {
		var best *macInstaller
		for _, f := range parseFullInstallers(fo) {
			f := f
			if versionLess(info.Version, f.Version) && (best == nil || versionLess(best.Version, f.Version)) {
				best = &f
			}
		}
		if best != nil {
			out.Updates = append(out.Updates, OSUpdate{ID: "installer:" + best.Version, Title: "Download the macOS " + best.Version + " installer (" + best.Title + ")",
				Kind: "feature", Version: best.Version, SizeMB: best.SizeKB / 1024, Method: "fetch-installer", Recommended: len(out.Updates) == 0, Restart: true,
				Note: "Downloads Apple's full installer into Applications and opens it. The installer asks you to click Continue and restarts the Mac only when you tell it to. Check the Mac is supported first."})
			info.Newest = best.Title + " " + best.Version
		}
	}
	if info.Newest == "" {
		info.Newest = info.Version
	}
	info.UpToDate = len(out.Updates) == 0
	if !m.root {
		out.Notes = append(out.Notes, "Installing needs an administrator password; macOS will ask for it.")
	}
	out.Info = info
	return out, nil
}

func (m *macOS) Fix(ctx context.Context, b Blocker) error {
	return errors.New("nothing to fix on this system")
}

var safeToken = regexp.MustCompile(`^[A-Za-z0-9 ._()+\-]+$`)

// admin runs a shell command with administrator rights: directly as root, otherwise
// through macOS's own password prompt.
func (m *macOS) admin(ctx context.Context, emit func(Event), cmdline string) error {
	emit(Event{Stage: "log", Message: "$ " + cmdline})
	var name string
	var args []string
	if m.root {
		name, args = "sh", []string{"-c", cmdline}
	} else {
		esc := strings.ReplaceAll(strings.ReplaceAll(cmdline, `\`, `\\`), `"`, `\"`)
		name, args = "osascript", []string{"-e", `do shell script "` + esc + `" with administrator privileges`}
	}
	code, err := m.r.Stream(ctx, func(s string) { emit(Event{Stage: "log", Message: s}) }, name, args...)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("exit code %d", code)
	}
	return nil
}

func (m *macOS) Install(ctx context.Context, ups []OSUpdate, emit func(Event)) error {
	var labels []OSUpdate
	for _, u := range ups {
		if u.Method == "softwareupdate" {
			labels = append(labels, u)
		}
	}
	if len(labels) > 0 {
		cmd := "softwareupdate -i"
		ok := true
		for _, u := range labels {
			l := strings.TrimPrefix(u.ID, "label:")
			if !safeToken.MatchString(l) {
				ok = false
			}
			cmd += " '" + l + "'"
			emit(Event{ID: u.ID, Stage: "installing"})
		}
		if !ok {
			for _, u := range labels {
				emit(Event{ID: u.ID, Stage: "failed", Message: "Unexpected characters in the update name."})
			}
		} else {
			// no -R: softwareupdate then never restarts by itself
			err := m.admin(ctx, emit, cmd+" --agree-to-license")
			for _, u := range labels {
				if err != nil {
					emit(Event{ID: u.ID, Stage: "failed", Message: err.Error()})
				} else {
					emit(Event{ID: u.ID, Stage: "done", Reboot: u.Restart})
				}
			}
		}
	}
	for _, u := range ups {
		if u.Method != "fetch-installer" {
			continue
		}
		if ctx.Err() != nil {
			emit(Event{ID: u.ID, Stage: "skipped", Message: "Stopped before this one."})
			continue
		}
		if !regexp.MustCompile(`^[0-9.]+$`).MatchString(u.Version) {
			emit(Event{ID: u.ID, Stage: "failed", Message: "Unexpected version."})
			continue
		}
		emit(Event{ID: u.ID, Stage: "downloading"})
		if err := m.admin(ctx, emit, "softwareupdate --fetch-full-installer --full-installer-version "+u.Version); err != nil {
			emit(Event{ID: u.ID, Stage: "failed", Message: err.Error()})
			continue
		}
		app := m.findInstaller(ctx)
		if app == "" {
			emit(Event{ID: u.ID, Stage: "done", Message: "The installer was downloaded into Applications. Open it to start the upgrade."})
			continue
		}
		_, _, _ = m.r.Run(ctx, "open", app) // Apple's installer window: it asks before restarting
		emit(Event{ID: u.ID, Stage: "done", Message: "Apple's installer is open (" + app + "). Click Continue in it when you're ready: the Mac only restarts when you tell it to."})
	}
	return nil
}

func (m *macOS) findInstaller(ctx context.Context) string {
	out, _, _ := m.r.Run(ctx, "sh", "-c", "ls -dt /Applications/Install\\ macOS*.app 2>/dev/null | head -1")
	return strings.TrimSpace(out)
}

func (m *macOS) Restart(ctx context.Context, delaySec int) error {
	mins := (delaySec + 59) / 60
	return m.admin(ctx, func(Event) {}, "shutdown -r +"+strconv.Itoa(mins)+" &")
}

func (m *macOS) CancelRestart(ctx context.Context) error {
	return m.admin(ctx, func(Event) {}, "killall shutdown")
}

var _ = time.Now
