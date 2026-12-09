package updatie

import (
	"context"
	"errors"
	"sync"
	"time"
)

// demoBackend pretends to be a Windows PC with some missing and old drivers,
// so the whole one-click flow can be seen (and tested) on any computer.
// Start Updatie with the environment variable UPDATIE_DEMO=1. It never
// installs or restarts anything.
type demoBackend struct {
	mu        sync.Mutex
	installed map[string]bool
	rebooting bool
	delay     time.Duration
	failID    string // update that should fail, for tests
}

func newDemo() *demoBackend {
	return &demoBackend{installed: map[string]bool{}, delay: 700 * time.Millisecond}
}

func (d *demoBackend) Name() string     { return "demo" }
func (d *demoBackend) Admin() bool      { return true }
func (d *demoBackend) CanInstall() bool { return true }

var demoUpdates = []Update{
	{ID: "u-gpu", Title: "NVIDIA - Display - 31.0.15.5222", Maker: "NVIDIA", Class: "Display", Date: "2026-10-02", SizeMB: 612, HWIDs: []string{"PCI\\VEN_10DE&DEV_2684&SUBSYS_1"}},
	{ID: "u-audio", Title: "Realtek - MEDIA - 6.0.9650.1", Maker: "Realtek", Class: "Media", Date: "2026-08-19", SizeMB: 18.4, HWIDs: []string{"HDAUDIO\\FUNC_01&VEN_10EC&DEV_0897"}},
	{ID: "u-wifi", Title: "Intel - Net - 23.60.0.7", Maker: "Intel", Class: "Net", Date: "2026-09-11", SizeMB: 9.7, HWIDs: []string{"PCI\\VEN_8086&DEV_2725&SUBSYS_1"}},
	{ID: "u-usbdev", Title: "Logitech - HIDClass - 9.40.86.0", Maker: "Logitech", Class: "HIDClass", Date: "2026-06-30", SizeMB: 1.2, HWIDs: []string{"USB\\VID_046D&PID_C52B"}},
	{ID: "u-unk", Title: "Wacom Technology - Tablet - 6.4.8", Maker: "Wacom", Class: "HIDClass", Date: "2026-07-07", SizeMB: 44, HWIDs: []string{"USB\\VID_056A&PID_0374"}},
}

