//go:build linux

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func streamDesktopAudio(stopCh <-chan struct{}, onChunk func(mono []float64, sampleRate int)) {
	bytesPerChunk := ChunkFrames * Channels * 4
	rawBuf := make([]byte, bytesPerChunk)
	monoBuf := make([]float64, ChunkFrames)

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		curSink := defaultPulseSink()
		monitor := "@DEFAULT_MONITOR@"
		if curSink != "" {
			monitor = curSink + ".monitor"
		}

		cmd := exec.Command(
			"parecord",
			"--device="+monitor,
			"--raw",
			"--format=float32le",
			"--rate=48000",
			"--channels=2",
			"--latency-msec=30",
		)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if err := cmd.Start(); err != nil {
			time.Sleep(time.Second)
			continue
		}

		sinkCheck := 0
		for {
			if _, err := io.ReadFull(stdout, rawBuf); err != nil {
				break
			}
			sinkCheck++
			if sinkCheck >= TargetFPS*3 {
				sinkCheck = 0
				if ns := defaultPulseSink(); ns != "" && ns != curSink {
					break
				}
			}
			for i := 0; i < ChunkFrames; i++ {
				off := i * 8
				l := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off : off+4]))
				r := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off+4 : off+8]))
				m := 0.5 * float64(l+r)
				if math.IsNaN(m) || math.IsInf(m, 0) {
					m = 0
				}
				monoBuf[i] = m
			}
			onChunk(monoBuf, SampleRate)
		}

		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		time.Sleep(250 * time.Millisecond)
	}
}

func defaultPulseSink() string {
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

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
	return clampF(((memTotal-memAvail)/memTotal)*100.0, 0, 100)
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

func pollSystemTelemetry(st *platformTelemetryState) TelemetrySnapshot {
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
		cpuPct = clampF((1.0-float64(idle-st.prevIdle)/float64(total-st.prevTotal))*100.0, 0, 100)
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

	return TelemetrySnapshot{
		CPUPct:  cpuPct,
		RAMPct:  ramPct,
		GPUTemp: st.gpuTemp,
		GPUPct:  st.gpuPct,
		GPUKind: st.gpuKind,
	}
}

func captureScreenGrid(rows, cols int) ([][]RGB, bool) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("grim"); err == nil {
			var out bytes.Buffer
			cmd := exec.Command("grim", "-s", "0.04", "-t", "ppm", "-")
			cmd.Stdout = &out
			if err := cmd.Run(); err == nil {
				return parsePPMGrid(out.Bytes(), rows, cols)
			}
		}
	}
	if disp := os.Getenv("DISPLAY"); disp != "" {
		if _, err := exec.LookPath("ffmpeg"); err == nil {
			var out bytes.Buffer
			cmd := exec.Command(
				"ffmpeg", "-loglevel", "quiet",
				"-f", "x11grab", "-frames:v", "1", "-i", disp,
				"-vf", "scale=64:36", "-f", "image2pipe", "-vcodec", "ppm", "-",
			)
			cmd.Stdout = &out
			if err := cmd.Run(); err == nil {
				return parsePPMGrid(out.Bytes(), rows, cols)
			}
		}
	}
	return nil, false
}

func notifyModeToast(title, body string) {
	_ = exec.Command("notify-send", "-a", "KeyWave Studio", "-i", "input-keyboard", title, body).Run()
}

func startPlatformServices(exe, orgbAddr, listenAddr string) {
	_ = exec.Command("systemctl", "--user", "start", "openrgb.service").Run()
	if err := exec.Command("systemctl", "--user", "start", "keywave-studio.service").Run(); err != nil {
		cmd := exec.Command(exe, "--daemon", "--openrgb", orgbAddr, "--listen", listenAddr)
		_ = cmd.Start()
	}
}

// readHIDFingerprint builds a lightweight snapshot of connected Linux hidraw & USB devices.
// Symlink targets in /sys/class/hidraw carry a monotonic kernel HID instance suffix (e.g. 0003:046D:C33C.0008),
// and /sys/bus/usb/devices/*/devnum increments on every USB plug event, so fast unplug+replug onto the same
// hidraw node is reliably detected with zero elevated permissions.
func readHIDFingerprint() (string, int) {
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

func rescanPlatformOpenRGB() bool {
	if exec.Command("systemctl", "--user", "is-active", "--quiet", "openrgb.service").Run() != nil {
		return false
	}
	return exec.Command("systemctl", "--user", "restart", "openrgb.service").Run() == nil
}

// openRGBHasStaleHID checks whether a running local openrgb process holds any open file descriptor
// to an unplugged "/dev/hidrawN (deleted)" device node (e.g. if a keyboard was replugged before
// keywave-studio started, or if OpenRGB has not rescanned yet).
func openRGBHasStaleHID() bool {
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
