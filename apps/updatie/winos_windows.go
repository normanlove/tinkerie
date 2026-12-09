//go:build windows

// The System update tab on Windows: Windows Update for monthly and version
// updates, Microsoft's own Installation Assistant for fetching a new version
// at once, and removal of the settings that hold updates back. Nothing here
// restarts the computer except Restart(), which the person has to ask for.
// Part of the nrmluvdev maker suite. Created by nrmluvdev.
package updatie

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type winOS struct{ *winBackend }

func newOSBackend(dir string) osBackend {
	if os.Getenv("UPDATIE_DEMO") != "" {
		return newDemoOS(os.Getenv("UPDATIE_DEMO_OS"))
	}
	return &winOS{&winBackend{dir: filepath.Join(dir, "ps")}}
}

func (w *winOS) Name() string { return "windows" }
func (w *winOS) Admin() bool  { return isAdmin() }

func (w *winOS) Check(ctx context.Context, emit func(string)) (OSCheck, error) {
	emit("Reading the Windows version, hardware and update settings, and asking Windows Update (this can take a minute)…")
	out, err := w.run(ctx, 15*time.Minute, "osinfo.ps1")
	if err != nil {
		return OSCheck{}, err
	}
	var raw winRaw
	if err := json.Unmarshal(out, &raw); err != nil {
		return OSCheck{}, fmt.Errorf("unreadable system information: %v", err)
	}
	return buildWindows(raw, time.Now()), nil
}

// companions are removed together with a setting, so nothing half-applied is left.
var companions = map[string][]string{
	"TargetReleaseVersion":            {"TargetReleaseVersion", "TargetReleaseVersionInfo", "ProductVersion"},
	"DeferFeatureUpdates":             {"DeferFeatureUpdates", "DeferFeatureUpdatesPeriodInDays", "BranchReadinessLevel"},
	"DeferFeatureUpdatesPeriodInDays": {"DeferFeatureUpdates", "DeferFeatureUpdatesPeriodInDays"},
	"PauseFeatureUpdatesStartTime":    {"PauseFeatureUpdatesStartTime", "PauseFeatureUpdatesEndTime"},
	"WUServer":                        {"WUServer", "WUStatusServer", "UseWUServer"},
}

func (w *winOS) Fix(ctx context.Context, b Blocker) error {
	if !isAdmin() {
		return errors.New("administrator rights are needed")
	}
	switch {
	case strings.HasPrefix(b.ID, "svc:"):
		name := strings.TrimPrefix(b.ID, "svc:")
		if !allowedServices[strings.ToLower(name)] {
			return errors.New("not a service Updatie may change")
		}
		_, err := w.run(ctx, 2*time.Minute, "osfix.ps1", "-Action", "svc", "-Name", name)
		return err
	case strings.HasPrefix(b.ID, "reg:"):
		key, name, ok := splitRegBlocker(b.ID)
		if !ok {
			return errors.New("not a setting Updatie may change")
		}
		names := []string{name}
		if c, ok := companions[name]; ok {
			names = c
		}
		_, err := w.run(ctx, 2*time.Minute, "osfix.ps1", "-Action", "reg", "-Key", key,
			"-Names", strings.Join(names, ","), "-BackupDir", filepath.Join(filepath.Dir(w.dir), "backups"))
		return err
	}
	return errors.New("this one can't be fixed automatically")
}

func (w *winOS) Install(ctx context.Context, ups []OSUpdate, emit func(Event)) error {
	var wuIDs []string
	for _, u := range ups {
		if u.Method == "wu" {
			wuIDs = append(wuIDs, strings.TrimPrefix(u.ID, "wu:"))
		}
	}
	// Microsoft's assistants first: they hand over to their own window, and
	// Windows Update should not be installing at the same moment.
	for _, u := range ups {
		if u.Method != "assistant" {
			continue
		}
		if ctx.Err() != nil {
			emit(Event{ID: u.ID, Stage: "skipped", Message: "Stopped before this one."})
			continue
		}
		w.runAssistant(ctx, u, emit)
	}
	if len(wuIDs) > 0 {
		return w.streamInstall(ctx, "osinstall.ps1", wuIDs, "wu:", emit)
	}
	return nil
}

// runAssistant downloads Microsoft's Installation Assistant, checks Microsoft signed it, and opens it.
func (w *winOS) runAssistant(ctx context.Context, u OSUpdate, emit func(Event)) {
	url, file := assistant11URL, "Windows11InstallationAssistant.exe"
	if u.ID == "assistant10" {
		url, file = assistant10URL, "Windows10UpdateAssistant.exe"
	}
	dir := filepath.Join(filepath.Dir(w.dir), "downloads")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, file)
	emit(Event{ID: u.ID, Stage: "downloading"})
	if err := download(ctx, url, path, func(msg string) { emit(Event{Stage: "log", Message: msg}) }); err != nil {
		emit(Event{ID: u.ID, Stage: "failed", Message: "Could not download Microsoft's tool: " + err.Error() +
			". You can get it yourself from microsoft.com/software-download."})
		return
	}
	out, err := w.run(ctx, time.Minute, "signcheck.ps1", "-Path", path)
	if err != nil || strings.TrimSpace(string(out)) != "OK" {
		_ = os.Remove(path)
		reason := strings.TrimSpace(string(out))
		if err != nil {
			reason = err.Error()
		}
		emit(Event{ID: u.ID, Stage: "failed", Message: "The downloaded file is not signed by Microsoft, so it was not run (" + reason + ")."})
		return
	}
	emit(Event{ID: u.ID, Stage: "installing"})
	cmd := exec.Command(path, "/SkipEULA")
	if err := cmd.Start(); err != nil {
		emit(Event{ID: u.ID, Stage: "failed", Message: "Could not start Microsoft's tool: " + err.Error()})
		return
	}
	go cmd.Wait()
	emit(Event{ID: u.ID, Stage: "done", Reboot: true,
		Message: "Microsoft's tool is open in its own window and is downloading and installing the update there. It decides when its own restart happens, so watch for its Restart button."})
}

// download fetches url into path (through a .part file) and logs progress.
func download(ctx context.Context, url, path string, logf func(string)) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("the server answered %s", resp.Status)
	}
	part := path + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, resp.Body)
	f.Close()
	if err != nil {
		os.Remove(part)
		return err
	}
	if resp.ContentLength > 0 && n != resp.ContentLength {
		os.Remove(part)
		return errors.New("the download was cut short")
	}
	logf(fmt.Sprintf("Downloaded %.1f MB.", float64(n)/1e6))
	_ = os.Remove(path)
	return os.Rename(part, path)
}

func (w *winOS) Restart(ctx context.Context, delaySec int) error { return w.Reboot(ctx, delaySec) }
func (w *winOS) CancelRestart(ctx context.Context) error         { return w.CancelReboot(ctx) }
