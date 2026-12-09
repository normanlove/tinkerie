package updatie

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fastDemo() *demoBackend {
	d := newDemo()
	d.delay = 5 * time.Millisecond
	return d
}

func waitIdle(t *testing.T, e *engine) {
	t.Helper()
	for i := 0; i < 600; i++ {
		if !e.busy() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("engine never finished")
}

func TestClassify(t *testing.T) {
	in := []Device{
		{ID: "USB\\VID_1&PID_2\\1", Name: "", Class: "", Code: 28},
		{ID: "USB\\ROOT_HUB30\\1", Name: "USB Root Hub (USB 3.0)", Class: "USB"},
		{ID: "SWD\\X", Name: "Volume", Class: "Volume"},
		{ID: "PCI\\1", Name: "GPU", Class: "Display", Version: "1.0"},
		{ID: "PCI\\2", Name: "Off card", Class: "Net", Code: 22},
		{ID: "ACPI\\1", Name: "CPU", Class: "Processor", Version: "1"},
		{ID: "SWD\\MM", Name: "Speakers", Class: "AudioEndpoint"},
	}
	out := classify(in)
	by := map[string]Device{}
	for _, d := range out {
		by[d.ID] = d
	}
	if len(out) != 5 {
		t.Fatalf("expected noise dropped, got %d devices", len(out))
	}
	if d := by["USB\\VID_1&PID_2\\1"]; d.Status != "missing" || d.Name != "Unknown device" || !d.Peripheral {
		t.Errorf("unknown device: %+v", d)
	}
	if by["USB\\ROOT_HUB30\\1"].Peripheral {
		t.Error("root hub should not be a peripheral")
	}
	if by["PCI\\2"].Status != "disabled" {
		t.Error("code 22 is disabled, not missing")
	}
	if !by["PCI\\1"].Peripheral || by["ACPI\\1"].Peripheral {
		t.Error("peripheral flags wrong")
	}
	if !out[0].Peripheral {
		t.Error("peripherals should sort first")
	}
}

func TestMatchUpdates(t *testing.T) {
	devs := classify([]Device{
		{ID: "PCI\\A", Name: "GPU", Class: "Display", Version: "1", HWIDs: []string{"PCI\\VEN_1&DEV_2&SUBSYS_3", "PCI\\VEN_1&DEV_2"}},
		{ID: "USB\\B", Name: "", Class: "", Code: 28, HWIDs: []string{"USB\\VID_9&PID_9"}},
	})
	ups := []Update{{ID: "x", HWIDs: []string{"pci\\ven_1&dev_2"}}, {ID: "y", HWIDs: []string{"USB\\VID_9&PID_9"}}, {ID: "z", HWIDs: []string{"NOPE"}}}
	devs, ups = matchUpdates(devs, ups)
	st := map[string]string{}
	for _, d := range devs {
		st[d.ID] = d.Status
	}
	if st["PCI\\A"] != "outdated" || st["USB\\B"] != "missing" {
		t.Errorf("statuses %v", st)
	}
	if len(ups[0].Devices) != 1 || len(ups[2].Devices) != 0 {
		t.Errorf("device links wrong: %+v", ups)
	}
}

func TestOneClickFlowNeverRestarts(t *testing.T) {
	be := fastDemo()
	e := newEngine(be)
	if !e.Fix(nil) {
		t.Fatal("Fix did not start")
	}
	if e.Fix(nil) || e.Check() {
		t.Error("a second run must not start while busy")
	}
	waitIdle(t, e)
	s := e.snapshot()
	if s.Phase != "done" || s.Summary == nil {
		t.Fatalf("phase %q err %q", s.Phase, s.Error)
	}
	if s.Summary.Installed != len(demoUpdates) || s.Summary.Failed != 0 {
		t.Errorf("summary %+v", s.Summary)
	}
	if !s.RebootNeeded {
		t.Error("GPU/audio drivers should ask for a restart")
	}
	if s.RebootAt != "" || be.rebooting {
		t.Fatal("Updatie restarted (or scheduled a restart) on its own")
	}
	for _, d := range s.Devices {
		if d.Peripheral && d.Status != "ok" {
			t.Errorf("%s still %s after fixing", d.Name, d.Status)
		}
	}
	if s.Restore == "" {
		t.Error("no restore point recorded")
	}
	// restart only on request, and cancellable
	if err := e.Reboot(60); err != nil || e.snapshot().RebootAt == "" {
		t.Fatalf("reboot: %v", err)
	}
	if err := e.CancelReboot(); err != nil || e.snapshot().RebootAt != "" {
		t.Fatalf("cancel: %v", err)
	}
}

func TestFailureIsReportedAndOthersContinue(t *testing.T) {
	be := fastDemo()
	be.failID = "u-wifi"
	e := newEngine(be)
	e.Fix(nil)
	waitIdle(t, e)
	s := e.snapshot()
	if s.Summary.Failed != 1 || s.Summary.Installed != len(demoUpdates)-1 {
		t.Errorf("summary %+v", s.Summary)
	}
	if !strings.Contains(s.Summary.Text, "1 failed") {
		t.Errorf("text %q", s.Summary.Text)
	}
}

func TestCheckInstallsNothing(t *testing.T) {
	be := fastDemo()
	e := newEngine(be)
	e.Check()
	waitIdle(t, e)
	s := e.snapshot()
	if len(s.Updates) != len(demoUpdates) || len(be.installed) != 0 {
		t.Errorf("updates %d installed %d", len(s.Updates), len(be.installed))
	}
}

func TestSelectedOnly(t *testing.T) {
	be := fastDemo()
	e := newEngine(be)
	e.Fix([]string{"u-audio"})
	waitIdle(t, e)
	if len(be.installed) != 1 || !be.installed["u-audio"] {
		t.Errorf("installed %v", be.installed)
	}
}

func TestStopSkipsTheRest(t *testing.T) {
	be := fastDemo()
	be.delay = 60 * time.Millisecond
	e := newEngine(be)
	e.Fix(nil)
	for i := 0; i < 400 && e.snapshot().Phase != "installing"; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	e.Cancel()
	waitIdle(t, e)
	s := e.snapshot()
	if s.Summary == nil || s.Summary.Skipped == 0 {
		t.Errorf("expected skipped drivers: %+v", s.Summary)
	}
}

func TestGuard(t *testing.T) {
	be := fastDemo()
	s := &server{host: "127.0.0.1:47826", eng: newEngine(be), be: be}
	h := s.guard(s.routes())
	do := func(method, path, host, hdr string) int {
		r := httptest.NewRequest(method, path, nil)
		r.Host = host
		if hdr != "" {
			r.Header.Set("X-Updatie", hdr)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := do("GET", "/api/state", "evil.example:47826", "1"); c != http.StatusForbidden {
		t.Errorf("foreign host: %d", c)
	}
	if c := do("POST", "/api/reboot", "127.0.0.1:47826", ""); c != http.StatusForbidden {
		t.Errorf("no header: %d", c)
	}
	if c := do("GET", "/api/reboot", "127.0.0.1:47826", "1"); c != http.StatusMethodNotAllowed {
		t.Errorf("GET reboot: %d", c)
	}
	if c := do("GET", "/api/state", "127.0.0.1:47826", "1"); c != 200 {
		t.Errorf("state: %d", c)
	}
	if c := do("GET", "/", "127.0.0.1:47826", ""); c != 200 {
		t.Errorf("index: %d", c)
	}
}
