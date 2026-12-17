//go:build windows

package platform

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modUser32                = syscall.NewLazyDLL("user32.dll")
	procGetRawInputDeviceList = modUser32.NewProc("GetRawInputDeviceList")
)

func NotifyModeToast(_, _ string) {
	// Silent on Windows hotkey cycle to avoid spawning PowerShell overhead
}

func findWindowsOpenRGB() string {
	if p, err := exec.LookPath("OpenRGB.exe"); err == nil {
		return p
	}
	localProgs := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")
	candidates := []string{
		filepath.Join(localProgs, "OpenRGB", "OpenRGB.exe"),
		filepath.Join(localProgs, "OpenRGB", "OpenRGB Windows 64-bit", "OpenRGB.exe"),
		filepath.Join(localProgs, "KeyWaveStudio", "OpenRGB", "OpenRGB.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "OpenRGB", "OpenRGB.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "OpenRGB", "OpenRGB.exe"),
		`C:\OpenRGB\OpenRGB.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func StartServices(exe, orgbAddr, listenAddr string) {
	// Auto-start OpenRGB SDK server in background if port 6742 isn't listening yet
	if conn, err := net.DialTimeout("tcp", orgbAddr, 250*time.Millisecond); err == nil {
		_ = conn.Close()
	} else if orgbExe := findWindowsOpenRGB(); orgbExe != "" {
		cmd := exec.Command(orgbExe, "--server", "--startminimized")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Start()
	}

	// Start KeyWave Studio background daemon hidden (no console box)
	cmd := exec.Command(exe, "--daemon", "--openrgb", orgbAddr, "--listen", listenAddr)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
}

type winRawInputDeviceList struct {
	Device uintptr
	Type   uint32
}

// ReadHIDFingerprint enumerates active Win32 Raw Input devices (keyboards, mice, and custom HID controllers).
// Windows assigns a fresh kernel HANDLE whenever a USB keyboard or HID controller is unplugged and re-plugged.
func ReadHIDFingerprint() (string, int) {
	var num uint32
	cbSize := uintptr(unsafe.Sizeof(winRawInputDeviceList{}))
	r1, _, _ := procGetRawInputDeviceList.Call(0, uintptr(unsafe.Pointer(&num)), cbSize)
	if int32(r1) < 0 || num == 0 {
		return "", 0
	}
	list := make([]winRawInputDeviceList, num+8)
	n := uint32(len(list))
	r2, _, _ := procGetRawInputDeviceList.Call(
		uintptr(unsafe.Pointer(&list[0])),
		uintptr(unsafe.Pointer(&n)),
		cbSize,
	)
	if int32(r2) <= 0 {
		return "", 0
	}
	count := int(r2)
	if count > len(list) {
		count = len(list)
	}
	list = list[:count]
	slices.SortFunc(list, func(a, b winRawInputDeviceList) int {
		if a.Type != b.Type {
			return int(a.Type) - int(b.Type)
		}
		if a.Device < b.Device {
			return -1
		}
		if a.Device > b.Device {
			return 1
		}
		return 0
	})

	var b strings.Builder
	for _, item := range list {
		b.WriteString("R:")
		b.WriteString(strconv.FormatUint(uint64(item.Type), 10))
		b.WriteByte(':')
		b.WriteString(strconv.FormatUint(uint64(item.Device), 16))
		b.WriteByte('\n')
	}
	return b.String(), count
}

func RescanOpenRGB() bool {
	return false
}

func OpenRGBHasStaleHID() bool {
	return false
}
