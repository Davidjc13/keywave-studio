package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"math/cmplx"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	SampleRate  = 48000
	Channels    = 2
	TargetFPS   = 30
	ChunkFrames = SampleRate / TargetFPS // 1600 stereo frames
	FFTSize     = 2048
)

type AudioSnapshot struct {
	Bands      []float64
	Peaks      []float64
	BassWave   []float64
	RMS        float64
	BassEnergy float64
	SilentSecs float64
}

type AudioEngine struct {
	mu       sync.Mutex
	cols     int
	snap     AudioSnapshot
	sens     float64
	decaySpd float64
	stopCh   chan struct{}
}

func NewAudioEngine(cols int) *AudioEngine {
	if cols < 1 {
		cols = 21
	}
	ae := &AudioEngine{
		cols:     cols,
		sens:     1.0,
		decaySpd: 1.0,
		stopCh:   make(chan struct{}),
		snap: AudioSnapshot{
			Bands:      make([]float64, cols),
			Peaks:      make([]float64, cols),
			BassWave:   make([]float64, cols),
			SilentSecs: 10.0,
		},
	}
	go ae.loop()
	return ae
}

func (a *AudioEngine) SetColumns(cols int) {
	if cols < 1 {
		cols = 1
	}
	a.mu.Lock()
	if a.cols != cols {
		a.cols = cols
		a.snap.Bands = make([]float64, cols)
		a.snap.Peaks = make([]float64, cols)
		a.snap.BassWave = make([]float64, cols)
	}
	a.mu.Unlock()
}

func (a *AudioEngine) SetParams(sensitivity, decaySpeed float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sens = clampF(sensitivity, 0.2, 3.5)
	a.decaySpd = clampF(decaySpeed, 0.2, 2.5)
}

func (a *AudioEngine) Snapshot() AudioSnapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	return AudioSnapshot{
		Bands:      append([]float64(nil), a.snap.Bands...),
		Peaks:      append([]float64(nil), a.snap.Peaks...),
		BassWave:   append([]float64(nil), a.snap.BassWave...),
		RMS:        a.snap.RMS,
		BassEnergy: a.snap.BassEnergy,
		SilentSecs: a.snap.SilentSecs,
	}
}

func fftInPlace(x []complex128) {
	n := len(x)
	j := 0
	for i := 1; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := -2.0 * math.Pi / float64(length)
		wlen := cmplx.Rect(1.0, ang)
		half := length >> 1
		for i := 0; i < n; i += length {
			w := complex(1.0, 0.0)
			for k := 0; k < half; k++ {
				u := x[i+k]
				v := x[i+k+half] * w
				x[i+k] = u + v
				x[i+k+half] = u - v
				w *= wlen
			}
		}
	}
}

