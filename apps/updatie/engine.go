package updatie

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Device is one piece of hardware Windows (or the OS) knows about.
type Device struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Class      string   `json:"class"`
	Category   string   `json:"category"` // friendly group: "Display", "Sound", "USB"...
	Maker      string   `json:"maker,omitempty"`
	Version    string   `json:"version,omitempty"`
	Date       string   `json:"date,omitempty"` // driver date, yyyy-mm-dd
	Provider   string   `json:"provider,omitempty"`
	Code       int      `json:"code"` // Windows problem code, 0 = fine
	Problem    string   `json:"problem,omitempty"`
	Status     string   `json:"status"` // ok, outdated, missing, problem, disabled
	Peripheral bool     `json:"peripheral"`
	HWIDs      []string `json:"hwids,omitempty"`
	UpdateIDs  []string `json:"updateIds,omitempty"` // updates that match this device
}

// Update is a driver Windows Update (or the demo) offers.
type Update struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Maker    string   `json:"maker,omitempty"`
	Model    string   `json:"model,omitempty"`
	Class    string   `json:"class,omitempty"`
	Date     string   `json:"date,omitempty"`
	SizeMB   float64  `json:"sizeMB,omitempty"`
	HWIDs    []string `json:"hwids,omitempty"`
	Devices  []string `json:"devices,omitempty"` // names of the devices it is for
	Selected bool     `json:"selected"`
	State    string   `json:"state"` // "", waiting, downloading, installing, done, failed, skipped
	Message  string   `json:"message,omitempty"`
	Reboot   bool     `json:"reboot,omitempty"`
}

// Event is one step reported by a backend while installing.
type Event struct {
	ID      string `json:"id"`
	Stage   string `json:"stage"` // downloading, installing, done, failed, skipped
	Message string `json:"message,omitempty"`
	Reboot  bool   `json:"reboot,omitempty"`
}

type scanResult struct {
	Devices       []Device
	RebootPending bool
}

// backend is the part that differs per system. Windows talks to Windows
// Update; Linux can only list hardware; the demo pretends.
type backend interface {
	Name() string
	Admin() bool
	CanInstall() bool
	Scan(ctx context.Context) (scanResult, error)
	Search(ctx context.Context) ([]Update, error)
	// Install downloads and installs the updates one by one. It must never
	// restart the computer. Cancelling ctx means "finish the current one, then stop".
	Install(ctx context.Context, ups []Update, emit func(Event)) error
	Rescan(ctx context.Context) error // ask Windows to look for new hardware again
	RestorePoint(ctx context.Context) (string, error)
	Reboot(ctx context.Context, delaySec int) error
	CancelReboot(ctx context.Context) error
}

// Summary is shown when a run finishes.
type Summary struct {
	Installed    int      `json:"installed"`
	Failed       int      `json:"failed"`
	Skipped      int      `json:"skipped"`
	StillMissing []string `json:"stillMissing,omitempty"`
	StillOld     int      `json:"stillOld"`
	Text         string   `json:"text"`
}

// State is what the window shows.
type State struct {
	Phase         string    `json:"phase"` // idle, scanning, searching, restorepoint, installing, verifying, done, error
	Busy          bool      `json:"busy"`
	Devices       []Device  `json:"devices"`
	Updates       []Update  `json:"updates"`
	Log           []string  `json:"log"`
	Error         string    `json:"error,omitempty"`
	Scanned       bool      `json:"scanned"`
	Searched      bool      `json:"searched"`
	SearchErr     string    `json:"searchError,omitempty"`
	RebootNeeded  bool      `json:"rebootNeeded"`  // this run installed something that wants a restart
	RebootPending bool      `json:"rebootPending"` // Windows already had a restart waiting
	RebootAt      string    `json:"rebootAt,omitempty"`
	Restore       string    `json:"restore,omitempty"`
	Summary       *Summary  `json:"summary,omitempty"`
	Started       time.Time `json:"started"`
	Seq           int       `json:"seq"`
	Run           string    `json:"run"`     // check or fix
	Percent       int       `json:"percent"` // overall progress of the run, 0-100
	Stage         string    `json:"stage"`   // what it is doing now, in words
}

type engine struct {
	be backend
	mu sync.Mutex
	st State

	cancel context.CancelFunc
}

func newEngine(be backend) *engine {
	return &engine{be: be, st: State{Phase: "idle", Devices: []Device{}, Updates: []Update{}, Log: []string{}}}
}

