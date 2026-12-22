package w669

import (
	"errors"
	"testing"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

type mockHID struct {
	tx      [][ReportLen]byte
	rx      [][ReportLen]byte
	failWr  bool
	drained int
	closed  bool
}

func (m *mockHID) pushDeviceInfo(idx byte, text string) {
	var pkt [ReportLen]byte
	pkt[0] = ReportID
	pkt[1] = CmdDeviceInfo
	pkt[4] = idx
	pkt[5] = 0x32
	copy(pkt[6:], []byte(text))
	m.rx = append(m.rx, pkt)
}

func (m *mockHID) WriteReport(pkt [ReportLen]byte) error {
	if m.failWr {
		return errors.New("mock USB write error")
	}
	m.tx = append(m.tx, pkt)
	return nil
}

func (m *mockHID) ReadReport(_ int) ([ReportLen]byte, bool, error) {
	if len(m.rx) == 0 {
		return [ReportLen]byte{}, false, nil
	}
	pkt := m.rx[0]
	m.rx = m.rx[1:]
	return pkt, true, nil
}

func (m *mockHID) Drain() {
	m.drained++
	m.rx = nil
}

func (m *mockHID) Close() error {
	m.closed = true
	return nil
}

func TestIdentityAndLayoutDetection(t *testing.T) {
	id := ParseIdentity("W669,34,KB,FR,7388USHEXYXREHJARGB,V3.13.04", "May  7 2025,14:07:39", "Gaming Keyboard")
	if id.Platform != "W669" || id.Product != "7388USHEXYXREHJARGB" || id.Firmware != "V3.13.04" {
		t.Fatalf("unexpected parsed identity: %+v", id)
	}
	if got := DetectLayout(id.Product); got != LayoutTKL {
		t.Fatalf("expected LayoutTKL for 7388USHEXYXREHJARGB, got %v", got)
	}
	if got := DetectLayout("SI2825KZHEARGB"); got != Layout60 {
		t.Fatalf("expected Layout60 for SI2825KZHEARGB, got %v", got)
	}
	if got := DetectLayout("SI2828HEARGB"); got != Layout65 {
		t.Fatalf("expected Layout65 for SI2828HEARGB, got %v", got)
	}
	if got := DetectLayout("YC75WproHEARGB"); got != Layout75 {
		t.Fatalf("expected Layout75 for YC75WproHEARGB, got %v", got)
	}

	info, slots, _ := BuildKeyboardLayout(id)
	if info.Rows != 6 || info.Cols != 18 || info.NumLEDs != 87 || !info.HasDirect || !info.HasKeyboard {
		t.Fatalf("unexpected TKL KeyboardInfo: rows=%d cols=%d leds=%d direct=%v kb=%v",
			info.Rows, info.Cols, info.NumLEDs, info.HasDirect, info.HasKeyboard)
	}
	if len(slots) != 87 || len(info.Cells) != 87 || len(info.LEDNames) != 87 {
		t.Fatalf("mismatched layout slices: slots=%d cells=%d names=%d", len(slots), len(info.Cells), len(info.LEDNames))
	}
}

func TestDriverStreamDirtyPagesAndDisconnect(t *testing.T) {
	mock := &mockHID{}
	mock.pushDeviceInfo(0, "W669,34,KB,FR,7388USHEXYXREHJARGB,V3.13.04")
	mock.pushDeviceInfo(1, "May  7 2025,14:07:39")

	drv := newDriverWithDevice(mock, "Gaming Keyboard")
	info := drv.Info()
	if !info.Connected || info.NumLEDs != 87 {
		t.Fatalf("expected connected 87-key TKL, got %+v", info)
	}

	leds := make([]colorutil.RGB, info.NumLEDs)
	for i := range leds {
		leds[i] = colorutil.RGB{R: 10, G: 20, B: 30}
	}

	// First frame: 1x 0x0D query (during init) + 1x 0x17 + 1x 0x07 + 8x 0x09 = 11 writes
	if err := drv.UpdateLEDs(leds); err != nil {
		t.Fatalf("first UpdateLEDs failed: %v", err)
	}
	if len(mock.tx) != 11 {
		t.Fatalf("expected 11 HID writes on first frame, got %d", len(mock.tx))
	}
	if mock.tx[1][1] != CmdMusicRhythm || mock.tx[2][1] != CmdLight || mock.tx[2][6] != LightModeCustom {
		t.Fatalf("expected 0x17 + 0x07 mode 10 preamble, got cmds 0x%02x, 0x%02x (mode=%d)",
			mock.tx[1][1], mock.tx[2][1], mock.tx[2][6])
	}
	if mock.tx[3][1] != CmdCustomLight || mock.tx[3][5] != 54 || mock.tx[10][5] != 18 {
		t.Fatalf("unexpected 0x09 page lengths: first=%d last=%d", mock.tx[3][5], mock.tx[10][5])
	}

	// Second identical frame: 0 writes (dirty-page diffing)
	if err := drv.UpdateLEDs(leds); err != nil {
		t.Fatalf("second UpdateLEDs failed: %v", err)
	}
	if len(mock.tx) != 11 {
		t.Fatalf("expected 0 writes for identical frame, got %d total", len(mock.tx))
	}

	// Mutate only W key (slot 46 -> byte 138 -> page 2)
	wLED := -1
	for i, n := range info.LEDNames {
		if n == "Key: W" {
			wLED = i
			break
		}
	}
	if wLED < 0 {
		t.Fatalf("missing Key: W in TKL layout")
	}
	leds[wLED] = colorutil.RGB{R: 255, G: 0, B: 128}
	if err := drv.UpdateLEDs(leds); err != nil {
		t.Fatalf("third UpdateLEDs failed: %v", err)
	}
	if len(mock.tx) != 12 {
		t.Fatalf("expected exactly 1 dirty page write for W change, got %d total", len(mock.tx))
	}
	if mock.tx[11][1] != CmdCustomLight || mock.tx[11][4] != 2 {
		t.Fatalf("expected dirty page 2 for W slot 46, got cmd=0x%02x page=%d", mock.tx[11][1], mock.tx[11][4])
	}

	// Simulate USB disconnect on write error
	mock.failWr = true
	leds[wLED] = colorutil.RGB{R: 0, G: 255, B: 0}
	if err := drv.UpdateLEDs(leds); err == nil {
		t.Fatalf("expected write error on disconnect")
	}
	if drv.Connected() || !mock.closed {
		t.Fatalf("expected driver marked disconnected and handle closed after write error")
	}
}