func defaultPulseSink() string {
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func buildBandTables(cols int) (binLo, binHi []int, tilt []float64) {
	minF, maxF := 42.0, 13500.0
	edges := make([]float64, cols+1)
	ratio := math.Pow(maxF/minF, 1.0/float64(max(1, cols)))
	for i := 0; i <= cols; i++ {
		edges[i] = minF * math.Pow(ratio, float64(i))
	}
	binHz := float64(SampleRate) / float64(FFTSize)
	binLo = make([]int, cols)
	binHi = make([]int, cols)
	tilt = make([]float64, cols)
	for c := 0; c < cols; c++ {
		lo := max(1, int(math.Floor(edges[c]/binHz)))
		hi := min(FFTSize/2-1, int(math.Ceil(edges[c+1]/binHz)))
		if hi < lo {
			hi = lo
		}
		binLo[c] = lo
		binHi[c] = hi
		center := 0.5 * (edges[c] + edges[c+1])
		tilt[c] = math.Pow(center/120.0, 0.36)
	}
	return binLo, binHi, tilt
}

func (a *AudioEngine) loop() {
	hann := make([]float64, FFTSize)
	for i := 0; i < FFTSize; i++ {
		hann[i] = 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(FFTSize-1)))
	}

	a.mu.Lock()
	cols := a.cols
	a.mu.Unlock()

	binLo, binHi, tilt := buildBandTables(cols)
	ring := make([]float64, FFTSize)
	fftBuf := make([]complex128, FFTSize)
	rawBands := make([]float64, cols)
	smoothed := make([]float64, cols)
	bars := make([]float64, cols)
	peaks := make([]float64, cols)
	bassWave := make([]float64, cols)
	agcPeak := 0.30
	silentFrames := TargetFPS * 5

	bytesPerChunk := ChunkFrames * Channels * 4
	rawBuf := make([]byte, bytesPerChunk)

	for {
		select {
		case <-a.stopCh:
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

			a.mu.Lock()
			targetCols := a.cols
			sens := a.sens
			decaySpd := a.decaySpd
			a.mu.Unlock()

			if targetCols != cols {
				cols = targetCols
				binLo, binHi, tilt = buildBandTables(cols)
				rawBands = make([]float64, cols)
				smoothed = make([]float64, cols)
				bars = make([]float64, cols)
				peaks = make([]float64, cols)
				bassWave = make([]float64, cols)
			}

			var sumSq float64
			copy(ring[0:FFTSize-ChunkFrames], ring[ChunkFrames:FFTSize])
			base := FFTSize - ChunkFrames
			for i := 0; i < ChunkFrames; i++ {
				off := i * 8
				l := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off : off+4]))
				r := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off+4 : off+8]))
				m := 0.5 * float64(l+r)
				if math.IsNaN(m) || math.IsInf(m, 0) {
					m = 0
				}
				ring[base+i] = m
				sumSq += m * m
			}
			rms := math.Sqrt(sumSq / float64(ChunkFrames))

			if rms < 0.00022 {
				silentFrames++
			} else {
				silentFrames = 0
			}

			for i := 0; i < FFTSize; i++ {
				fftBuf[i] = complex(ring[i]*hann[i], 0)
			}
			fftInPlace(fftBuf)

			normDiv := float64(FFTSize) * 0.25
			for c := 0; c < cols; c++ {
				mx := 0.0
				for b := binLo[c]; b <= binHi[c]; b++ {
					mag := cmplx.Abs(fftBuf[b]) / normDiv
					if mag > mx {
						mx = mag
					}
				}
				rawBands[c] = mx * tilt[c]
			}

			for c := 0; c < cols; c++ {
				if cols < 3 || c == 0 || c == cols-1 {
					smoothed[c] = rawBands[c]
				} else {
					smoothed[c] = 0.22*rawBands[c-1] + 0.56*rawBands[c] + 0.22*rawBands[c+1]
				}
			}

			frameMax := 0.0
			for c := 0; c < cols; c++ {
				if smoothed[c] > frameMax {
					frameMax = smoothed[c]
				}
			}
			if frameMax > agcPeak {
				agcPeak = 0.72*agcPeak + 0.28*frameMax
			} else {
				agcPeak = math.Max(0.004, 0.986*agcPeak+0.014*frameMax)
			}

			decayKeep := clampF(0.84-0.14*(decaySpd-1.0), 0.50, 0.94)
			for c := 0; c < cols; c++ {
				v := clampF((smoothed[c]/(agcPeak*1.08+1e-6))*sens, 0.0, 1.0)
				if silentFrames > 4 {
					v = 0
				} else {
					v = math.Pow(v, 0.82)
				}
				if v > bars[c] {
					bars[c] = 0.28*bars[c] + 0.72*v
				} else {
					bars[c] = bars[c]*decayKeep + v*(1.0-decayKeep)
				}
				peaks[c] = math.Max(peaks[c]*(0.955-0.02*decaySpd)-0.010*decaySpd, bars[c])
			}

			bassE := 0.0
			nBass := min(3, cols)
			for i := 0; i < nBass; i++ {
				bassE += bars[i]
			}
			bassE /= float64(max(1, nBass))

			for c := cols - 1; c >= 1; c-- {
				bassWave[c] = bassWave[c-1] * 0.86
			}
			if bassE > 0.48 {
				bassWave[0] = bassE
			} else {
				bassWave[0] = bassE * 0.25
			}

			a.mu.Lock()
			if len(a.snap.Bands) != cols {
				a.snap.Bands = make([]float64, cols)
				a.snap.Peaks = make([]float64, cols)
				a.snap.BassWave = make([]float64, cols)
			}
			copy(a.snap.Bands, bars)
			copy(a.snap.Peaks, peaks)
			copy(a.snap.BassWave, bassWave)
			a.snap.RMS = rms
			a.snap.BassEnergy = bassE
			a.snap.SilentSecs = float64(silentFrames) / float64(TargetFPS)
			a.mu.Unlock()
		}

		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		time.Sleep(250 * time.Millisecond)
	}
}