func (e *engine) snapshot() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.st
	s.Devices = append([]Device{}, e.st.Devices...)
	s.Updates = append([]Update{}, e.st.Updates...)
	s.Log = append([]string{}, e.st.Log...)
	s.Percent, s.Stage = driverProgress(s)
	return s
}

func (e *engine) busy() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st.Busy
}

func (e *engine) set(f func(s *State)) {
	e.mu.Lock()
	f(&e.st)
	e.st.Seq++
	e.mu.Unlock()
}

func (e *engine) logf(format string, a ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, a...)
	e.set(func(s *State) {
		s.Log = append(s.Log, line)
		if len(s.Log) > 300 {
			s.Log = s.Log[len(s.Log)-300:]
		}
	})
}

// start claims the engine for one run; false if something is already running.
func (e *engine) start(phase, run string) (context.Context, bool) {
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
	e.st.Summary = nil
	e.st.Started = time.Now()
	e.st.Seq++
	return ctx, true
}

func (e *engine) finish(phase, errText string) {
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

// Cancel asks a running install to stop after the driver it is on.
func (e *engine) Cancel() {
	e.mu.Lock()
	c := e.cancel
	busy := e.st.Busy
	e.mu.Unlock()
	if busy && c != nil {
		e.logf("Stopping after the driver being installed now…")
		c()
	}
}

// Check scans the hardware and looks for driver updates, installing nothing.
func (e *engine) Check() bool {
	ctx, ok := e.start("scanning", "check")
	if !ok {
		return false
	}
	go func() {
		err := e.scanAndSearch(ctx)
		if err != nil {
			e.finish("error", err.Error())
			return
		}
		e.finish("done", "")
	}()
	return true
}

func (e *engine) scanAndSearch(ctx context.Context) error {
	e.set(func(s *State) { s.Phase = "scanning" })
	e.logf("Scanning this computer's devices…")
	res, err := e.be.Scan(ctx)
	if err != nil {
		return fmt.Errorf("The scan failed: %v", err)
	}
	devs := classify(res.Devices)
	e.set(func(s *State) {
		s.Devices = devs
		s.Scanned = true
		s.RebootPending = res.RebootPending
	})
	nPer, nBad := 0, 0
	for _, d := range devs {
		if d.Peripheral {
			nPer++
		}
		if d.Status != "ok" {
			nBad++
		}
	}
	e.logf("Found %d devices (%d are connected devices and peripherals); %d show a driver problem.", len(devs), nPer, nBad)
	if !e.be.CanInstall() {
		e.set(func(s *State) {
			s.Searched = true
			s.SearchErr = "Updatie can only look for and install drivers on Windows."
		})
		return nil
	}
	e.set(func(s *State) { s.Phase = "searching" })
	e.logf("Asking Windows Update for newer and missing drivers (this can take a minute)…")
	ups, err := e.be.Search(ctx)
	if err != nil {
		e.set(func(s *State) { s.Searched = true; s.SearchErr = err.Error() })
		e.logf("Driver search failed: %v", err)
		return nil
	}
	devs, ups = matchUpdates(devs, ups)
	e.set(func(s *State) { s.Devices = devs; s.Updates = ups; s.Searched = true; s.SearchErr = "" })
	e.logf("Windows Update offers %d driver%s.", len(ups), plural(len(ups)))
	return nil
}

// Fix is the one-click run: scan, search, install everything wanted, check
// again. It never restarts the computer. ids limits it to some updates; empty means all.
func (e *engine) Fix(ids []string) bool {
	ctx, ok := e.start("scanning", "fix")
	if !ok {
		return false
	}
	go func() {
		e.set(func(s *State) { s.RebootNeeded = false; s.RebootAt = "" })
		if err := e.scanAndSearch(ctx); err != nil {
			e.finish("error", err.Error())
			return
		}
		st := e.snapshot()
		if st.SearchErr != "" {
			e.finish("error", st.SearchErr)
			return
		}
		want := map[string]bool{}
		for _, id := range ids {
			want[id] = true
		}
		var todo []Update
		e.set(func(s *State) {
			for i := range s.Updates {
				u := &s.Updates[i]
				u.Selected = len(want) == 0 || want[u.ID]
				if u.Selected {
					u.State = "waiting"
					u.Message = ""
					todo = append(todo, *u)
				} else {
					u.State = ""
				}
			}
		})
		if len(todo) == 0 {
			e.set(func(s *State) {
				s.Summary = &Summary{Text: "Everything Windows Update knows about is already up to date."}
				s.Summary.StillMissing = missingNames(s.Devices)
			})
			e.logf("Nothing to install.")
			e.finish("done", "")
			return
		}
		e.set(func(s *State) { s.Phase = "restorepoint" })
		if e.be.Admin() {
			e.logf("Making a System Restore point first, so this can be undone…")
			name, err := e.be.RestorePoint(ctx)
			if err != nil {
				e.logf("No restore point made (%v). Carrying on.", err)
			} else {
				e.set(func(s *State) { s.Restore = name })
				e.logf("Restore point made: %s", name)
			}
		} else {
			e.finish("error", "Updatie needs to run as administrator to install drivers. Close it and open it again, then choose Yes when Windows asks.")
			return
		}
		e.set(func(s *State) { s.Phase = "installing" })
		e.logf("Installing %d driver%s. The computer will NOT restart.", len(todo), plural(len(todo)))
		err := e.be.Install(ctx, todo, func(ev Event) { e.apply(ev) })
		if err != nil {
			e.logf("Install stopped: %v", err)
		}
		// anything that never got an answer
		e.set(func(s *State) {
			for i := range s.Updates {
				u := &s.Updates[i]
				if u.State == "waiting" || u.State == "downloading" || u.State == "installing" {
					if ctx.Err() != nil {
						u.State, u.Message = "skipped", "Stopped before this one."
					} else {
						u.State, u.Message = "failed", "The installer gave no answer for this driver. See the activity log (Save log)."
					}
				}
			}
		})
		// look again
		e.set(func(s *State) { s.Phase = "verifying" })
		e.logf("Asking Windows to look for new hardware, then checking again…")
		vctx := context.Background()
		_ = e.be.Rescan(vctx)
		res, serr := e.be.Scan(vctx)
		if serr == nil {
			devs := classify(res.Devices)
			e.set(func(s *State) {
				s.RebootPending = res.RebootPending
				s.Devices = devs
			})
			e.set(func(s *State) {
				// carry the update info over onto the fresh device list
				_, s.Updates = matchUpdates(s.Devices, s.Updates)
			})
		}
		e.set(func(s *State) { s.Summary = summarise(s) })
		st = e.snapshot()
		e.logf("%s", st.Summary.Text)
		e.finish("done", "")
	}()
	return true
}

// hresultHelp explains the Windows Update error codes people actually meet.
var hresultHelp = map[string]string{
	"0x80240016": "Another install is running or Windows is waiting for a restart. Restart the computer, then run Updatie again.",
	"0x80240024": "Windows Update says there is nothing it can install right now. Try again after a restart.",
	"0x80070005": "Access denied. Close Updatie and open it again as administrator.",
	"0x80070422": "The Windows Update service is turned off.",
	"0x8024001E": "Windows Update was shutting down or busy. Try again.",
	"0x80240022": "Windows Update could not install any of the updates.",
	"0x80246007": "The download did not finish. Check the internet connection and try again.",
	"0x80072EE2": "The connection to Windows Update timed out.",
	"0x80072EFD": "Could not reach Windows Update. Check the internet connection.",
	"0x800F0922": "Windows could not apply the update (not enough room in the system partition, or a VPN is on).",
	"0x80240438": "Windows Update could not be reached (proxy or network settings).",
	"0x8024402C": "Windows Update could not be reached (proxy or network settings).",
	"0x80240034": "The download failed. Try again.",
	"0x80242014": "The update is waiting for a restart.",
	"0x8007000D": "The downloaded file is damaged. Try again.",
	"0x800705B4": "Windows Update timed out. Try again.",
}

// explain adds a plain-words hint after any 0x8... code in msg.
func explain(msg string) string {
	up := strings.ToUpper(msg)
	for code, help := range hresultHelp {
		if strings.Contains(up, strings.ToUpper(code)) {
			return msg + " " + help
		}
	}
	return msg
}

func (e *engine) apply(ev Event) {
	if ev.Stage == "log" {
		e.logf("%s", ev.Message)
		return
	}
	if ev.Stage == "failed" || ev.Stage == "skipped" {
		ev.Message = explain(ev.Message)
	}
	e.set(func(s *State) {
		for i := range s.Updates {
			u := &s.Updates[i]
			if u.ID != ev.ID {
				continue
			}
			u.State = ev.Stage
			if ev.Message != "" {
				u.Message = ev.Message
			}
			if ev.Reboot {
				u.Reboot = true
				s.RebootNeeded = true
			}
			break
		}
	})
	for _, u := range e.snapshot().Updates {
		if u.ID == ev.ID {
			switch ev.Stage {
			case "downloading":
				e.logf("Downloading %s", u.Title)
			case "installing":
				e.logf("Installing %s", u.Title)
			case "done":
				e.logf("Installed: %s%s", u.Title, ifStr(ev.Reboot, " (needs a restart to finish)"))
			case "failed":
				e.logf("Failed: %s — %s", u.Title, ev.Message)
			case "skipped":
				e.logf("Skipped: %s — %s", u.Title, ev.Message)
			}
		}
	}
}

func summarise(s *State) *Summary {
	sm := &Summary{}
	for _, u := range s.Updates {
		switch u.State {
		case "done":
			sm.Installed++
		case "failed":
			sm.Failed++
		case "skipped":
			sm.Skipped++
		}
	}
	sm.StillMissing = missingNames(s.Devices)
	for _, d := range s.Devices {
		if d.Status == "outdated" {
			sm.StillOld++
		}
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("%d driver%s installed", sm.Installed, plural(sm.Installed)))
	if sm.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", sm.Failed))
	}
	if sm.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", sm.Skipped))
	}
	if n := len(sm.StillMissing); n > 0 {
		parts = append(parts, fmt.Sprintf("%d device%s still without a driver", n, plural(n)))
	}
	t := "Finished: " + strings.Join(parts, ", ") + "."
	if s.RebootNeeded || s.RebootPending {
		t += " Restart the computer when you're ready to finish the job."
	}
	sm.Text = t
	return sm
}

