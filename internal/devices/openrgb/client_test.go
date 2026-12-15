package openrgb

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

func TestOpenRGBMouseDecoupledFromAuraSync(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	client := NewClient()
	client.conn = c1
	client.info = KeyboardInfo{
		DevIdx:    0,
		Name:      "Logitech G512 RGB",
		NumLEDs:   2,
		HasDirect: true,
		Connected: true,
	}
	// Motherboard in AuraSync (idx 1), Multi-LED Mouse in dedicated mouseTargets (idx 2, 4 LEDs)
	client.syncTargets = []SyncTarget{
		{DevIdx: 1, Name: "ASUS Aura Motherboard", NumLEDs: 2, HasDirect: true},
	}
	client.mouseTargets = []SyncTarget{
		{DevIdx: 2, Name: "RGB Gaming Mouse", NumLEDs: 4, HasDirect: true},
	}

	type rxPkt struct {
		devIdx uint32
		pktID  uint32
		leds   []colorutil.RGB
	}
	rxCh := make(chan rxPkt, 8)
	go func() {
		for {
			devIdx, pktID, data, err := RecvPacketTimeout(c2, 2*time.Second)
			if err != nil {
				close(rxCh)
				return
			}
			var parsed []colorutil.RGB
			if pktID == PktUpdateLEDs && len(data) >= 6 {
				n := int(binary.LittleEndian.Uint16(data[4:6]))
				for i := 0; i < n && 6+i*4+3 <= len(data); i++ {
					off := 6 + i*4
					parsed = append(parsed, colorutil.RGB{R: data[off], G: data[off+1], B: data[off+2]})
				}
			}
			rxCh <- rxPkt{devIdx: devIdx, pktID: pktID, leds: parsed}
		}
	}()

	// AuraSync is OFF (syncColor == nil), so UpdateKeyboardLEDs must ONLY update keyboard (idx 0), NOT motherboard (idx 1)
	if err := client.UpdateKeyboardLEDs([]colorutil.RGB{{R: 10, G: 20, B: 30}, {R: 40, G: 50, B: 60}}, nil); err != nil {
		t.Fatalf("UpdateKeyboardLEDs failed: %v", err)
	}
	// UpdateMouseLEDs streams a spatial gradient across all 4 mouse LEDs (idx 2) independently of AuraSync
	gradIn := []colorutil.RGB{{R: 255, G: 0, B: 0}, {R: 0, G: 0, B: 255}}
	if err := client.UpdateMouseLEDs(gradIn, colorutil.RGB{R: 128, G: 0, B: 128}, false); err != nil {
		t.Fatalf("UpdateMouseLEDs failed: %v", err)
	}

	pKB := <-rxCh
	pMouse := <-rxCh
	if pKB.devIdx != 0 || len(pKB.leds) != 2 {
		t.Fatalf("expected keyboard packet on devIdx 0 with 2 LEDs, got %+v", pKB)
	}
	if pMouse.devIdx != 2 || len(pMouse.leds) != 4 {
		t.Fatalf("expected mouse packet on devIdx 2 with 4 resampled LEDs, got %+v", pMouse)
	}
	if pMouse.leds[0] != (colorutil.RGB{R: 255, G: 0, B: 0}) || pMouse.leds[3] != (colorutil.RGB{R: 0, G: 0, B: 255}) || pMouse.leds[1] == pMouse.leds[0] {
		t.Fatalf("expected smooth spatial gradient across 4 mouse LEDs, got %+v", pMouse.leds)
	}
}
