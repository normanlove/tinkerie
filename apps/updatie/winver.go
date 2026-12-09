package updatie

// What Updatie knows about Windows versions, and how it turns what the
// computer reports into "why am I stuck" and "what can I install". This file
// has no Windows-only code, so it is tested on every system; backend_windows
// only gathers the raw facts with PowerShell.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// objList accepts one JSON object or a list (PowerShell flattens one-item lists).
type objList[T any] []T

func (l *objList[T]) UnmarshalJSON(b []byte) error {
	var many []T
	if err := json.Unmarshal(b, &many); err == nil {
		*l = many
		return nil
	}
	var one T
	if err := json.Unmarshal(b, &one); err == nil {
		*l = objList[T]{one}
	}
	return nil
}

// winRaw is what scripts/osinfo.ps1 reports.
type winRaw struct {
	Product        string  `json:"product"`
	DisplayVersion string  `json:"displayVersion"`
	Build          string  `json:"build"`
	UBR            int     `json:"ubr"`
	Edition        string  `json:"edition"`
	Arch           string  `json:"arch"`
	TpmPresent     bool    `json:"tpmPresent"`
	TpmSpec        string  `json:"tpmSpec"`
	SecureBoot     *bool   `json:"secureBoot"`
	UEFI           bool    `json:"uefi"`
	RAMGB          float64 `json:"ramGB"`
	DiskFreeGB     float64 `json:"diskFreeGB"`
	DiskTotalGB    float64 `json:"diskTotalGB"`
	CPUName        string  `json:"cpuName"`
	CPUCores       int     `json:"cpuCores"`
	CPUMHz         int     `json:"cpuMHz"`
	CPU64          bool    `json:"cpu64"`
	DomainJoined   bool    `json:"domainJoined"`
	Reboot         bool    `json:"reboot"`
	Policies       objList[struct {
		Key   string `json:"key"`
		Name  string `json:"name"`
		Value string `json:"value"`
	}] `json:"policies"`
	Services objList[struct {
		Name   string `json:"name"`
		Start  string `json:"start"`
		Status string `json:"status"`
	}] `json:"services"`
	Offered objList[struct {
		ID      string  `json:"id"`
		Title   string  `json:"title"`
		SizeMB  float64 `json:"sizeMB"`
		Feature bool    `json:"feature"`
	}] `json:"offered"`
	SearchError string `json:"searchError"`
}

type winVersion struct {
	Product string // "Windows 11"
	Version string // "21H2"
	Build   int
	EndHome time.Time // end of servicing, Home and Pro
}

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

// Dates are Microsoft's published end-of-servicing dates for Home and Pro
// (checked December 2026). Updatie shows them as guidance only.
var winVersions = []winVersion{
	{"Windows 10", "21H2", 19044, d(2023, 6, 13)},
	{"Windows 10", "22H2", 19045, d(2025, 10, 14)},
	{"Windows 11", "21H2", 22000, d(2023, 10, 10)},
	{"Windows 11", "22H2", 22621, d(2024, 10, 8)},
	{"Windows 11", "23H2", 22631, d(2025, 11, 11)},
	{"Windows 11", "24H2", 26100, d(2026, 10, 13)},
	{"Windows 11", "25H2", 26200, d(2027, 10, 12)},
}

// The newest releases Updatie has dates for. Microsoft's own tools always
// fetch whatever is newest, even if Updatie's table is behind.
var (
	newest11 = winVersions[len(winVersions)-1]
	newest10 = winVersions[1]
)

func lookupBuild(build int) (winVersion, bool) {
	var best winVersion
	ok := false
	for _, v := range winVersions {
		if v.Build == build {
			return v, true
		}
		if v.Build < build && (!ok || v.Build > best.Build) && sameFamily(v, build) {
			best, ok = v, true
		}
	}
	return best, ok
}

func sameFamily(v winVersion, build int) bool { return (v.Build >= 22000) == (build >= 22000) }

const (
	assistant11URL = "https://go.microsoft.com/fwlink/?linkid=2171764"
	assistant10URL = "https://go.microsoft.com/fwlink/?LinkID=799445"
)