func missingNames(devs []Device) []string {
	var out []string
	for _, d := range devs {
		if d.Status == "missing" && d.Peripheral {
			out = append(out, d.Name)
		}
	}
	return out
}

// Reboot starts a cancellable restart countdown. Only ever called because the user clicked.
func (e *engine) Reboot(delay int) error {
	if delay < 10 {
		delay = 10
	}
	if delay > 600 {
		delay = 600
	}
	if err := e.be.Reboot(context.Background(), delay); err != nil {
		return err
	}
	at := time.Now().Add(time.Duration(delay) * time.Second).Format(time.RFC3339)
	e.set(func(s *State) { s.RebootAt = at })
	e.logf("Restart scheduled in %d seconds (you can cancel it).", delay)
	return nil
}

func (e *engine) CancelReboot() error {
	err := e.be.CancelReboot(context.Background())
	e.set(func(s *State) { s.RebootAt = "" })
	if err == nil {
		e.logf("Restart cancelled.")
	}
	return err
}

// ---- classification ----

var peripheralClass = map[string]bool{
	"usb": true, "usbdevice": true, "mouse": true, "keyboard": true, "hidclass": true, "monitor": true,
	"display": true, "net": true, "bluetooth": true, "media": true, "audioendpoint": true, "camera": true,
	"image": true, "printer": true, "printqueue": true, "wpd": true, "diskdrive": true, "cdrom": true,
	"ports": true, "modem": true, "smartcardreader": true, "biometric": true, "sensor": true,
	"xboxcomposite": true, "xnacomposite": true, "scsiadapter": true, "firmware": false, "battery": true,
	"fdc": false, "floppydisk": true, "tapedrive": true, "1394": true, "pcmcia": true, "securitydevices": true,
}

