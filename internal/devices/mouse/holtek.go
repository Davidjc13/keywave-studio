package mouse

import (
	"sync"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
)

const (
	holtekModeWave   uint8 = 0x00 // Onboard hardware spatial color gradient wave
	holtekModeStatic uint8 = 0x02 // Uniform full-body static RGB color

	holtekMinInterval   = 125 * time.Millisecond // Max 8 Hz to protect MCU flash & prevent cursor jitter
	holtekMinColorDelta = 12
)

type Info struct {
	Connected      bool     `json:"connected"`
	Detected       bool     `json:"detected"`
	Name           string   `json:"name"`
	Backend        string   `json:"backend"` // "openrgb", "hid-04d9", or ""
	NumLEDs        int      `json:"num_leds"`
	HasDirect      bool     `json:"has_direct"`
	SupportsHWGrad bool     `json:"supports_hw_grad"`
	PermissionHint string   `json:"permission_hint,omitempty"`
	Mice           []string `json:"mice,omitempty"`
}

type hidDevice interface {
	SendFeature16(pkt [16]byte) error
	Close() error
}

func buildHoltekInitPkts() [2][16]byte {
	var pkts [2][16]byte
	// Select active profile 0
	pkts[0] = [16]byte{0x02, 0xF3, 0x2C, 0x00, 0x01}
	// Apply
	pkts[1] = [16]byte{0x02, 0xF1, 0x02, 0x04}
	return pkts
}

func buildHoltekModeColorPkts(col colorutil.RGB, hwGradient bool) [2][16]byte {
	modeByte := holtekModeStatic
	if hwGradient {
		modeByte = holtekModeWave
	}
	var pkts [2][16]byte
	pkts[0] = [16]byte{
		0x02, 0xF3, 0x49, 0x04, 0x06,
		0x00, 0x00, 0x00,
		col.R, col.G, col.B,
		0x01, 0x00, modeByte,
		0x00, 0x00,
	}
	pkts[1] = [16]byte{0x02, 0xF1, 0x02, 0x04}
	return pkts
}

func buildHoltekColorPkts(col colorutil.RGB) [2][16]byte {
	var pkts [2][16]byte
	pkts[0] = [16]byte{
		0x02, 0xF3, 0x49, 0x04, 0x03,
		0x00, 0x00, 0x00,
		col.R, col.G, col.B,
	}
	pkts[1] = [16]byte{0x02, 0xF1, 0x02, 0x04}
	return pkts
}

type RateGate struct {
	inited    bool
	lastMode  uint8
	lastCol   colorutil.RGB
	lastSent  time.Time
	wasParked bool
}

func (g *RateGate) Reset() {
	*g = RateGate{}
}

// Evaluate decides whether to transmit a HID update to an EEPROM/flash-backed mouse controller,
// enforcing <= 8 Hz rate limiting, >= 12 RGB delta hysteresis, and 0-packet silence parking.
func (g *RateGate) Evaluate(now time.Time, col colorutil.RGB, hwGradient bool, parked bool) (send bool, fullModeWrite bool, useHWGrad bool) {
	effectiveHWGrad := hwGradient && !parked
	targetMode := holtekModeStatic
	if effectiveHWGrad {
		targetMode = holtekModeWave
	}

	if parked && g.wasParked && g.inited && g.lastMode == targetMode {
		return false, false, effectiveHWGrad
	}

	if g.inited && now.Sub(g.lastSent) < holtekMinInterval {
		return false, false, effectiveHWGrad
	}

	if !g.inited || targetMode != g.lastMode {
		g.inited = true
		g.lastMode = targetMode
		g.lastCol = col
		g.lastSent = now
		g.wasParked = parked
		return true, true, effectiveHWGrad
	}

	if parked && !g.wasParked {
		g.wasParked = true
		if colorutil.MaxDelta(col, g.lastCol) == 0 {
			return false, false, effectiveHWGrad
		}
		g.lastCol = col
		g.lastSent = now
		return true, false, effectiveHWGrad
	}

	g.wasParked = false
	if colorutil.MaxDelta(col, g.lastCol) < holtekMinColorDelta {
		return false, false, effectiveHWGrad
	}

	g.lastCol = col
	g.lastSent = now
	return true, false, effectiveHWGrad
}

