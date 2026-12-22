package w669

import (
	"errors"
	"sync"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
)

type hidDevice interface {
	WriteReport(pkt [ReportLen]byte) error
	ReadReport(timeoutMs int) ([ReportLen]byte, bool, error)
	Drain()
	Close() error
}

// Driver manages direct pure-Go USB HID per-key RGB streaming for Artery W669 keyboards (2E3C:C365 / 2E3C:C368).
type Driver struct {
	mu           sync.Mutex
	dev          hidDevice
	info         openrgb.KeyboardInfo
	identity     Identity
	ledSlots     [][]int
	gapFallback  [MatrixSlots]int
	lastPkts     [CustomLightPages][ReportLen]byte
	hasLastPkts  bool
	inCustomMode bool
	lastProbe    time.Time
}

// NewDriver constructs and immediately probes for a connected W669 keyboard.
func NewDriver() *Driver {
	d := &Driver{
		info: openrgb.KeyboardInfo{DevIdx: -2},
	}
	d.Probe()
	return d
}

// NewDriverForTest creates a Driver backed by a custom hidDevice for unit testing.
func newDriverWithDevice(dev hidDevice, usbName string) *Driver {
	d := &Driver{
		dev:  dev,
		info: openrgb.KeyboardInfo{DevIdx: -2},
	}
	d.initDeviceLocked(dev, usbName)
	return d
}

// SetInfoForTest injects a mock KeyboardInfo without opening a physical USB HID device.
func (d *Driver) SetInfoForTest(kb openrgb.KeyboardInfo) {
	d.mu.Lock()
	d.info = kb
	d.mu.Unlock()
}

func (d *Driver) Info() openrgb.KeyboardInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.info
}

func (d *Driver) Identity() Identity {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.identity
}

func (d *Driver) Connected() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dev != nil && d.info.Connected
}

func (d *Driver) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closeLocked()
}

func (d *Driver) closeLocked() {
	if d.dev != nil {
		_ = d.dev.Close()
		d.dev = nil
	}
	d.info.Connected = false
	d.hasLastPkts = false
	d.inCustomMode = false
}

// Probe rescans USB HID for a W669 keyboard, queries its 0x0D identity, and prepares Custom RGB mode.
func (d *Driver) Probe() openrgb.KeyboardInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.probeLocked()
}

// ProbeIfStale retries hardware detection when disconnected, rate-limited to every 2 seconds.
func (d *Driver) ProbeIfStale() (openrgb.KeyboardInfo, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dev != nil && d.info.Connected {
		return d.info, false
	}
	if time.Since(d.lastProbe) < 2*time.Second {
		return d.info, false
	}
	info := d.probeLocked()
	return info, info.Connected
}

func (d *Driver) probeLocked() openrgb.KeyboardInfo {
	d.lastProbe = time.Now()
	d.closeLocked()

	dev, detected, usbName, _ := openPlatformW669()
	if !detected || dev == nil {
		d.info = openrgb.KeyboardInfo{DevIdx: -2}
		d.identity = Identity{}
		d.ledSlots = nil
		return d.info
	}
	d.dev = dev
	d.initDeviceLocked(dev, usbName)
	return d.info
}

func (d *Driver) initDeviceLocked(dev hidDevice, usbName string) {
	dev.Drain()
	var idRaw, buildDate string
	if err := dev.WriteReport(BuildDeviceInfoQuery()); err == nil {
		deadline := time.Now().Add(350 * time.Millisecond)
		for time.Now().Before(deadline) && (idRaw == "" || buildDate == "") {
			raw, ok, rerr := dev.ReadReport(60)
			if rerr != nil {
				break
			}
			if !ok {
				continue
			}
			if idx, txt, parsed := ParseDeviceInfoChunk(raw[:]); parsed {
				if idx == 0 {
					idRaw = txt
				} else if idx == 1 {
					buildDate = txt
				}
			}
		}
	}

	d.identity = ParseIdentity(idRaw, buildDate, usbName)
	d.info, d.ledSlots, d.gapFallback = BuildKeyboardLayout(d.identity)
	d.hasLastPkts = false
	d.inCustomMode = false
}

func (d *Driver) ensureCustomModeLocked() error {
	if d.inCustomMode {
		return nil
	}
	if d.dev == nil {
		return errors.New("w669 keyboard not connected")
	}
	if err := d.dev.WriteReport(BuildMusicRhythm(false)); err != nil {
		return err
	}
	time.Sleep(4 * time.Millisecond)
	if err := d.dev.WriteReport(BuildSetCustomMode(LightMaxLevel)); err != nil {
		return err
	}
	time.Sleep(6 * time.Millisecond)
	d.dev.Drain()
	d.inCustomMode = true
	d.hasLastPkts = false
	return nil
}

// ForceRefresh invalidates the dirty-page cache so the next UpdateLEDs transmits a full frame.
func (d *Driver) ForceRefresh() {
	d.mu.Lock()
	d.hasLastPkts = false
	d.inCustomMode = false
	d.mu.Unlock()
}

// MapLEDsToMatrix projects KeyWave's per-key RGB slice onto the W669 6x22 (132-slot) LED table.
func (d *Driver) MapLEDsToMatrix(leds []colorutil.RGB) [MatrixSlots]colorutil.RGB {
	var matrix [MatrixSlots]colorutil.RGB
	var written [MatrixSlots]bool

	for ledIdx, slots := range d.ledSlots {
		if ledIdx >= len(leds) {
			break
		}
		c := leds[ledIdx]
		for _, s := range slots {
			if s >= 0 && s < MatrixSlots {
				matrix[s] = c
				written[s] = true
			}
		}
	}
	for s := 0; s < MatrixSlots; s++ {
		if written[s] {
			continue
		}
		if fb := d.gapFallback[s]; fb >= 0 && fb < len(leds) {
			matrix[s] = leds[fb]
		}
	}
	return matrix
}

// UpdateLEDs streams only modified 54-byte pages of the 132-slot per-key RGB table over USB HID (cmd 0x09).
func (d *Driver) UpdateLEDs(leds []colorutil.RGB) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.dev == nil || !d.info.Connected {
		return errors.New("w669 keyboard not connected")
	}
	if err := d.ensureCustomModeLocked(); err != nil {
		d.closeLocked()
		return err
	}

	matrix := d.MapLEDsToMatrix(leds)
	pkts := BuildCustomLightPackets(matrix, 0)

	sent := 0
	for i := 0; i < CustomLightPages; i++ {
		if d.hasLastPkts && d.lastPkts[i] == pkts[i] {
			continue
		}
		if err := d.dev.WriteReport(pkts[i]); err != nil {
			d.closeLocked()
			return err
		}
		sent++
	}
	d.lastPkts = pkts
	d.hasLastPkts = true

	if sent > 0 {
		d.dev.Drain()
	}
	return nil
}