var noiseClass = map[string]bool{
	"softwaredevice": true, "volume": true, "volumesnapshot": true, "swdevice": true, "legacydriver": true,
	"computer": true, "audioendpoint": true, "extension": true,
	"softwarecomponent": true, "hidclass-collection": true,
}

var friendly = map[string]string{
	"usb": "USB", "usbdevice": "USB", "mouse": "Mouse and pointing", "keyboard": "Keyboard", "hidclass": "Input devices (HID)",
	"monitor": "Monitor", "display": "Graphics", "net": "Network", "bluetooth": "Bluetooth", "media": "Sound and video",
	"audioendpoint": "Sound", "camera": "Camera", "image": "Camera and scanner", "printer": "Printer", "printqueue": "Printer",
	"wpd": "Phone and portable", "diskdrive": "Storage", "cdrom": "Disc drive", "ports": "Ports (COM and LPT)", "modem": "Modem",
	"smartcardreader": "Smart card reader", "biometric": "Fingerprint and face", "sensor": "Sensors", "system": "System devices",
	"scsiadapter": "Storage controller", "hdc": "Storage controller", "battery": "Battery", "processor": "Processor",
	"firmware": "Firmware", "securitydevices": "Security", "xboxcomposite": "Game controller", "net-wifi": "Network",
}

