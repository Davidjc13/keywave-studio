//go:build linux

package w669

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type linuxW669HID struct {
	fd int
}

func (h *linuxW669HID) WriteReport(pkt [ReportLen]byte) error {
	_, err := syscall.Write(h.fd, pkt[:])
	return err
}

func (h *linuxW669HID) ReadReport(timeoutMs int) ([ReportLen]byte, bool, error) {
	var out [ReportLen]byte
	deadline := time.Now().Add(time.Duration(max(0, timeoutMs)) * time.Millisecond)
	for {
		n, err := syscall.Read(h.fd, out[:])
		if n > 0 {
			return out, true, nil
		}
		if err != nil && !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EWOULDBLOCK) {
			return out, false, err
		}
		if timeoutMs <= 0 || time.Now().After(deadline) {
			return out, false, nil
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (h *linuxW669HID) Drain() {
	var tmp [ReportLen]byte
	for i := 0; i < 32; i++ {
		n, err := syscall.Read(h.fd, tmp[:])
		if n <= 0 || err != nil {
			return
		}
	}
}

func (h *linuxW669HID) Close() error {
	if h.fd >= 0 {
		fd := h.fd
		h.fd = -1
		return syscall.Close(fd)
	}
	return nil
}

func openPlatformW669() (hidDevice, bool, string, string) {
	entries, err := os.ReadDir("/sys/class/hidraw")
	if err != nil {
		return nil, false, "", ""
	}

	for _, e := range entries {
		node := e.Name()
		devDir := filepath.Join("/sys/class/hidraw", node, "device")
		ueventBytes, err := os.ReadFile(filepath.Join(devDir, "uevent"))
		if err != nil {
			continue
		}

		var hidID, hidName string
		for _, line := range strings.Split(string(ueventBytes), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "HID_ID=") {
				hidID = strings.TrimPrefix(line, "HID_ID=")
			} else if strings.HasPrefix(line, "HID_NAME=") {
				hidName = strings.TrimPrefix(line, "HID_NAME=")
			}
		}

		// HID_ID format: 0003:00002E3C:0000C365
		parts := strings.Split(hidID, ":")
		if len(parts) != 3 || !strings.EqualFold(parts[1], "00002E3C") || !IsSupportedPID(parts[2]) {
			continue
		}

		// Target the vendor configuration collection (Usage Page 0xFF1B, Usage 0x91, Report ID 0x01)
		rdesc, err := os.ReadFile(filepath.Join(devDir, "report_descriptor"))
		if err != nil || !bytes.Contains(rdesc, []byte{0x06, 0x1B, 0xFF}) || !bytes.Contains(rdesc, []byte{0x09, 0x91}) {
			continue
		}

		devPath := filepath.Join("/dev", node)
		fd, openErr := syscall.Open(devPath, syscall.O_RDWR|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if openErr != nil {
			if errors.Is(openErr, syscall.EACCES) || errors.Is(openErr, syscall.EPERM) {
				hint := "sudo install -Dm644 packaging/linux/udev/60-keywave-mouse.rules /etc/udev/rules.d/60-keywave-mouse.rules && sudo udevadm control --reload-rules && sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=usb"
				return nil, true, hidName, hint
			}
			return nil, true, hidName, openErr.Error()
		}
		return &linuxW669HID{fd: fd}, true, hidName, ""
	}

	return nil, false, "", ""
}
