//go:build linux

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func NotifyModeToast(title, body string) {
	_ = exec.Command("notify-send", "-a", "KeyWave Studio", "-i", "input-keyboard", title, body).Run()
}

func StartServices(exe, orgbAddr, listenAddr string) {
	_ = exec.Command("systemctl", "--user", "start", "openrgb.service").Run()
	if err := exec.Command("systemctl", "--user", "start", "keywave-studio.service").Run(); err != nil {
		cmd := exec.Command(exe, "--daemon", "--openrgb", orgbAddr, "--listen", listenAddr)
		_ = cmd.Start()
	}
}

// ReadHIDFingerprint builds a lightweight snapshot of connected Linux hidraw & USB devices.
// Symlink targets in /sys/class/hidraw carry a monotonic kernel HID instance suffix (e.g. 0003:046D:C33C.0008),
// and /sys/bus/usb/devices/*/devnum increments on every USB plug event, so fast unplug+replug onto the same
// hidraw node is reliably detected with zero elevated permissions.
func ReadHIDFingerprint() (string, int) {
	var b strings.Builder
	count := 0

	if entries, err := os.ReadDir("/sys/class/hidraw"); err == nil {
		for _, e := range entries {
			name := e.Name()
			link, _ := os.Readlink(filepath.Join("/sys/class/hidraw", name))
			b.WriteString("H:")
			b.WriteString(name)
			b.WriteByte('=')
			b.WriteString(link)
			b.WriteByte('\n')
			count++
		}
	}

	if usbEntries, err := os.ReadDir("/sys/bus/usb/devices"); err == nil {
		for _, e := range usbEntries {
			name := e.Name()
			if strings.Contains(name, ":") || strings.HasPrefix(name, "usb") {
				continue
			}
			if raw, err := os.ReadFile(filepath.Join("/sys/bus/usb/devices", name, "devnum")); err == nil {
				b.WriteString("U:")
				b.WriteString(name)
				b.WriteByte('=')
				b.WriteString(strings.TrimSpace(string(raw)))
				b.WriteByte('\n')
				count++
			}
		}
	}

	return b.String(), count
}

func RescanOpenRGB() bool {
	if exec.Command("systemctl", "--user", "is-active", "--quiet", "openrgb.service").Run() != nil {
		return false
	}
	return exec.Command("systemctl", "--user", "restart", "openrgb.service").Run() == nil
}

// OpenRGBHasStaleHID checks whether a running local openrgb process holds any open file descriptor
// to an unplugged "/dev/hidrawN (deleted)" device node (e.g. if a keyboard was replugged before
// keywave-studio started, or if OpenRGB has not rescanned yet).
func OpenRGBHasStaleHID() bool {
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	for _, p := range procs {
		name := p.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", name, "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "openrgb" {
			continue
		}
		fdDir := filepath.Join("/proc", name, "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err == nil && strings.Contains(target, "/dev/hidraw") && strings.Contains(target, "(deleted)") {
				return true
			}
		}
	}
	return false
}