var problemText = map[int]string{
	1: "Not set up yet", 3: "Windows is low on memory for this device", 10: "The device can't start", 12: "Not enough free resources",
	14: "Needs a restart to work", 18: "Needs its drivers reinstalled", 19: "Its registry entry is damaged", 21: "Being removed",
	22: "Turned off", 24: "Not present or not working", 28: "No driver installed", 29: "Turned off by the computer's firmware",
	31: "Not working properly", 32: "Its driver is turned off", 33: "Windows can't work out what it needs", 34: "Needs manual settings",
	35: "The computer's firmware lacks what it needs", 36: "Interrupt clash", 37: "The driver returned an error", 38: "An earlier driver is still loaded",
	39: "The driver is damaged or missing", 40: "Its registry entry is damaged", 41: "The driver loaded but the device isn't found",
	42: "Duplicate device", 43: "Windows stopped it after it reported problems", 44: "An application stopped it", 45: "Not connected",
	46: "Windows is shutting down", 47: "Prepared for safe removal", 48: "The driver is blocked", 49: "Registry too large",
	50: "Can't apply its settings", 51: "Waiting for another device", 52: "Its driver isn't signed", 53: "Reserved for debugging", 54: "Failed during reset",
}

// classify fills in category, peripheral and status, drops noise, and sorts.
func classify(in []Device) []Device {
	out := make([]Device, 0, len(in))
	for _, d := range in {
		cl := strings.ToLower(d.Class)
		if noiseClass[cl] && cl != "printqueue" && cl != "audioendpoint" {
			continue
		}
		if cl == "printqueue" || cl == "audioendpoint" {
			continue // virtual queues / endpoints belong to a real device already listed
		}
		if d.Name == "" {
			d.Name = "Unknown device"
		}
		if c, ok := friendly[cl]; ok {
			d.Category = c
		} else if d.Class != "" {
			d.Category = d.Class
		} else {
			d.Category = "Other devices"
		}
		d.Peripheral = peripheralClass[cl] || cl == "" // unknown class devices are things you plugged in
		if strings.HasPrefix(strings.ToUpper(d.ID), "USB\\") && !strings.Contains(strings.ToLower(d.Name), "root hub") {
			d.Peripheral = true
		}
		if strings.Contains(strings.ToLower(d.Name), "root hub") || strings.Contains(strings.ToLower(d.Name), "host controller") {
			d.Peripheral = false
		}
		d.Problem = problemText[d.Code]
		switch {
		case d.Code == 0:
			d.Status = "ok"
		case d.Code == 22 || d.Code == 29 || d.Code == 32:
			d.Status = "disabled"
		case d.Code == 28 || d.Code == 1 || d.Code == 39 || d.Code == 18 || d.Code == 10 && d.Version == "":
			d.Status = "missing"
		default:
			d.Status = "problem"
		}
		if d.Status == "ok" && d.Version == "" && cl == "" {
			d.Status = "missing"
			d.Problem = "No driver installed"
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Peripheral != b.Peripheral {
			return a.Peripheral
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

// matchUpdates links Windows Update drivers to the devices they are for, by
// hardware ID. A device that has a driver and a match is "outdated"; one with
// no driver and a match is "missing" (and fixable).
func matchUpdates(devs []Device, ups []Update) ([]Device, []Update) {
	byHW := map[string][]int{}
	for i, d := range devs {
		devs[i].UpdateIDs = nil
		if devs[i].Status == "outdated" {
			devs[i].Status = "ok"
		}
		for _, h := range d.HWIDs {
			h = strings.ToLower(strings.TrimSpace(h))
			if h != "" {
				byHW[h] = append(byHW[h], i)
			}
		}
	}
	for ui := range ups {
		u := &ups[ui]
		u.Devices = nil
		seen := map[int]bool{}
		for _, h := range u.HWIDs {
			for _, di := range byHW[strings.ToLower(strings.TrimSpace(h))] {
				if seen[di] {
					continue
				}
				seen[di] = true
				d := &devs[di]
				d.UpdateIDs = append(d.UpdateIDs, u.ID)
				u.Devices = append(u.Devices, d.Name)
				if d.Status == "ok" && u.State != "done" {
					d.Status = "outdated"
				}
			}
		}
		if u.State == "" {
			u.Selected = true
		}
	}
	return devs, ups
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func ifStr(c bool, s string) string {
	if c {
		return s
	}
	return ""
}
