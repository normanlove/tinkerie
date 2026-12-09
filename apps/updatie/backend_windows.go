//go:build windows

// Updatie's Windows backend: hardware comes from WMI, drivers come from the
// Windows Update Agent (the same service Settings > Windows Update uses), all
// driven through the PowerShell that ships with Windows. Nothing here ever
// restarts the computer except Reboot(), which the person has to ask for.
// Part of the nrmluvdev maker suite. Created by nrmluvdev.
package updatie

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed ps/*.ps1
var psFS embed.FS

type winBackend struct {
	dir string // where the scripts are unpacked
}

func newBackend(dir string) backend {
	if os.Getenv("UPDATIE_DEMO") != "" {
		return newDemo()
	}
	return &winBackend{dir: filepath.Join(dir, "ps")}
}

func (w *winBackend) Name() string     { return "windows" }
func (w *winBackend) Admin() bool      { return isAdmin() }
func (w *winBackend) CanInstall() bool { return true }

// script unpacks an embedded script and returns its path.
func (w *winBackend) script(name string) (string, error) {
	b, err := psFS.ReadFile("ps/" + name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(w.dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(w.dir, name)
	return p, os.WriteFile(p, b, 0o644)
}

func hidden(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func (w *winBackend) psCmd(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	p, err := w.script(name)
	if err != nil {
		return nil, err
	}
	a := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", p}, args...)
	return hidden(exec.CommandContext(ctx, "powershell.exe", a...)), nil
}

// run runs a script to completion and returns its standard output.
func (w *winBackend) run(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd, err := w.psCmd(ctx, name, args...)
	if err != nil {
		return nil, err
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 400 {
			msg = msg[:400]
		}
		if ctx.Err() != nil {
			return nil, errors.New("timed out")
		}
		return nil, fmt.Errorf("%v %s", err, msg)
	}
	return bytes.TrimPrefix(out.Bytes(), []byte("\xef\xbb\xbf")), nil
}

// strList accepts a JSON string, a list, or null (PowerShell flattens one-item lists).
type strList []string

func (s *strList) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		if one != "" {
			*s = strList{one}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return nil
	}
	*s = many
	return nil
}

func (w *winBackend) Scan(ctx context.Context) (scanResult, error) {
	out, err := w.run(ctx, 4*time.Minute, "scan.ps1")
	if err != nil {
		return scanResult{}, err
	}
	var raw struct {
		Reboot  bool `json:"reboot"`
		Devices []struct {
			ID    string  `json:"id"`
			Name  string  `json:"name"`
			Class string  `json:"class"`
			Maker string  `json:"maker"`
			Code  int     `json:"code"`
			Ver   string  `json:"ver"`
			Date  string  `json:"date"`
			Prov  string  `json:"prov"`
			HWIDs strList `json:"hwids"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return scanResult{}, fmt.Errorf("unreadable scan result: %v", err)
	}
	res := scanResult{RebootPending: raw.Reboot}
	for _, d := range raw.Devices {
		res.Devices = append(res.Devices, Device{ID: d.ID, Name: d.Name, Class: d.Class, Maker: d.Maker, Code: d.Code,
			Version: d.Ver, Date: d.Date, Provider: d.Prov, HWIDs: d.HWIDs})
	}
	return res, nil
}

func (w *winBackend) Search(ctx context.Context) ([]Update, error) {
	out, err := w.run(ctx, 12*time.Minute, "search.ps1")
	if err != nil {
		return nil, err
	}
	var raw struct {
		OK      bool   `json:"ok"`
		Error   string `json:"error"`
		Updates []struct {
			ID    string  `json:"id"`
			Title string  `json:"title"`
			Maker string  `json:"maker"`
			Model string  `json:"model"`
			Class string  `json:"class"`
			Date  string  `json:"date"`
			Size  float64 `json:"size"`
			HWID  string  `json:"hwid"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("unreadable search result: %v", err)
	}
	if !raw.OK {
		return nil, fmt.Errorf("Windows Update: %s", raw.Error)
	}
	var ups []Update
	for _, u := range raw.Updates {
		ups = append(ups, Update{ID: u.ID, Title: u.Title, Maker: u.Maker, Model: u.Model, Class: u.Class,
			Date: u.Date, SizeMB: u.Size, HWIDs: []string{u.HWID}, Selected: true})
	}
	return ups, nil
}

func (w *winBackend) Install(ctx context.Context, ups []Update, emit func(Event)) error {
	ids := make([]string, 0, len(ups))
	for _, u := range ups {
		ids = append(ids, u.ID)
	}
	return w.streamInstall(ctx, "install.ps1", ids, "", emit)
}

// streamInstall runs an install script that reads update IDs (one per line)
// and reports EVT| lines; idPrefix is put back on each ID it reports.
func (w *winBackend) streamInstall(ctx context.Context, script string, ids []string, idPrefix string, emit func(Event)) error {
	if !isAdmin() {
		return errors.New("administrator rights are needed")
	}
	if err := os.MkdirAll(w.dir, 0o755); err != nil {
		return err
	}
	if idPrefix != "" {
		inner := emit
		emit = func(ev Event) {
			if ev.ID != "" {
				ev.ID = idPrefix + ev.ID
			}
			inner(ev)
		}
	}
	// One ID per line: Windows PowerShell 5.1 mangles a JSON list (see install.ps1).
	idsFile := filepath.Join(w.dir, "install-ids.txt")
	cancelFile := filepath.Join(w.dir, "install-cancel.flag")
	_ = os.Remove(cancelFile)
	if err := os.WriteFile(idsFile, []byte(strings.Join(ids, "\r\n")+"\r\n"), 0o644); err != nil {
		return err
	}
	// Cancelling means "stop after the driver being installed": a flag file the
	// script checks between drivers. The installer itself is never killed.
	cmd, err := w.psCmd(context.Background(), script, idsFile, cancelFile)
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		return err
	}
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = os.WriteFile(cancelFile, []byte("stop"), 0o644)
		case <-finished:
		}
	}()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	gotEvent := false
	for sc.Scan() {
		line := strings.TrimPrefix(strings.TrimSpace(sc.Text()), "\xef\xbb\xbf")
		if !strings.HasPrefix(line, "EVT|") {
			if line != "" {
				emit(Event{Stage: "log", Message: line})
			}
			continue
		}
		var ev Event
		if json.Unmarshal([]byte(line[4:]), &ev) == nil && (ev.ID != "" || ev.Stage == "log") {
			gotEvent = true
			emit(ev)
		}
	}
	err = cmd.Wait()
	close(finished)
	_ = os.Remove(cancelFile)
	if e := strings.TrimSpace(errb.String()); e != "" {
		if len(e) > 1500 {
			e = e[:1500]
		}
		emit(Event{Stage: "log", Message: "PowerShell said: " + e})
	}
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		if !gotEvent || msg != "" {
			return fmt.Errorf("%v %s", err, msg)
		}
	}
	return nil
}

func (w *winBackend) Rescan(ctx context.Context) error {
	c, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return hidden(exec.CommandContext(c, "pnputil.exe", "/scan-devices")).Run()
}

func (w *winBackend) RestorePoint(ctx context.Context) (string, error) {
	out, err := w.run(ctx, 5*time.Minute, "restore.ps1")
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(string(out))
	if strings.HasPrefix(s, "ERR|") {
		return "", errors.New(strings.TrimPrefix(s, "ERR|"))
	}
	return "Updatie: before driver updates (Windows keeps at most one a day)", nil
}

func (w *winBackend) Reboot(ctx context.Context, delaySec int) error {
	return hidden(exec.Command("shutdown.exe", "/r", "/t", fmt.Sprint(delaySec), "/c",
		"Updatie: restarting to finish installing drivers. Open Updatie to cancel.")).Run()
}

func (w *winBackend) CancelReboot(ctx context.Context) error {
	return hidden(exec.Command("shutdown.exe", "/a")).Run()
}
