//go:build linux

package telemetry

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

type platformTelemetryState struct {
	prevIdle     uint64
	prevTotal    uint64
	hasNvidiaSmi bool
	inited       bool
	tick         int
	gpuTemp      float64
	gpuPct       float64
	gpuKind      string
}

func readCPUIdleTotal() (uint64, uint64) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0
	}
	line, _, _ := strings.Cut(string(data), "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	var total, idle uint64
	for i, f := range fields[1:] {
		v, _ := strconv.ParseUint(f, 10, 64)
		total += v
		if i == 3 || i == 4 {
			idle += v
		}
	}
	return idle, total
}

func readRAMPct() float64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer f.Close()
	var memTotal, memAvail float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				memTotal, _ = strconv.ParseFloat(fields[1], 64)
			}
		} else if strings.HasPrefix(line, "MemAvailable:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				memAvail, _ = strconv.ParseFloat(fields[1], 64)
			}
		}
	}
	if memTotal <= 0 {
		return 0
	}
	return colorutil.ClampF(((memTotal-memAvail)/memTotal)*100.0, 0, 100)
}

func readSysfsGPU() (temp float64, load float64, kind string, ok bool) {
	cards, _ := filepath.Glob("/sys/class/drm/card[0-9]/device")
	for _, dev := range cards {
		var tVal, lVal float64
		hasT := false
		hwmons, _ := filepath.Glob(filepath.Join(dev, "hwmon/hwmon*/temp1_input"))
		for _, tf := range hwmons {
			if b, err := os.ReadFile(tf); err == nil {
				if milli, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && milli > 0 {
					tVal = milli / 1000.0
					hasT = true
					break
				}
			}
		}
		if b, err := os.ReadFile(filepath.Join(dev, "gpu_busy_percent")); err == nil {
			if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil {
				lVal = v
			}
		}
		if hasT {
			return tVal, lVal, "GPU", true
		}
	}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	for _, zf := range zones {
		if b, err := os.ReadFile(zf); err == nil {
			if milli, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && milli >= 20000 {
				return milli / 1000.0, 0, "TEMP", true
			}
		}
	}
	return 40, 0, "GPU", false
}

func pollSystemTelemetry(st *platformTelemetryState) Snapshot {
	if !st.inited {
		st.prevIdle, st.prevTotal = readCPUIdleTotal()
		_, err := exec.LookPath("nvidia-smi")
		st.hasNvidiaSmi = err == nil
		st.gpuTemp = 40
		st.gpuKind = "GPU"
		st.inited = true
	}

	idle, total := readCPUIdleTotal()
	cpuPct := 0.0
	if total > st.prevTotal {
		cpuPct = colorutil.ClampF((1.0-float64(idle-st.prevIdle)/float64(total-st.prevTotal))*100.0, 0, 100)
	}
	st.prevIdle, st.prevTotal = idle, total
	ramPct := readRAMPct()

	if st.tick%2 == 0 {
		gotNV := false
		if st.hasNvidiaSmi {
			out, err := exec.Command("nvidia-smi", "--query-gpu=temperature.gpu,utilization.gpu", "--format=csv,noheader,nounits").Output()
			if err == nil {
				firstLine, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
				parts := strings.Split(firstLine, ",")
				if len(parts) >= 2 {
					if v, e := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); e == nil {
						st.gpuTemp = v
						gotNV = true
					}
					if v, e := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); e == nil {
						st.gpuPct = v
					}
					st.gpuKind = "GPU"
				}
			}
		}
		if !gotNV {
			if t, l, k, ok := readSysfsGPU(); ok {
				st.gpuTemp = t
				if k == "TEMP" {
					st.gpuPct = cpuPct
				} else {
					st.gpuPct = l
				}
				st.gpuKind = k
			}
		}
	}
	st.tick++

	return Snapshot{
		CPUPct:  cpuPct,
		RAMPct:  ramPct,
		GPUTemp: st.gpuTemp,
		GPUPct:  st.gpuPct,
		GPUKind: st.gpuKind,
	}
}