// known blockers: where they live in the registry, and what they mean.
type policyRule struct {
	name     string
	blocksIf func(v string) bool
	title    func(v string, all map[string]string) string
	detail   string
	severity string
	fixable  bool
	keyHint  string // part of the key path, to tell the policy and the user setting apart
}

func isOne(v string) bool    { return v == "1" }
func nonEmpty(v string) bool { return v != "" && v != "0" }

var policyRules = []policyRule{
	{"TargetReleaseVersion", isOne, func(v string, all map[string]string) string {
		t := all["TargetReleaseVersionInfo"]
		if t == "" {
			t = "an older version"
		}
		return "A policy locks Windows to version " + t
	}, "This is the usual reason a PC stays on an old version for years: the setting tells Windows Update never to offer anything newer.", "block", true, ""},
	{"DeferFeatureUpdates", isOne, func(v string, all map[string]string) string {
		return "Version updates are put off for " + orDefault(all["DeferFeatureUpdatesPeriodInDays"], "some") + " days"
	}, "A policy delays new Windows versions.", "block", true, ""},
	{"DeferFeatureUpdatesPeriodInDays", nonEmpty, func(v string, all map[string]string) string {
		return "Version updates are delayed by " + v + " days"
	}, "A setting delays new Windows versions.", "block", true, ""},
	{"DisableOSUpgrade", isOne, func(string, map[string]string) string { return "Upgrading Windows is switched off by a policy" },
		"The DisableOSUpgrade setting stops Windows Update offering a new version.", "block", true, ""},
	{"PauseFeatureUpdatesStartTime", nonEmpty, func(string, map[string]string) string { return "Version updates are paused" },
		"Updates were paused in Settings or by a policy.", "block", true, ""},
	{"DoNotConnectToWindowsUpdateInternetLocations", isOne, func(string, map[string]string) string {
		return "Windows is told not to contact Microsoft's update servers"
	}, "With this set, Windows Update only looks at an internal server.", "block", true, ""},
	{"WUServer", nonEmpty, func(v string, all map[string]string) string {
		return "Updates come from an internal server (" + v + ")"
	},
		"Windows asks a company update server (WSUS) instead of Microsoft. Only remove this on your own computer.", "block", true, ""},
	{"BranchReadinessLevel", nonEmpty, func(string, map[string]string) string { return "Windows is on a slower update channel" },
		"A policy holds new versions back until Microsoft calls them broadly ready.", "warn", true, ""},
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// buildWindows turns raw facts into the tab's content.
func buildWindows(r winRaw, now time.Time) OSCheck {
	build, _ := strconv.Atoi(strings.TrimSpace(r.Build))
	v, known := lookupBuild(build)
	prod := "Windows 10"
	if build >= 22000 {
		prod = "Windows 11"
	}
	ver := r.DisplayVersion
	if ver == "" && known {
		ver = v.Version
	}
	info := OSInfo{Family: "windows", Name: strings.TrimSpace(prod + " " + strings.TrimPrefix(r.Edition, "Professional")), Version: ver,
		Build: fmt.Sprintf("%s.%d", r.Build, r.UBR), Edition: r.Edition, Arch: r.Arch, Support: "unknown"}
	if r.Edition == "Professional" {
		info.Name = prod + " Pro"
	}
	if known && v.Build == build {
		if now.After(v.EndHome) {
			info.Support = "ended"
			info.Note = fmt.Sprintf("Microsoft stopped security updates for %s %s on %s.", prod, v.Version, v.EndHome.Format("2 January 2006"))
		} else {
			info.Support = "supported"
			info.Note = fmt.Sprintf("Security updates for %s %s run until %s (Home and Pro).", prod, v.Version, v.EndHome.Format("2 January 2006"))
		}
	}
	out := OSCheck{Info: info}

	// ---- readiness for Windows 11 ----
	need11 := build < 22000
	boolStr := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	add := func(name string, ok bool, detail string) { out.Checks = append(out.Checks, Check{name, ok, detail}) }
	tpmOK := r.TpmPresent && strings.HasPrefix(strings.TrimSpace(r.TpmSpec), "2.0")
	sbOK := r.UEFI
	cpuOK := r.CPU64 && r.CPUCores >= 2 && r.CPUMHz >= 1000
	ramOK := r.RAMGB >= 3.8 // 4 GB machines report a little under
	diskOK := r.DiskTotalGB >= 63
	if need11 {
		add("TPM 2.0", tpmOK, orDefault(strings.TrimSpace(r.TpmSpec), "not found"))
		add("UEFI with Secure Boot support", sbOK, "UEFI: "+boolStr(r.UEFI))
		add("64-bit processor, 2+ cores, 1 GHz+", cpuOK, strings.TrimSpace(r.CPUName))
		add("4 GB of memory or more", ramOK, fmt.Sprintf("%.1f GB", r.RAMGB))
		add("64 GB of storage or more", diskOK, fmt.Sprintf("%.0f GB", r.DiskTotalGB))
	}
	add("Enough free space to upgrade (about 20 GB)", r.DiskFreeGB >= 20, fmt.Sprintf("%.1f GB free", r.DiskFreeGB))
	win11Ready := tpmOK && sbOK && cpuOK && ramOK && diskOK

	// ---- things that hold updates back ----
	vals := map[string]string{}
	for _, p := range r.Policies {
		vals[p.Name] = p.Value
	}
	for _, p := range r.Policies {
		for _, rule := range policyRules {
			if rule.name != p.Name || !rule.blocksIf(p.Value) {
				continue
			}
			out.Blockers = append(out.Blockers, Blocker{ID: "reg:" + p.Key + "|" + p.Name, Title: rule.title(p.Value, vals),
				Detail: rule.detail + "  (" + shortKey(p.Key) + "\\" + p.Name + " = " + p.Value + ")", Severity: rule.severity, Fixable: rule.fixable})
		}
	}
	for _, s := range r.Services {
		if strings.EqualFold(s.Start, "Disabled") {
			out.Blockers = append(out.Blockers, Blocker{ID: "svc:" + s.Name, Title: "The " + friendlyService(s.Name) + " service is turned off",
				Detail: "Windows Update can't work with it disabled.", Severity: "block", Fixable: true})
		}
	}
	if r.Reboot {
		out.Blockers = append(out.Blockers, Blocker{ID: "reboot", Title: "Windows is waiting for a restart", Severity: "warn",
			Detail: "Updates often can't install until the computer has restarted. Restart first, then come back."})
	}
	if r.DiskFreeGB > 0 && r.DiskFreeGB < 20 {
		out.Blockers = append(out.Blockers, Blocker{ID: "disk", Title: fmt.Sprintf("Only %.1f GB free on the system drive", r.DiskFreeGB), Severity: "block",
			Detail: "A Windows version update needs about 20 GB free. Free some space (Settings > System > Storage) and check again."})
	}
	if r.DomainJoined {
		out.Blockers = append(out.Blockers, Blocker{ID: "domain", Title: "This computer is managed by an organisation (domain)", Severity: "warn",
			Detail: "Its administrator may control updates and may put settings back after Updatie changes them."})
	}
	if r.SearchError != "" {
		out.Blockers = append(out.Blockers, Blocker{ID: "wu-error", Title: "Windows Update could not be searched", Severity: "warn", Detail: explain(r.SearchError)})
	}

	// ---- ways to update ----
	haveFeature := false
	for _, o := range r.Offered {
		kind := "quality"
		if o.Feature {
			kind, haveFeature = "feature", true
		}
		out.Updates = append(out.Updates, OSUpdate{ID: "wu:" + o.ID, Title: o.Title, Kind: kind, Method: "wu", SizeMB: o.SizeMB,
			Recommended: o.Feature, Restart: true})
	}
	switch {
	case build >= 22000 && build < newest11.Build:
		out.Updates = append(out.Updates, OSUpdate{ID: "assistant11", Title: "Windows 11 Installation Assistant: update to the newest Windows 11",
			Kind: "feature", Method: "assistant", Version: newest11.Version, Recommended: !haveFeature,
			Note: "Microsoft's own tool. It downloads and installs the newest Windows 11 straight away, without waiting for Windows Update to offer it, and keeps your files and apps."})
		info.Newest = newest11.Product + " " + newest11.Version
	case build < 22000 && win11Ready:
		out.Updates = append(out.Updates, OSUpdate{ID: "assistant11", Title: "Windows 11 Installation Assistant: upgrade this PC to Windows 11",
			Kind: "feature", Method: "assistant", Version: newest11.Version, Recommended: !haveFeature,
			Note: "This PC meets the Windows 11 requirements. Microsoft's own tool upgrades it now and keeps your files and apps."})
		info.Newest = newest11.Product + " " + newest11.Version
	case build < 22000 && build < newest10.Build:
		out.Updates = append(out.Updates, OSUpdate{ID: "assistant10", Title: "Windows 10 Update Assistant: update to Windows 10 " + newest10.Version,
			Kind: "feature", Method: "assistant", Version: newest10.Version, Recommended: !haveFeature,
			Note: "This PC does not meet the Windows 11 requirements, so Windows 10 " + newest10.Version + " is the newest it can have. Windows 10 itself no longer gets free security updates."})
		info.Newest = newest10.Product + " " + newest10.Version
	}
	if info.Newest == "" {
		if build >= 22000 {
			info.Newest = newest11.Product + " " + newest11.Version
		} else {
			info.Newest = newest10.Product + " " + newest10.Version
		}
	}
	featureLeft := haveFeature
	for _, u := range out.Updates {
		if u.Kind == "feature" {
			featureLeft = true
		}
	}
	info.UpToDate = !featureLeft
	if build < 22000 && !win11Ready {
		var miss []string
		for _, c := range out.Checks {
			if !c.OK && !strings.HasPrefix(c.Name, "Enough free") {
				miss = append(miss, c.Name)
			}
		}
		if len(miss) > 0 {
			out.Notes = append(out.Notes, "Windows 11 can't be installed on this PC because it doesn't meet: "+strings.Join(miss, ", ")+". Updatie does not bypass Microsoft's hardware requirements.")
		}
	}
	out.Notes = append(out.Notes,
		"Microsoft sometimes holds an update back for a known problem with a particular driver or device (a \"safeguard hold\"). If none of the things above apply, the Installation Assistant is Microsoft's own way past a normal wait, but it still stops for a real compatibility problem. Updatie never bypasses those.")
	out.Info = info
	return out
}

func shortKey(k string) string {
	k = strings.TrimPrefix(k, "HKLM:\\")
	k = strings.TrimPrefix(k, "SOFTWARE\\")
	return k
}

func friendlyService(n string) string {
	switch strings.ToLower(n) {
	case "wuauserv":
		return "Windows Update"
	case "bits":
		return "Background Intelligent Transfer"
	case "usosvc":
		return "Update Orchestrator"
	case "cryptsvc":
		return "Cryptographic"
	}
	return n
}

// allowedPolicyKeys are the only registry places Updatie will ever change.
var allowedPolicyKeys = []string{
	`HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate`,
	`HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU`,
	`HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\UX\Settings`,
}

var allowedServices = map[string]bool{"wuauserv": true, "bits": true, "usosvc": true, "cryptsvc": true}

// splitRegBlocker returns the key and value of a "reg:KEY|NAME" blocker id, or false if it isn't one Updatie may change.
func splitRegBlocker(id string) (key, name string, ok bool) {
	if !strings.HasPrefix(id, "reg:") {
		return "", "", false
	}
	key, name, found := strings.Cut(id[4:], "|")
	if !found || name == "" {
		return "", "", false
	}
	okKey := false
	for _, k := range allowedPolicyKeys {
		if strings.EqualFold(key, k) {
			okKey = true
		}
	}
	okName := false
	for _, r := range policyRules {
		if r.name == name {
			okName = true
		}
	}
	// the policy "WUServer" family also has these companions
	switch name {
	case "TargetReleaseVersionInfo", "ProductVersion", "WUStatusServer", "UseWUServer", "PauseFeatureUpdatesEndTime":
		okName = true
	}
	return key, name, okKey && okName
}
