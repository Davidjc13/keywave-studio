//go:build windows

package main

import (
	"encoding/binary"
	"math"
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
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")

	procCoInitializeEx     = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize     = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance   = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree      = modOle32.NewProc("CoTaskMemFree")
	procGetSystemTimes     = modKernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatus = modKernel32.NewProc("GlobalMemoryStatusEx")

	procGetDC                  = modUser32.NewProc("GetDC")
	procReleaseDC              = modUser32.NewProc("ReleaseDC")
	procGetSystemMetrics       = modUser32.NewProc("GetSystemMetrics")
	procGetRawInputDeviceList  = modUser32.NewProc("GetRawInputDeviceList")
	procCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = modGdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap = modGdi32.NewProc("CreateCompatibleBitmap")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
	procSelectObject           = modGdi32.NewProc("SelectObject")
	procSetStretchBltMode      = modGdi32.NewProc("SetStretchBltMode")
	procStretchBlt             = modGdi32.NewProc("StretchBlt")
	procGetDIBits              = modGdi32.NewProc("GetDIBits")
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidMMDeviceEnumerator = winGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = winGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = winGUID{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = winGUID{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
)

func comVtbl(obj uintptr, idx int) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
}

func comRelease(obj uintptr) {
	if obj != 0 {
		_, _, _ = syscall.SyscallN(comVtbl(obj, 2), obj)
	}
}

// streamDesktopAudio captures live Windows 10/11 desktop audio using native WASAPI Loopback (zero external drivers/tools).
func streamDesktopAudio(stopCh <-chan struct{}, onChunk func(mono []float64, sampleRate int)) {
	_, _, _ = procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED = 0
	defer procCoUninitialize.Call()

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		runWASAPISession(stopCh, onChunk)
		time.Sleep(500 * time.Millisecond)
	}
}

