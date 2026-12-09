//go:build !windows

package updatie

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// sysfsBackend lists hardware on Linux (USB and PCI devices and whether a
// driver is bound). It can't download drivers: that part is Windows-only.
type sysfsBackend struct{}

func (sysfsBackend) Name() string     { return "linux" }
func (sysfsBackend) Admin() bool      { return os.Geteuid() == 0 }
func (sysfsBackend) CanInstall() bool { return false }

func rd(p string) string {
	b, _ := os.ReadFile(p)
	return strings.TrimSpace(string(b))
}

func (sysfsBackend) Scan(ctx context.Context) (scanResult, error) {
	var out []Device
	usb, _ := filepath.Glob("/sys/bus/usb/devices/*")
	for _, p := range usb {
		vid := rd(filepath.Join(p, "idVendor"))
		if vid == "" {
			continue // an interface, not a device
		}
		pid := rd(filepath.Join(p, "idProduct"))
		name := rd(filepath.Join(p, "product"))
		if name == "" {
			name = "USB device " + vid + ":" + pid
		}
		drv := ""
		ifs, _ := filepath.Glob(p + ":*")
		for _, i := range ifs {
			if l, err := os.Readlink(filepath.Join(i, "driver")); err == nil {
				drv = filepath.Base(l)
				break
			}
		}
		hw := "USB\\VID_" + strings.ToUpper(vid) + "&PID_" + strings.ToUpper(pid)
		d := Device{ID: hw + "\\" + filepath.Base(p), Name: name, Class: "USB",
			Maker: rd(filepath.Join(p, "manufacturer")), Provider: drv, Version: drv, HWIDs: []string{hw}}
		if drv == "" && rd(filepath.Join(p, "bDeviceClass")) != "09" {
			d.Code = 28
		}
		out = append(out, d)
	}
	pci, _ := filepath.Glob("/sys/bus/pci/devices/*")
	for _, p := range pci {
		v := strings.TrimPrefix(rd(filepath.Join(p, "vendor")), "0x")
		dv := strings.TrimPrefix(rd(filepath.Join(p, "device")), "0x")
		cls := rd(filepath.Join(p, "class"))
		cat := "System"
		switch {
		case strings.HasPrefix(cls, "0x03"):
			cat = "Display"
		case strings.HasPrefix(cls, "0x02"):
			cat = "Net"
		case strings.HasPrefix(cls, "0x04"):
			cat = "Media"
		case strings.HasPrefix(cls, "0x01"):
			cat = "SCSIAdapter"
		}
		drv := ""
		if l, err := os.Readlink(filepath.Join(p, "driver")); err == nil {
			drv = filepath.Base(l)
		}
		hw := "PCI\\VEN_" + strings.ToUpper(v) + "&DEV_" + strings.ToUpper(dv)
		d := Device{ID: hw + "\\" + filepath.Base(p), Name: "PCI device " + v + ":" + dv + " (" + filepath.Base(p) + ")",
			Class: cat, Provider: drv, Version: drv, HWIDs: []string{hw}}
		if drv == "" {
			d.Code = 28
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return scanResult{}, errors.New("no hardware information found on this system")
	}
	return scanResult{Devices: out}, nil
}

var errWinOnly = errors.New("Updatie can only download and install drivers on Windows")

func (sysfsBackend) Search(ctx context.Context) ([]Update, error) { return nil, errWinOnly }
func (sysfsBackend) Install(ctx context.Context, u []Update, e func(Event)) error {
	return errWinOnly
}
func (sysfsBackend) Rescan(ctx context.Context) error                 { return nil }
func (sysfsBackend) RestorePoint(ctx context.Context) (string, error) { return "", errWinOnly }
func (sysfsBackend) Reboot(ctx context.Context, d int) error          { return errWinOnly }
func (sysfsBackend) CancelReboot(ctx context.Context) error           { return errWinOnly }
