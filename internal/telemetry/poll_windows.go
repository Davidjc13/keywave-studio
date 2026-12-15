//go:build windows

package telemetry

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

var (
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemTimes     = modKernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatus = modKernel32.NewProc("GlobalMemoryStatusEx")
)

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

func pollSystemTelemetry(st *platformTelemetryState) Snapshot {
	if !st.inited {
		st.prevIdle, st.prevTotal = readWinCPUTimes()
		st.gpuTemp = 42
		st.inited = true
	}

	idle, total := readWinCPUTimes()
	cpuPct := 0.0
	if total > st.prevTotal {
		cpuPct = colorutil.ClampF((1.0-float64(idle-st.prevIdle)/float64(total-st.prevTotal))*100.0, 0, 100)
	}
	st.prevIdle, st.prevTotal = idle, total

	var mem winMemoryStatusEx
	mem.Length = uint32(unsafe.Sizeof(mem))
	ramPct := 0.0
	if r1, _, _ := procGlobalMemoryStatus.Call(uintptr(unsafe.Pointer(&mem))); r1 != 0 {
		ramPct = colorutil.ClampF(float64(mem.MemoryLoad), 0, 100)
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

	return Snapshot{
		CPUPct:  cpuPct,
		RAMPct:  ramPct,
		GPUTemp: st.gpuTemp,
		GPUPct:  st.gpuPct,
		GPUKind: "GPU",
	}
}
