package mouse

import (
	"testing"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

func TestHoltek04D9PacketsAndRateLimiter(t *testing.T) {
	initPkts := buildHoltekInitPkts()
	if initPkts[0][0] != 0x02 || initPkts[0][1] != 0xF3 || initPkts[0][2] != 0x2C || initPkts[0][4] != 0x01 {
		t.Fatalf("unexpected Holtek profile init packet: %x", initPkts[0])
	}
	if initPkts[1][0] != 0x02 || initPkts[1][1] != 0xF1 || initPkts[1][2] != 0x02 || initPkts[1][3] != 0x04 {
		t.Fatalf("unexpected Holtek apply packet: %x", initPkts[1])
	}

	col := colorutil.RGB{R: 0x4F, G: 0x46, B: 0xE5}
	wavePkts := buildHoltekModeColorPkts(col, true)
	if wavePkts[0][2] != 0x49 || wavePkts[0][3] != 0x04 || wavePkts[0][4] != 0x06 ||
		wavePkts[0][8] != 0x4F || wavePkts[0][9] != 0x46 || wavePkts[0][10] != 0xE5 ||
		wavePkts[0][11] != 0x01 || wavePkts[0][13] != holtekModeWave {
		t.Fatalf("unexpected Holtek hardware gradient Wave packet: %x", wavePkts[0])
	}

	staticPkts := buildHoltekModeColorPkts(col, false)
	if staticPkts[0][13] != holtekModeStatic {
		t.Fatalf("expected Static mode byte 0x02, got 0x%02x", staticPkts[0][13])
	}

	fastPkts := buildHoltekColorPkts(colorutil.RGB{R: 0xEC, G: 0x48, B: 0x99})
	if fastPkts[0][4] != 0x03 || fastPkts[0][8] != 0xEC || fastPkts[0][9] != 0x48 || fastPkts[0][10] != 0x99 {
		t.Fatalf("unexpected fast color packet: %x", fastPkts[0])
	}

	// Verify <= 8 Hz rate limiter, >= 12 RGB delta gate, and 0-packet silence parking
	var gate RateGate
	t0 := time.Unix(1000, 0)

	// Initial frame transmits full mode+color immediately
	send, full, effHW := gate.Evaluate(t0, colorutil.RGB{R: 100, G: 50, B: 200}, true, false)
	if !send || !full || !effHW {
		t.Fatalf("expected initial full hardware-gradient write, got send=%v full=%v hw=%v", send, full, effHW)
	}

	// Frame 40ms later is throttled (< 125ms) even with large color delta
	send, _, _ = gate.Evaluate(t0.Add(40*time.Millisecond), colorutil.RGB{R: 255, G: 200, B: 10}, true, false)
	if send {
		t.Fatalf("expected write at +40ms to be rate-limited")
	}

	// Frame at +130ms with tiny color jitter (< 12) is skipped
	send, _, _ = gate.Evaluate(t0.Add(130*time.Millisecond), colorutil.RGB{R: 105, G: 55, B: 204}, true, false)
	if send {
		t.Fatalf("expected sub-threshold color delta (<12) to be skipped")
	}

	// Frame at +140ms with real beat color change (>= 12) sends fast color packet
	send, full, _ = gate.Evaluate(t0.Add(140*time.Millisecond), colorutil.RGB{R: 220, G: 60, B: 140}, true, false)
	if !send || full {
		t.Fatalf("expected fast color update at +140ms, got send=%v full=%v", send, full)
	}

	// Entering silence standby switches once to Static resting color, then parks at 0 packets/sec
	tPark := t0.Add(300 * time.Millisecond)
	send, full, effHW = gate.Evaluate(tPark, colorutil.RGB{R: 34, G: 211, B: 238}, true, true)
	if !send || !full || effHW {
		t.Fatalf("expected single Static resting write on park entry, got send=%v full=%v hw=%v", send, full, effHW)
	}
	for i := 1; i <= 10; i++ {
		if s, _, _ := gate.Evaluate(tPark.Add(time.Duration(i)*time.Second), colorutil.RGB{R: 34, G: 211, B: 238}, true, true); s {
			t.Fatalf("expected 0 USB writes while parked at +%ds", i)
		}
	}
}
