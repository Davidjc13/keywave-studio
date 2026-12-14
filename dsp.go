package main

import (
	"math"
	"math/cmplx"
	"strconv"
	"sync"
	"time"
)

const (
	SampleRate  = 48000
	Channels    = 2
	TargetFPS   = 30
	ChunkFrames = SampleRate / TargetFPS
	FFTSize     = 2048
)

type AudioSnapshot struct {
	Bands      []float64
	Peaks      []float64
	BassWave   []float64
	Wave       []float64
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
			Wave:       make([]float64, cols),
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
		a.snap.Wave = make([]float64, cols)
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
		Wave:       append([]float64(nil), a.snap.Wave...),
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

func buildBandTables(cols, sampleRate int) (binLo, binHi []int, tilt []float64) {
	if sampleRate <= 0 {
		sampleRate = SampleRate
	}
	minF := 42.0
	maxF := math.Min(13500.0, float64(sampleRate)*0.45)
	edges := make([]float64, cols+1)
	ratio := math.Pow(maxF/minF, 1.0/float64(max(1, cols)))
	for i := 0; i <= cols; i++ {
		edges[i] = minF * math.Pow(ratio, float64(i))
	}
	binHz := float64(sampleRate) / float64(FFTSize)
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

	curRate := SampleRate
	binLo, binHi, tilt := buildBandTables(cols, curRate)
	ring := make([]float64, FFTSize)
	fftBuf := make([]complex128, FFTSize)
	rawBands := make([]float64, cols)
	smoothed := make([]float64, cols)
	bars := make([]float64, cols)
	peaks := make([]float64, cols)
	bassWave := make([]float64, cols)
	rawWave := make([]float64, cols)
	smoothWave := make([]float64, cols)
	wave := make([]float64, cols)
	agcPeak := 0.30
	waveAgcPeak := 0.18
	silentFrames := TargetFPS * 5

	streamDesktopAudio(a.stopCh, func(mono []float64, sampleRate int) {
		if len(mono) == 0 {
			return
		}
		a.mu.Lock()
		targetCols := a.cols
		sens := a.sens
		decaySpd := a.decaySpd
		a.mu.Unlock()

		if targetCols != cols || sampleRate != curRate {
			cols = targetCols
			if sampleRate > 0 {
				curRate = sampleRate
			}
			binLo, binHi, tilt = buildBandTables(cols, curRate)
			rawBands = make([]float64, cols)
			smoothed = make([]float64, cols)
			bars = make([]float64, cols)
			peaks = make([]float64, cols)
			bassWave = make([]float64, cols)
			rawWave = make([]float64, cols)
			smoothWave = make([]float64, cols)
			wave = make([]float64, cols)
		}

		var sumSq float64
		for _, v := range mono {
			sumSq += v * v
		}
		rms := math.Sqrt(sumSq / float64(len(mono)))

		if len(mono) >= FFTSize {
			copy(ring, mono[len(mono)-FFTSize:])
		} else {
			copy(ring[0:FFTSize-len(mono)], ring[len(mono):FFTSize])
			copy(ring[FFTSize-len(mono):], mono)
		}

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

		// Trigger-stabilized time-domain oscilloscope trace (~13.3 ms window)
		span := curRate / 75
		if span < 256 {
			span = 256
		} else if span > FFTSize/2 {
			span = FFTSize / 2
		}
		trigIdx := FFTSize - span
		searchStart := max(2, FFTSize-span*2)
		searchEnd := FFTSize - span - 2
		bestSlope := 0.0
		for i := searchStart; i < searchEnd; i++ {
			prev := ring[i-2] + ring[i-1]
			curr := ring[i] + ring[i+1]
			if prev <= 0 && curr > 0 {
				slope := curr - prev
				if slope > bestSlope {
					bestSlope = slope
					trigIdx = i
				}
			}
		}

		waveFrameMax := 0.0
		for c := 0; c < cols; c++ {
			s0 := trigIdx + (c*span)/cols
			s1 := trigIdx + ((c+1)*span)/cols
			if s1 <= s0 {
				s1 = min(FFTSize, s0+1)
			}
			sum := 0.0
			for s := s0; s < s1; s++ {
				sum += ring[s]
			}
			v := sum / float64(max(1, s1-s0))
			rawWave[c] = v
			if av := math.Abs(v); av > waveFrameMax {
				waveFrameMax = av
			}
		}
		for c := 0; c < cols; c++ {
			if cols < 3 || c == 0 || c == cols-1 {
				smoothWave[c] = rawWave[c]
			} else {
				smoothWave[c] = 0.20*rawWave[c-1] + 0.60*rawWave[c] + 0.20*rawWave[c+1]
			}
		}
		if waveFrameMax > waveAgcPeak {
			waveAgcPeak = 0.68*waveAgcPeak + 0.32*waveFrameMax
		} else {
			waveAgcPeak = math.Max(0.006, 0.985*waveAgcPeak+0.015*waveFrameMax)
		}
		waveAlpha := clampF(0.58+0.16*(decaySpd-1.0), 0.30, 0.85)
		for c := 0; c < cols; c++ {
			target := 0.0
			if silentFrames <= 4 {
				target = clampF((smoothWave[c]/(waveAgcPeak*1.05+1e-6))*sens, -1.0, 1.0)
			}
			wave[c] = wave[c]*(1.0-waveAlpha) + target*waveAlpha
		}

		a.mu.Lock()
		if len(a.snap.Bands) != cols {
			a.snap.Bands = make([]float64, cols)
			a.snap.Peaks = make([]float64, cols)
			a.snap.BassWave = make([]float64, cols)
		}
		if len(a.snap.Wave) != cols {
			a.snap.Wave = make([]float64, cols)
		}
		copy(a.snap.Bands, bars)
		copy(a.snap.Peaks, peaks)
		copy(a.snap.BassWave, bassWave)
		copy(a.snap.Wave, wave)
		a.snap.RMS = rms
		a.snap.BassEnergy = bassE
		a.snap.SilentSecs = float64(silentFrames) / float64(TargetFPS)
		a.mu.Unlock()
	})
}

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

func (t *TelemetryEngine) loop() {
	var st platformTelemetryState
	for {
		time.Sleep(1 * time.Second)
		snap := pollSystemTelemetry(&st)
		t.mu.Lock()
		t.snap = snap
		t.mu.Unlock()
	}
}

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
		if sample, ok := captureScreenGrid(rows, cols); ok {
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
		time.Sleep(60 * time.Millisecond)
	}
}