// SystemTelemetry supports NVIDIA (nvidia-smi), AMD Radeon (amdgpu sysfs), and Intel/CPU thermal fallback.
type TelemetrySnapshot struct {
	CPUPct  float64 `json:"cpu_pct"`
	RAMPct  float64 `json:"ram_pct"`
	GPUTemp float64 `json:"gpu_temp"`
	GPUPct  float64 `json:"gpu_pct"`
	GPUKind string  `json:"gpu_kind"`
}

type TelemetryEngine struct {
	mu   sync.Mutex
	snap TelemetrySnapshot
}

func NewTelemetryEngine() *TelemetryEngine {
	te := &TelemetryEngine{}
	go te.loop()
	return te
}

func (t *TelemetryEngine) Snapshot() TelemetrySnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snap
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
	// Fallback to CPU package thermal zone on laptops/mini-PCs without discrete GPU sensors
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

func (t *TelemetryEngine) loop() {
	prevIdle, prevTotal := readCPUIdleTotal()
	hasNvidiaSmi := false
	if _, err := exec.LookPath("nvidia-smi"); err == nil {
		hasNvidiaSmi = true
	}

	tick := 0
	var gpuTemp, gpuPct float64 = 40, 0
	gpuKind := "GPU"

	for {
		time.Sleep(1 * time.Second)
		idle, total := readCPUIdleTotal()
		cpuPct := 0.0
		if total > prevTotal {
			cpuPct = clampF((1.0-float64(idle-prevIdle)/float64(total-prevTotal))*100.0, 0, 100)
		}
		prevIdle, prevTotal = idle, total
		ramPct := readRAMPct()

		if tick%2 == 0 {
			gotNV := false
			if hasNvidiaSmi {
				out, err := exec.Command("nvidia-smi", "--query-gpu=temperature.gpu,utilization.gpu", "--format=csv,noheader,nounits").Output()
				if err == nil {
					firstLine, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
					parts := strings.Split(firstLine, ",")
					if len(parts) >= 2 {
						if v, e := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); e == nil {
							gpuTemp = v
							gotNV = true
						}
						if v, e := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64); e == nil {
							gpuPct = v
						}
						gpuKind = "GPU"
					}
				}
			}
			if !gotNV {
				if st, sl, sk, ok := readSysfsGPU(); ok {
					gpuTemp = st
					if sk == "TEMP" {
						gpuPct = cpuPct
					} else {
						gpuPct = sl
					}
					gpuKind = sk
				}
			}
		}
		tick++

		t.mu.Lock()
		t.snap = TelemetrySnapshot{
			CPUPct:  cpuPct,
			RAMPct:  ramPct,
			GPUTemp: gpuTemp,
			GPUPct:  gpuPct,
			GPUKind: gpuKind,
		}
		t.mu.Unlock()
	}
}

// AmbilightSampler supports wlroots/Wayland via grim and X11 fallback via ffmpeg x11grab.
type AmbilightSampler struct {
	mu     sync.Mutex
	active bool
	grid   [][]RGB
	rows   int
	cols   int
}