type frameReq struct {
	col        colorutil.RGB
	hwGradient bool
	parked     bool
}

type HoltekDriver struct {
	mu        sync.Mutex
	dev       hidDevice
	info      Info
	gate      RateGate
	hwInited  bool
	lastProbe time.Time
	workCh    chan frameReq
}

func NewHoltekDriver() *HoltekDriver {
	m := &HoltekDriver{
		workCh: make(chan frameReq, 1),
	}
	m.Probe()
	go m.worker()
	return m
}

func (m *HoltekDriver) Info() Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.info
}

func (m *HoltekDriver) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dev != nil {
		_ = m.dev.Close()
		m.dev = nil
	}
	m.info.Connected = false
	m.hwInited = false
	m.gate.Reset()
}

// Probe scans for a supported Holtek/Redragon 04d9 vendor-HID mouse (such as 04d9:fc61).
func (m *HoltekDriver) Probe() Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.probeLocked()
}

func (m *HoltekDriver) probeLocked() Info {
	m.lastProbe = time.Now()
	if m.dev != nil {
		_ = m.dev.Close()
		m.dev = nil
	}
	m.hwInited = false
	m.gate.Reset()

	dev, detected, name, permHint := openPlatformHoltekMouse()
	if !detected {
		m.info = Info{}
		return m.info
	}
	connected := dev != nil
	m.dev = dev
	var mice []string
	if name != "" {
		mice = []string{name}
	}
	m.info = Info{
		Connected:      connected,
		Detected:       true,
		Name:           name,
		Backend:        "hid-04d9",
		NumLEDs:        config.DefaultMousePreviewZones,
		HasDirect:      false,
		SupportsHWGrad: true,
		PermissionHint: permHint,
		Mice:           mice,
	}
	return m.info
}

// Submit queues the latest mouse color/mode update without blocking the 30 FPS render loop.
func (m *HoltekDriver) Submit(col colorutil.RGB, hwGradient bool, parked bool) {
	req := frameReq{
		col:        col,
		hwGradient: hwGradient,
		parked:     parked,
	}
	// Latest-frame-wins non-blocking send
	select {
	case m.workCh <- req:
	default:
		select {
		case <-m.workCh:
		default:
		}
		select {
		case m.workCh <- req:
		default:
		}
	}
}

func (m *HoltekDriver) worker() {
	for req := range m.workCh {
		m.processFrame(req)
	}
}

func (m *HoltekDriver) processFrame(req frameReq) {
	now := time.Now()

	m.mu.Lock()
	if m.dev == nil && now.Sub(m.lastProbe) >= 2*time.Second {
		m.probeLocked()
	}
	dev := m.dev
	needInit := !m.hwInited
	send, fullMode, effHWGrad := false, false, false
	if dev != nil {
		send, fullMode, effHWGrad = m.gate.Evaluate(now, req.col, req.hwGradient, req.parked)
	}
	m.mu.Unlock()

	if dev == nil || !send {
		return
	}

	sendPair := func(pkts [2][16]byte) error {
		if err := dev.SendFeature16(pkts[0]); err != nil {
			return err
		}
		time.Sleep(4 * time.Millisecond)
		return dev.SendFeature16(pkts[1])
	}

	if needInit {
		if err := sendPair(buildHoltekInitPkts()); err != nil {
			m.handleIOError(dev)
			return
		}
		time.Sleep(4 * time.Millisecond)
		m.mu.Lock()
		if m.dev == dev {
			m.hwInited = true
		}
		m.mu.Unlock()
	}

	var pkts [2][16]byte
	if fullMode {
		pkts = buildHoltekModeColorPkts(req.col, effHWGrad)
	} else {
		pkts = buildHoltekColorPkts(req.col)
	}

	if err := sendPair(pkts); err != nil {
		m.handleIOError(dev)
	}
}

func (m *HoltekDriver) handleIOError(failedDev hidDevice) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dev == failedDev {
		_ = m.dev.Close()
		m.dev = nil
		m.info.Connected = false
		m.hwInited = false
		m.gate.Reset()
	}
}