func runWASAPISession(stopCh <-chan struct{}, onChunk func(mono []float64, sampleRate int)) {
	var enumerator uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		23, // CLSCTX_ALL
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if hr != 0 || enumerator == 0 {
		time.Sleep(time.Second)
		return
	}
	defer comRelease(enumerator)

	// IMMDeviceEnumerator::GetDefaultAudioEndpoint(eRender=0, eConsole=0, &device) -> vtbl[4]
	var device uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(enumerator, 4), enumerator, 0, 0, uintptr(unsafe.Pointer(&device)))
	if hr != 0 || device == 0 {
		time.Sleep(time.Second)
		return
	}
	defer comRelease(device)

	// IMMDevice::Activate(IID_IAudioClient, CLSCTX_ALL, NULL, &audioClient) -> vtbl[3]
	var audioClient uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(device, 3), device, uintptr(unsafe.Pointer(&iidIAudioClient)), 23, 0, uintptr(unsafe.Pointer(&audioClient)))
	if hr != 0 || audioClient == 0 {
		return
	}
	defer comRelease(audioClient)

	// IAudioClient::GetMixFormat(&mixFmt) -> vtbl[8]
	var mixFmt uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 8), audioClient, uintptr(unsafe.Pointer(&mixFmt)))
	if hr != 0 || mixFmt == 0 {
		return
	}
	defer procCoTaskMemFree.Call(mixFmt)

	hdrBytes := unsafe.Slice((*byte)(unsafe.Pointer(mixFmt)), 40)
	formatTag := binary.LittleEndian.Uint16(hdrBytes[0:2])
	channels := int(binary.LittleEndian.Uint16(hdrBytes[2:4]))
	sampleRate := int(binary.LittleEndian.Uint32(hdrBytes[4:8]))
	blockAlign := int(binary.LittleEndian.Uint16(hdrBytes[12:14]))
	bitsPerSample := int(binary.LittleEndian.Uint16(hdrBytes[14:16]))
	isFloat := formatTag == 3 || (formatTag == 0xFFFE && bitsPerSample == 32 && binary.LittleEndian.Uint32(hdrBytes[24:28]) == 3)

	if channels < 1 || sampleRate < 8000 || blockAlign < 2 {
		return
	}

	// IAudioClient::Initialize(SHARED=0, LOOPBACK=0x00020000, 50ms=500000, 0, mixFmt, NULL) -> vtbl[3]
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 3), audioClient, 0, 0x00020000, 500000, 0, mixFmt, 0)
	if hr != 0 {
		return
	}

	// IAudioClient::GetService(IID_IAudioCaptureClient, &captureClient) -> vtbl[14]
	var captureClient uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 14), audioClient, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&captureClient)))
	if hr != 0 || captureClient == 0 {
		return
	}
	defer comRelease(captureClient)

	// IAudioClient::Start() -> vtbl[10]
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 10), audioClient)
	if hr != 0 {
		return
	}
	defer syscall.SyscallN(comVtbl(audioClient, 11), audioClient) // Stop()

	targetChunk := max(256, sampleRate/TargetFPS)
	acc := make([]float64, 0, targetChunk*2)
	silenceChunk := make([]float64, targetChunk)

	ticker := time.NewTicker(time.Second / TargetFPS)
	defer ticker.Stop()

	recheckTicks := 0
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
		}

		// Periodically reconnect every ~15s while silent in case default audio device changed in Windows
		recheckTicks++

		gotPackets := false
		for {
			var pktFrames uint32
			hr, _, _ = syscall.SyscallN(comVtbl(captureClient, 5), captureClient, uintptr(unsafe.Pointer(&pktFrames)))
			if hr != 0 {
				return
			}
			if pktFrames == 0 {
				break
			}
			gotPackets = true

			var dataPtr uintptr
			var numFrames uint32
			var flags uint32
			var devPos, qpcPos uint64
			hr, _, _ = syscall.SyscallN(
				comVtbl(captureClient, 3),
				captureClient,
				uintptr(unsafe.Pointer(&dataPtr)),
				uintptr(unsafe.Pointer(&numFrames)),
				uintptr(unsafe.Pointer(&flags)),
				uintptr(unsafe.Pointer(&devPos)),
				uintptr(unsafe.Pointer(&qpcPos)),
			)
			if hr != 0 {
				return
			}

			nF := int(numFrames)
			if flags&0x2 != 0 || dataPtr == 0 { // AUDCLNT_BUFFERFLAGS_SILENT
				for i := 0; i < nF; i++ {
					acc = append(acc, 0)
				}
			} else {
				buf := unsafe.Slice((*byte)(unsafe.Pointer(dataPtr)), nF*blockAlign)
				for i := 0; i < nF; i++ {
					frameOff := i * blockAlign
					var m float64
					if isFloat {
						l := math.Float32frombits(binary.LittleEndian.Uint32(buf[frameOff : frameOff+4]))
						r := l
						if channels >= 2 {
							r = math.Float32frombits(binary.LittleEndian.Uint32(buf[frameOff+4 : frameOff+8]))
						}
						m = 0.5 * float64(l+r)
					} else if bitsPerSample == 16 {
						l := int16(binary.LittleEndian.Uint16(buf[frameOff : frameOff+2]))
						r := l
						if channels >= 2 {
							r = int16(binary.LittleEndian.Uint16(buf[frameOff+2 : frameOff+4]))
						}
						m = (float64(l) + float64(r)) / 65536.0
					}
					if math.IsNaN(m) || math.IsInf(m, 0) {
						m = 0
					}
					acc = append(acc, m)
				}
			}

			_, _, _ = syscall.SyscallN(comVtbl(captureClient, 4), captureClient, uintptr(numFrames))
		}

		// When Windows audio engine pauses clock during complete silence, feed zero chunk so idle standby triggers
		if !gotPackets && len(acc) == 0 {
			if recheckTicks >= TargetFPS*12 {
				return
			}
			onChunk(silenceChunk, sampleRate)
			continue
		}

		for len(acc) >= targetChunk {
			onChunk(acc[:targetChunk], sampleRate)
			acc = acc[targetChunk:]
		}
	}
}

type platformTelemetryState struct {
	prevIdle  uint64
	prevTotal uint64
	inited    bool
	tick      int
	gpuTemp   float64
	gpuPct    float64
}

type winMemoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func readWinCPUTimes() (uint64, uint64) {
	var idle, kernel, user uint64
	r1, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r1 == 0 {
		return 0, 0
	}
	return idle, kernel + user
}