func (d *demoBackend) devices() []Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	dev := func(id, name, class, maker, ver, date, prov string, code int, hw string) Device {
		return Device{ID: id, Name: name, Class: class, Maker: maker, Version: ver, Date: date, Provider: prov, Code: code, HWIDs: []string{hw}}
	}
	gpu := dev("PCI\\VEN_10DE&DEV_2684\\1", "NVIDIA GeForce RTX 4090", "Display", "NVIDIA", "31.0.15.3623", "2025-04-10", "NVIDIA", 0, "PCI\\VEN_10DE&DEV_2684&SUBSYS_1")
	if d.installed["u-gpu"] {
		gpu.Version, gpu.Date = "31.0.15.5222", "2026-10-02"
	}
	aud := dev("HDAUDIO\\FUNC_01\\1", "Realtek High Definition Audio", "MEDIA", "Realtek", "6.0.9235.1", "2024-05-01", "Realtek", 0, "HDAUDIO\\FUNC_01&VEN_10EC&DEV_0897")
	if d.installed["u-audio"] {
		aud.Version, aud.Date = "6.0.9650.1", "2026-08-19"
	}
	wifi := dev("PCI\\VEN_8086&DEV_2725\\1", "Intel(R) Wi-Fi 6E AX210 160MHz", "Net", "Intel", "22.200.0.5", "2024-11-02", "Intel", 0, "PCI\\VEN_8086&DEV_2725&SUBSYS_1")
	if d.installed["u-wifi"] {
		wifi.Version, wifi.Date = "23.60.0.7", "2026-09-11"
	}
	rcv := dev("USB\\VID_046D&PID_C52B\\1", "Logitech USB Receiver", "HIDClass", "Logitech", "9.20.1.0", "2023-03-03", "Logitech", 0, "USB\\VID_046D&PID_C52B")
	if d.installed["u-usbdev"] {
		rcv.Version, rcv.Date = "9.40.86.0", "2026-06-30"
	}
	tab := dev("USB\\VID_056A&PID_0374\\1", "", "", "Wacom", "", "", "", 28, "USB\\VID_056A&PID_0374")
	if d.installed["u-unk"] {
		tab = dev("USB\\VID_056A&PID_0374\\1", "Wacom Intuos Pro", "HIDClass", "Wacom", "6.4.8", "2026-07-07", "Wacom", 0, "USB\\VID_056A&PID_0374")
	}
	const ms = "10.0.26100.1"
	return []Device{
		gpu, aud, wifi, rcv, tab,
		dev("USB\\VID_0951&PID_1666\\1", "USB Mass Storage Device (Kingston)", "USB", "Kingston", ms, "2025-01-01", "Microsoft", 0, "USB\\VID_0951&PID_1666"),
		dev("USB\\VID_046D&PID_085E\\1", "Logi BRIO Webcam", "Camera", "Logitech", ms, "2025-01-01", "Microsoft", 0, "USB\\VID_046D&PID_085E"),
		dev("DISPLAY\\DEL4120\\1", "Dell U2723QE (Generic PnP Monitor)", "Monitor", "Dell", ms, "2025-01-01", "Microsoft", 0, "MONITOR\\DEL4120"),
		dev("BTH\\MS_BTHPAN\\1", "Bluetooth Device (Personal Area Network)", "Bluetooth", "Microsoft", ms, "2025-01-01", "Microsoft", 0, "BTH\\MS_BTHPAN"),
		dev("HID\\VID_046D&PID_C52B&MI_00\\1", "HID Keyboard Device", "Keyboard", "Microsoft", ms, "2025-01-01", "Microsoft", 0, "HID\\VID_046D&PID_C52B&MI_00"),
		dev("USB\\ROOT_HUB30\\1", "USB Root Hub (USB 3.0)", "USB", "Microsoft", ms, "2025-01-01", "Microsoft", 0, "USB\\ROOT_HUB30"),
		dev("ACPI\\GENUINEINTEL\\1", "Intel(R) Core(TM) i9-13900K", "Processor", "Intel", ms, "2025-01-01", "Microsoft", 0, "ACPI\\GENUINEINTEL_-_INTEL64_FAMILY_6"),
		dev("SWD\\MMDEVAPI\\1", "Speakers (Realtek)", "AudioEndpoint", "Microsoft", "", "", "", 0, "SWD\\MMDEVAPI"),
	}
}

func (d *demoBackend) Scan(ctx context.Context) (scanResult, error) {
	time.Sleep(d.delay)
	return scanResult{Devices: d.devices()}, nil
}

func (d *demoBackend) Search(ctx context.Context) ([]Update, error) {
	time.Sleep(d.delay * 2)
	var out []Update
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, u := range demoUpdates {
		if !d.installed[u.ID] {
			out = append(out, u)
		}
	}
	return out, nil
}

func (d *demoBackend) Install(ctx context.Context, ups []Update, emit func(Event)) error {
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
			emit(Event{ID: u.ID, Stage: "failed", Message: "Windows could not install this driver (0x800f0247)."})
			continue
		}
		d.mu.Lock()
		d.installed[u.ID] = true
		d.mu.Unlock()
		emit(Event{ID: u.ID, Stage: "done", Reboot: u.ID == "u-gpu" || u.ID == "u-audio"})
	}
	return nil
}

func (d *demoBackend) Rescan(ctx context.Context) error { return nil }
func (d *demoBackend) RestorePoint(ctx context.Context) (string, error) {
	time.Sleep(d.delay / 2)
	return "Updatie: before driver updates (demo)", nil
}

func (d *demoBackend) Reboot(ctx context.Context, delay int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rebooting = true // the demo never restarts anything
	return nil
}

func (d *demoBackend) CancelReboot(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.rebooting {
		return errors.New("no restart is scheduled")
	}
	d.rebooting = false
	return nil
}
