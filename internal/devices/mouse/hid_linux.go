//go:build linux

package mouse

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const linuxHIDIOCSFeature16 = 0xC0104806 // _IOC(_IOC_WRITE|_IOC_READ, 'H', 0x06, 16)

type linuxHoltekHID struct {
	f *os.File
}

func (h *linuxHoltekHID) SendFeature16(pkt [16]byte) error {
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL,
		h.f.Fd(),
		uintptr(linuxHIDIOCSFeature16),
		uintptr(unsafe.Pointer(&pkt[0])),
	)
	runtime.KeepAlive(&pkt)
	if errno != 0 {
		return errno
	}
	return nil
}

func (h *linuxHoltekHID) Close() error {
	if h.f != nil {
		return h.f.Close()
	}
	return nil
}

func isSupportedHoltekMousePID(pidHex string) bool {
	switch strings.ToUpper(pidHex) {
	case "0000FC61", "FC61":
		return true
	}
	return false
}

func openPlatformHoltekMouse() (hidDevice, bool, string, string) {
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

		// HID_ID format: 0003:000004D9:0000FC61
		parts := strings.Split(hidID, ":")
		if len(parts) != 3 || !strings.EqualFold(parts[1], "000004D9") || !isSupportedHoltekMousePID(parts[2]) {
			continue
		}

		// Only target the vendor configuration interface (Usage Page 0xFFA0 with Feature Report ID 0x02)
		rdesc, err := os.ReadFile(filepath.Join(devDir, "report_descriptor"))
		if err != nil || !bytes.Contains(rdesc, []byte{0x06, 0xA0, 0xFF}) || !bytes.Contains(rdesc, []byte{0x85, 0x02}) {
			continue
		}

		shortPID := strings.ToLower(strings.TrimLeft(parts[2], "0"))
		if shortPID == "" {
			shortPID = "fc61"
		}
		if hidName == "" {
			hidName = "Holtek RGB Gaming Mouse"
		}
		friendlyName := fmt.Sprintf("%s (04d9:%s)", hidName, shortPID)

		devPath := filepath.Join("/dev", node)
		f, openErr := os.OpenFile(devPath, os.O_RDWR, 0)
		if openErr != nil {
			if errors.Is(openErr, os.ErrPermission) {
				hint := "sudo install -Dm644 packaging/linux/udev/60-keywave-mouse.rules /etc/udev/rules.d/60-keywave-mouse.rules && sudo udevadm control --reload-rules && sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=usb"
				return nil, true, friendlyName, hint
			}
			return nil, true, friendlyName, openErr.Error()
		}
		return &linuxHoltekHID{f: f}, true, friendlyName, ""
	}

	return nil, false, "", ""
}