func pollSystemTelemetry(st *platformTelemetryState) TelemetrySnapshot {
	if !st.inited {
		st.prevIdle, st.prevTotal = readWinCPUTimes()
		st.gpuTemp = 42
		st.inited = true
	}

	idle, total := readWinCPUTimes()
	cpuPct := 0.0
	if total > st.prevTotal {
		cpuPct = clampF((1.0-float64(idle-st.prevIdle)/float64(total-st.prevTotal))*100.0, 0, 100)
	}
	st.prevIdle, st.prevTotal = idle, total

	var mem winMemoryStatusEx
	mem.Length = uint32(unsafe.Sizeof(mem))
	ramPct := 0.0
	if r1, _, _ := procGlobalMemoryStatus.Call(uintptr(unsafe.Pointer(&mem))); r1 != 0 {
		ramPct = clampF(float64(mem.MemoryLoad), 0, 100)
	}

	if st.tick%2 == 0 {
		cmd := exec.Command("nvidia-smi", "--query-gpu=temperature.gpu,utilization.gpu", "--format=csv,noheader,nounits")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if out, err := cmd.Output(); err == nil {
			firstLine, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
			parts := strings.Split(firstLine, ",")
			if len(parts) >= 2 {
				if v, e := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); e == nil {
					st.gpuTemp = v
				}
				if v, e := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); e == nil {
					st.gpuPct = v
				}
			}
		}
	}
	st.tick++

	return TelemetrySnapshot{
		CPUPct:  cpuPct,
		RAMPct:  ramPct,
		GPUTemp: st.gpuTemp,
		GPUPct:  st.gpuPct,
		GPUKind: "GPU",
	}
}

type winBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// captureScreenGrid captures a 64x36 GDI desktop thumbnail in <3ms on Windows 10/11.
func captureScreenGrid(rows, cols int) ([][]RGB, bool) {
	sw, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	sh, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	if sw == 0 || sh == 0 {
		return nil, false
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, false
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, false
	}
	defer procDeleteDC.Call(hdcMem)

	const tw, th = 64, 36
	hbmp, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, tw, th)
	if hbmp == 0 {
		return nil, false
	}
	defer procDeleteObject.Call(hbmp)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hbmp)
	defer procSelectObject.Call(hdcMem, oldObj)

	_, _, _ = procSetStretchBltMode.Call(hdcMem, 3) // COLORONCOLOR
	okBlt, _, _ := procStretchBlt.Call(hdcMem, 0, 0, tw, th, hdcScreen, 0, 0, sw, sh, 0x00CC0020)
	if okBlt == 0 {
		return nil, false
	}

	bmi := winBitmapInfoHeader{
		Size:     uint32(unsafe.Sizeof(winBitmapInfoHeader{})),
		Width:    tw,
		Height:   -th, // top-down DIB
		Planes:   1,
		BitCount: 32,
	}
	pix := make([]byte, tw*th*4)
	lines, _, _ := procGetDIBits.Call(
		hdcMem, hbmp, 0, th,
		uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bmi)),
		0,
	)
	if lines == 0 {
		return nil, false
	}

	res := make([][]RGB, rows)
	for r := 0; r < rows; r++ {
		res[r] = make([]RGB, cols)
		y0 := r * th / rows
		y1 := max(y0+1, (r+1)*th/rows)
		for c := 0; c < cols; c++ {
			x0 := c * tw / cols
			x1 := max(x0+1, (c+1)*tw/cols)
			var sr, sg, sb, cnt int
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					off := (y*tw + x) * 4
					sb += int(pix[off])
					sg += int(pix[off+1])
					sr += int(pix[off+2])
					cnt++
				}
			}
			if cnt > 0 {
				res[r][c] = boostSaturation(RGB{
					R: uint8(sr / cnt),
					G: uint8(sg / cnt),
					B: uint8(sb / cnt),
				}, 1.45)
			}
		}
	}
	return res, true
}

func notifyModeToast(_, _ string) {
	// Silent on Windows hotkey cycle to avoid spawning PowerShell overhead
}

func findWindowsOpenRGB() string {
	if p, err := exec.LookPath("OpenRGB.exe"); err == nil {
		return p
	}
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles"), "OpenRGB", "OpenRGB.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "OpenRGB", "OpenRGB.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "OpenRGB", "OpenRGB.exe"),
		`C:\OpenRGB\OpenRGB.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func startPlatformServices(exe, orgbAddr, listenAddr string) {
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

// readHIDFingerprint enumerates active Win32 Raw Input devices (keyboards, mice, and custom HID controllers).
// Windows assigns a fresh kernel HANDLE whenever a USB keyboard or HID controller is unplugged and re-plugged.
func readHIDFingerprint() (string, int) {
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

func rescanPlatformOpenRGB() bool {
	return false
}

func openRGBHasStaleHID() bool {
	return false
}
