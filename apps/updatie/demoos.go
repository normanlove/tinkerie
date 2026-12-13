package updatie

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"
)

func runtimeArch() string { return runtime.GOARCH }

// demoOS pretends to be a PC stuck on an old version, so the whole System update
// tab can be seen (and tested) on any computer: UPDATIE_DEMO=1, and
// UPDATIE_DEMO_OS=windows (default), ubuntu or mac. It installs and restarts nothing.
type demoOS struct {
	mu         sync.Mutex
	kind       string
	fixed      map[string]bool
	installed  map[string]bool
	restarting bool
	delay      time.Duration
	failID     string
}

func newDemoOS(kind string) *demoOS {
	k := strings.ToLower(kind)
	if k != "ubuntu" && k != "mac" {
		k = "windows"
	}
	return &demoOS{kind: k, fixed: map[string]bool{}, installed: map[string]bool{}, delay: 700 * time.Millisecond}
}

func (d *demoOS) Name() string { return "demo" }
func (d *demoOS) Admin() bool  { return true }

func (d *demoOS) Check(ctx context.Context, emit func(string)) (OSCheck, error) {
	time.Sleep(d.delay * 2)
	d.mu.Lock()
	defer d.mu.Unlock()
	var res OSCheck
	switch d.kind {
	case "ubuntu":
		res = OSCheck{Info: OSInfo{Family: "linux", Name: "Ubuntu 22.04.5 LTS", Version: "22.04", Arch: "amd64", Support: "supported",
			Note: "Standard support for this release runs until 30 April 2027.", Newest: "Ubuntu 24.04.2 LTS"}}
		if !d.installed["packages"] {
			res.Updates = append(res.Updates, OSUpdate{ID: "packages", Title: "31 package updates", Kind: "packages", Method: "apt-get", Recommended: true,
				Note: "firefox, linux-image-generic, libc6, openssl, systemd and 26 more."})
		}
		if !d.installed["ubuntu-release"] {
			res.Updates = append(res.Updates, OSUpdate{ID: "ubuntu-release", Title: "Upgrade Ubuntu to 24.04.2 LTS", Kind: "release", Version: "24.04.2 LTS",
				Method: "ubuntu-release", Restart: true, Note: "Runs Ubuntu's own release upgrader without questions. Update the packages first."})
		}
		res.Info.UpToDate = d.installed["ubuntu-release"]
	case "mac":
		res = OSCheck{Info: OSInfo{Family: "mac", Name: "macOS", Version: "14.5", Build: "23F79", Arch: "arm64", Support: "unknown", Newest: "macOS Sequoia 15.3"}}
		if !d.installed["label:macOS Sonoma 14.7.3-23H417"] {
			res.Updates = append(res.Updates, OSUpdate{ID: "label:macOS Sonoma 14.7.3-23H417", Title: "macOS Sonoma 14.7.3", Kind: "quality", Version: "14.7.3", SizeMB: 2450,
				Method: "softwareupdate", Recommended: true, Restart: true})
		}
		if !d.installed["installer:15.3"] {
			res.Updates = append(res.Updates, OSUpdate{ID: "installer:15.3", Title: "Download the macOS 15.3 installer (macOS Sequoia)", Kind: "feature", Version: "15.3",
				SizeMB: 14200, Method: "fetch-installer", Restart: true, Note: "Downloads Apple's full installer and opens it. It only restarts the Mac when you tell it to."})
		}
		res.Info.UpToDate = len(res.Updates) == 0
	default:
		raw := winRaw{Product: "Windows 10 Pro", DisplayVersion: "21H2", Build: "22000", UBR: 2538, Edition: "Professional", Arch: "AMD64",
			TpmPresent: true, TpmSpec: "2.0, 0, 1.38", UEFI: true, RAMGB: 8, DiskFreeGB: 61.4, DiskTotalGB: 256, CPUName: "Intel(R) Core(TM) i5-1135G7", CPUCores: 4, CPUMHz: 2400, CPU64: true}
		type pol = struct {
			Key   string `json:"key"`
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		const k = `HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate`
		if !d.fixed["reg:"+k+"|TargetReleaseVersion"] {
			raw.Policies = append(raw.Policies, pol{k, "TargetReleaseVersion", "1"}, pol{k, "TargetReleaseVersionInfo", "21H2"})
		}
		if !d.fixed["reg:"+k+"|DeferFeatureUpdates"] {
			raw.Policies = append(raw.Policies, pol{k, "DeferFeatureUpdates", "1"}, pol{k, "DeferFeatureUpdatesPeriodInDays", "365"})
		}
		if !d.fixed["svc:wuauserv"] {
			raw.Services = append(raw.Services, struct {
				Name   string `json:"name"`
				Start  string `json:"start"`
				Status string `json:"status"`
			}{"wuauserv", "Disabled", "Stopped"})
		}
		if !d.installed["wu:kb5034204"] {
			raw.Offered = append(raw.Offered, struct {
				ID      string  `json:"id"`
				Title   string  `json:"title"`
				SizeMB  float64 `json:"sizeMB"`
				Feature bool    `json:"feature"`
			}{"kb5034204", "2025-01 Cumulative Update for Windows 11 Version 21H2 (KB5034204)", 312, false})
		}
		if !d.installed["wu:featurepack"] {
			raw.Offered = append(raw.Offered, struct {
				ID      string  `json:"id"`
				Title   string  `json:"title"`
				SizeMB  float64 `json:"sizeMB"`
				Feature bool    `json:"feature"`
			}{"featurepack", "Feature update to Windows 11, version 25H2", 1800, true})
		}
		if d.installed["wu:featurepack"] {
			raw.DisplayVersion, raw.Build = "25H2", "26200"
		}
		res = buildWindows(raw, time.Now())
	}
	for i := range res.Updates {
		if d.installed[res.Updates[i].ID] {
			res.Updates[i].State = "done"
		}
	}
	return res, nil
}

func (d *demoOS) Fix(ctx context.Context, b Blocker) error {
	time.Sleep(d.delay)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fixed[b.ID] = true
	// the pair of settings that belong together go together
	if strings.Contains(b.ID, "|TargetReleaseVersion") {
		d.fixed[strings.Replace(b.ID, "TargetReleaseVersion", "TargetReleaseVersionInfo", 1)] = true
	}
	return nil
}

func (d *demoOS) Install(ctx context.Context, ups []OSUpdate, emit func(Event)) error {
	for _, u := range ups {
		if ctx.Err() != nil {
			emit(Event{ID: u.ID, Stage: "skipped", Message: "Stopped before this one."})
			continue
		}
		emit(Event{ID: u.ID, Stage: "downloading"})
		time.Sleep(d.delay)
		emit(Event{ID: u.ID, Stage: "installing"})
		time.Sleep(d.delay)
		if u.ID == d.failID {
			emit(Event{ID: u.ID, Stage: "failed", Message: "Windows could not install this update (result 4, 0x80240016)."})
			continue
		}
		d.mu.Lock()
		d.installed[u.ID] = true
		d.mu.Unlock()
		msg := ""
		if u.Method == "assistant" {
			msg = "Microsoft's tool would open in its own window here (demo)."
		}
		emit(Event{ID: u.ID, Stage: "done", Reboot: u.Restart || u.Kind == "feature" || u.Kind == "release", Message: msg})
	}
	return nil
}

func (d *demoOS) Restart(ctx context.Context, delay int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.restarting = true // the demo never restarts anything
	return nil
}

func (d *demoOS) CancelRestart(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.restarting {
		return errors.New("no restart is scheduled")
	}
	d.restarting = false
	return nil
}