func NewAmbilightSampler(rows, cols int) *AmbilightSampler {
	as := &AmbilightSampler{}
	as.SetDimensions(rows, cols)
	go as.loop()
	return as
}

func (as *AmbilightSampler) SetDimensions(rows, cols int) {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	as.mu.Lock()
	if as.rows != rows || as.cols != cols {
		as.rows = rows
		as.cols = cols
		as.grid = make([][]RGB, rows)
		for r := 0; r < rows; r++ {
			as.grid[r] = make([]RGB, cols)
		}
	}
	as.mu.Unlock()
}

func (as *AmbilightSampler) SetActive(on bool) {
	as.mu.Lock()
	as.active = on
	as.mu.Unlock()
}

func (as *AmbilightSampler) Grid() [][]RGB {
	as.mu.Lock()
	defer as.mu.Unlock()
	out := make([][]RGB, as.rows)
	for r := 0; r < as.rows; r++ {
		out[r] = append([]RGB(nil), as.grid[r]...)
	}
	return out
}

func parsePPMGrid(ppm []byte, rows, cols int) ([][]RGB, bool) {
	if len(ppm) < 16 || string(ppm[0:2]) != "P6" {
		return nil, false
	}
	idx := 2
	nextToken := func() string {
		for idx < len(ppm) {
			if ppm[idx] == '#' {
				for idx < len(ppm) && ppm[idx] != '\n' {
					idx++
				}
			} else if ppm[idx] <= ' ' {
				idx++
			} else {
				break
			}
		}
		start := idx
		for idx < len(ppm) && ppm[idx] > ' ' {
			idx++
		}
		return string(ppm[start:idx])
	}
	w, err1 := strconv.Atoi(nextToken())
	h, err2 := strconv.Atoi(nextToken())
	maxv, err3 := strconv.Atoi(nextToken())
	if err1 != nil || err2 != nil || err3 != nil || w <= 0 || h <= 0 || maxv <= 0 {
		return nil, false
	}
	if idx < len(ppm) && ppm[idx] <= ' ' {
		idx++
	}
	pix := ppm[idx:]
	if len(pix) < w*h*3 {
		return nil, false
	}

	res := make([][]RGB, rows)
	for r := 0; r < rows; r++ {
		res[r] = make([]RGB, cols)
		y0 := r * h / rows
		y1 := max(y0+1, (r+1)*h/rows)
		for c := 0; c < cols; c++ {
			x0 := c * w / cols
			x1 := max(x0+1, (c+1)*w/cols)
			var sr, sg, sb, cnt int
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					p := (y*w + x) * 3
					sr += int(pix[p])
					sg += int(pix[p+1])
					sb += int(pix[p+2])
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

func captureScreenPPM() ([]byte, error) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("grim"); err == nil {
			var out bytes.Buffer
			cmd := exec.Command("grim", "-s", "0.04", "-t", "ppm", "-")
			cmd.Stdout = &out
			if err := cmd.Run(); err == nil {
				return out.Bytes(), nil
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
				return out.Bytes(), nil
			}
		}
	}
	return nil, os.ErrNotExist
}

func (as *AmbilightSampler) loop() {
	for {
		as.mu.Lock()
		act := as.active
		rows, cols := as.rows, as.cols
		as.mu.Unlock()
		if !act {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if ppm, err := captureScreenPPM(); err == nil {
			if sample, ok := parsePPMGrid(ppm, rows, cols); ok {
				as.mu.Lock()
				if len(as.grid) == rows && (rows == 0 || len(as.grid[0]) == cols) {
					for r := 0; r < rows; r++ {
						for c := 0; c < cols; c++ {
							as.grid[r][c] = lerpRGB(as.grid[r][c], sample[r][c], 0.42)
						}
					}
				}
				as.mu.Unlock()
			}
		}
		time.Sleep(60 * time.Millisecond)
	}
}
