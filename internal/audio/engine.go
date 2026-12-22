package audio

import (
	"math"
	"math/cmplx"
	"sync"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

const (
	SampleRate  = 48000
	Channels    = 2
	TargetFPS   = 30
	ChunkFrames = SampleRate / TargetFPS
	FFTSize     = 2048
)

type Snapshot struct {
	Bands      []float64
	Peaks      []float64
	BassWave   []float64
	Wave       []float64
	RMS        float64
	BassEnergy float64
	SilentSecs float64
}

type DeviceInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind,omitempty"`   // "device" (default) or "app"
	Detail    string `json:"detail,omitempty"` // Optional extra context (e.g. binary/media name)
	IsDefault bool   `json:"is_default"`
}

type Status struct {
	Preferred     string       `json:"preferred"`
	PreferredName string       `json:"preferred_name,omitempty"`
	ManualLocked  bool         `json:"manual_locked"`
	ActiveID      string       `json:"active_id"`
	Active        string       `json:"active"`
	Devices       []DeviceInfo `json:"devices"`
	Rev           uint64       `json:"rev"`
}

type Engine struct {
	mu        sync.Mutex
	cols      int
	snap      Snapshot
	sens      float64
	decaySpd  float64
	prefSrc   string
	prefName  string
	status    Status
	sourceCh  chan struct{}
	refreshCh chan struct{}
	stopCh    chan struct{}
}

func NewEngine(cols int) *Engine {
	if cols < 1 {
		cols = 21
	}
	ae := &Engine{
		cols:      cols,
		sens:      1.0,
		decaySpd:  1.0,
		sourceCh:  make(chan struct{}, 1),
		refreshCh: make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
		status: Status{
			Devices: []DeviceInfo{},
		},
		snap: Snapshot{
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

func (a *Engine) SetPreferredSource(src string) {
	a.SetPreferredSourceWithName(src, "")
}

func (a *Engine) SetPreferredSourceWithName(src, friendlyName string) {
	norm := normalizeSourcePref(src)
	name := normalizeSourcePref(friendlyName)
	if norm == "" {
		name = ""
	}
	a.mu.Lock()
	// If name wasn't supplied, resolve it from known devices if available
	if norm != "" && name == "" {
		for _, d := range a.status.Devices {
			if d.ID == norm || d.Name == norm {
				name = d.Name
				break
			}
		}
	}
	changed := a.prefSrc != norm || (name != "" && a.prefName != name)
	a.prefSrc = norm
	if norm == "" || name != "" {
		a.prefName = name
	}
	a.status.Preferred = norm
	a.status.PreferredName = a.prefName
	a.status.ManualLocked = norm != "" && a.matchesManualLocked(a.status.ActiveID, a.status.Active)
	if changed {
		a.status.Rev++
	}
	a.mu.Unlock()
	if changed {
		select {
		case a.sourceCh <- struct{}{}:
		default:
		}
	}
}

func (a *Engine) RefreshDevices() {
	select {
	case a.refreshCh <- struct{}{}:
	default:
	}
}

func (a *Engine) PreferredSource() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefSrc
}

func (a *Engine) PreferredSourceInfo() (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefSrc, a.prefName
}

func (a *Engine) matchesManualLocked(activeID, activeName string) bool {
	if a.prefSrc == "" || (activeID == "" && activeName == "") {
		return false
	}
	cands := []endpointCandidate{{ID: activeID, Name: activeName}}
	if _, ok := matchEndpointPref(cands, a.prefSrc); ok {
		return true
	}
	if a.prefName != "" {
		if _, ok := matchEndpointPref(cands, a.prefName); ok {
			return true
		}
	}
	return false
}

func (a *Engine) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	devs := make([]DeviceInfo, len(a.status.Devices))
	copy(devs, a.status.Devices)
	return Status{
		Preferred:     a.status.Preferred,
		PreferredName: a.status.PreferredName,
		ManualLocked:  a.status.ManualLocked,
		ActiveID:      a.status.ActiveID,
		Active:        a.status.Active,
		Devices:       devs,
		Rev:           a.status.Rev,
	}
}

func (a *Engine) updateStatus(activeID, activeName string, devices []DeviceInfo) {
	if devices == nil {
		devices = []DeviceInfo{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.prefSrc != "" && a.prefName == "" {
		for _, d := range devices {
			if d.ID == a.prefSrc {
				a.prefName = d.Name
				a.status.PreferredName = d.Name
				break
			}
		}
	}
	locked := a.matchesManualLocked(activeID, activeName)
	changed := a.status.ActiveID != activeID ||
		a.status.Active != activeName ||
		a.status.ManualLocked != locked ||
		len(a.status.Devices) != len(devices)
	if !changed {
		for i := range devices {
			if a.status.Devices[i] != devices[i] {
				changed = true
				break
			}
		}
	}
	if changed {
		cp := make([]DeviceInfo, len(devices))
		copy(cp, devices)
		a.status.ActiveID = activeID
		a.status.Active = activeName
		a.status.ManualLocked = locked
		a.status.Devices = cp
		a.status.Rev++
	}
}

func candidatesToDeviceInfos(cands []endpointCandidate) []DeviceInfo {
	out := make([]DeviceInfo, 0, len(cands))
	for _, c := range cands {
		name := c.Name
		if name == "" {
			name = c.ID
		}
		if name == "" {
			continue
		}
		kind := c.Kind
		if kind == "" {
			kind = "device"
		}
		out = append(out, DeviceInfo{
			ID:        c.ID,
			Name:      name,
			Kind:      kind,
			Detail:    c.Detail,
			IsDefault: c.IsMultimediaDef || c.IsConsoleDef,
		})
	}
	return out
}

func (a *Engine) SetColumns(cols int) {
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

func (a *Engine) SetParams(sensitivity, decaySpeed float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sens = colorutil.ClampF(sensitivity, 0.2, 3.5)
	a.decaySpd = colorutil.ClampF(decaySpeed, 0.2, 2.5)
}

func (a *Engine) Snapshot() Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Snapshot{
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

func (a *Engine) loop() {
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

	streamDesktopAudio(a, a.stopCh, a.sourceCh, a.refreshCh, func(mono []float64, sampleRate int) {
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

		decayKeep := colorutil.ClampF(0.84-0.14*(decaySpd-1.0), 0.50, 0.94)
		for c := 0; c < cols; c++ {
			v := colorutil.ClampF((smoothed[c]/(agcPeak*1.08+1e-6))*sens, 0.0, 1.0)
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
		waveAlpha := colorutil.ClampF(0.58+0.16*(decaySpd-1.0), 0.30, 0.85)
		for c := 0; c < cols; c++ {
			target := 0.0
			if silentFrames <= 4 {
				target = colorutil.ClampF((smoothWave[c]/(waveAgcPeak*1.05+1e-6))*sens, -1.0, 1.0)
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
