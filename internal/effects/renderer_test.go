package effects

import (
	"testing"

	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
	"github.com/Davidjc13/keywave-studio/internal/telemetry"
)

func makeTestKeyboard(rows, cols int, labels map[[2]int]string) openrgb.KeyboardInfo {
	cells := make([]openrgb.KeyCell, 0, rows*cols)
	led := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			lbl := labels[[2]int{r, c}]
			cells = append(cells, openrgb.KeyCell{
				Row:     r,
				Col:     c,
				RowSpan: 1,
				ColSpan: 1,
				LED:     led,
				Label:   lbl,
				Span:    []int{c},
			})
			led++
		}
	}
	return openrgb.KeyboardInfo{
		Name:      "Test Matrix KB",
		NumLEDs:   rows * cols,
		Rows:      rows,
		Cols:      cols,
		HasDirect: true,
		Cells:     cells,
		Connected: true,
	}
}

func TestMusicWaveLineNoAreaFill(t *testing.T) {
	kb := makeTestKeyboard(6, 10, nil)
	er := NewRenderer(6, 10)
	er.idleBlend = 0

	cfg := config.Default()
	cfg.Mode = "music"
	cfg.WaveStyle = "line"
	cfg.WaveColorMode = "custom"
	cfg.WaveLineHex = "#00FF88"
	cfg.WaveBgHex = "#102030"
	cfg.Brightness = 100
	cfg.IdleStandby = false

	bands := make([]float64, 10)
	peaks := make([]float64, 10)
	bass := make([]float64, 10)
	for i := range bands {
		bands[i] = 0.8 // y = 0.8 * 5 = 4.0 -> rowFromBottom = 4 -> cell.Row = 1
		peaks[i] = 1.0
		bass[i] = 1.0
	}
	audioSnap := audio.Snapshot{
		Bands:      bands,
		Peaks:      peaks,
		BassWave:   bass,
		Wave:       make([]float64, 10),
		BassEnergy: 0.8,
	}

	leds, _, _ := er.RenderFrame(cfg, kb, audioSnap, telemetry.Snapshot{}, nil, 1.0)
	if len(leds) != 60 {
		t.Fatalf("expected 60 LEDs, got %d", len(leds))
	}

	wantLine := colorutil.RGB{R: 0x00, G: 0xFF, B: 0x88}
	wantBg := colorutil.RGB{R: 0x10, G: 0x20, B: 0x30}

	for _, cell := range kb.Cells {
		got := leds[cell.LED]
		if cell.Row == 1 {
			if got != wantLine {
				t.Fatalf("row %d col %d: expected exact line color %+v, got %+v", cell.Row, cell.Col, wantLine, got)
			}
		} else {
			if got != wantBg {
				t.Fatalf("row %d col %d: expected exact bg color %+v (no area fill / peak / bass bleed), got %+v", cell.Row, cell.Col, wantBg, got)
			}
		}
	}
}

func TestMusicWaveOscilloscopeCenterAndSteepSlope(t *testing.T) {
	kb := makeTestKeyboard(6, 8, nil)
	er := NewRenderer(6, 8)
	er.idleBlend = 0

	cfg := config.Default()
	cfg.Mode = "music"
	cfg.WaveStyle = "osc"
	cfg.WaveColorMode = "custom"
	cfg.WaveLineHex = "#FFFFFF"
	cfg.WaveBgHex = "#000000"
	cfg.Brightness = 100
	cfg.IdleStandby = false

	// Flat zero wave sits at midRow = 2.5 (between Row 2 and Row 3)
	audioSnap := audio.Snapshot{
		Bands: make([]float64, 8),
		Peaks: make([]float64, 8),
		Wave:  make([]float64, 8),
	}
	leds, _, _ := er.RenderFrame(cfg, kb, audioSnap, telemetry.Snapshot{}, nil, 1.0)
	for _, cell := range kb.Cells {
		got := leds[cell.LED]
		if cell.Row == 2 || cell.Row == 3 {
			if got.R == 0 {
				t.Fatalf("expected center rows 2 and 3 to glow on zero wave, got %+v at row %d", got, cell.Row)
			}
		} else if got != (colorutil.RGB{R: 0, G: 0, B: 0}) {
			t.Fatalf("expected outer row %d to remain black #000000, got %+v", cell.Row, got)
		}
	}

	// Steep step from -1.0 at col 2 to +1.0 at col 3 should connect intermediate rows without gaps
	audioSnap.Wave[2] = -1.0
	audioSnap.Wave[3] = 1.0
	leds, _, _ = er.RenderFrame(cfg, kb, audioSnap, telemetry.Snapshot{}, nil, 1.0)
	// Col 2 spans from y=0 (Row 5) up to midpoint y=2.5 (Row 3); Col 3 spans from y=2.5 (Row 2) up to y=5 (Row 0)
	for _, r := range []int{3, 4, 5} {
		idx := r*8 + 2
		if leds[idx].R == 0 {
			t.Fatalf("expected connected slope in col 2 at row %d to be lit, got black", r)
		}
	}
	for _, r := range []int{0, 1, 2} {
		idx := r*8 + 3
		if leds[idx].R == 0 {
			t.Fatalf("expected connected slope in col 3 at row %d to be lit, got black", r)
		}
	}
}

func TestMouseWaveStylesAndSilenceStandby(t *testing.T) {
	er := NewRenderer(6, 21)
	er.mouseIdleBlend = 0

	cfg := config.Default()
	cfg.Mode = "custom" // Even while keyboard is in Per-Key Game Paint, Mouse Music Wave reacts to audio!
	cfg.MouseEnabled = true
	cfg.MouseStyle = "spectrum"
	cfg.Primary = "#7C3AED"
	cfg.Secondary = "#F43F5E"
	cfg.Accent = "#F5A93B"
	cfg.RestingHex = "#22D3EE"
	cfg.Brightness = 100
	cfg.IdleStandby = false

	bands := []float64{0.9, 0.8, 0.6, 0.5, 0.4, 0.7, 0.85, 0.95}
	audioSnap := audio.Snapshot{
		Bands:      bands,
		BassEnergy: 0.85,
		SilentSecs: 0,
	}

	// 1. Spectrum Gradient Wave produces a multi-color spatial gradient across the 8 mouse zones
	zones, hwCol, parked := er.RenderMouseFrame(cfg, 8, nil, colorutil.RGB{}, audioSnap, telemetry.Snapshot{}, 0.25)
	if parked || len(zones) != 8 {
		t.Fatalf("expected 8 unparked zones, got len=%d parked=%v", len(zones), parked)
	}
	if zones[0] == zones[3] && zones[3] == zones[7] {
		t.Fatalf("expected distinct spatial gradient colors across mouse zones, got uniform %+v", zones[0])
	}
	if hwCol == (colorutil.RGB{}) {
		t.Fatalf("expected non-black dominant hardware color, got %+v", hwCol)
	}

	// 2. VU Level Fill lights lower zones while keeping upper zones at custom black BG (#000000)
	cfg.MouseStyle = "vu"
	cfg.WaveColorMode = "custom"
	cfg.WaveLineHex = "#00FFAA"
	cfg.WaveBgHex = "#000000"
	er.mousePeak = 0
	halfAudio := audio.Snapshot{
		Bands:      []float64{0.45, 0.45, 0.45, 0.45, 0.45, 0.45},
		BassEnergy: 0.45,
	}
	vuZones, _, _ := er.RenderMouseFrame(cfg, 8, nil, colorutil.RGB{}, halfAudio, telemetry.Snapshot{}, 0.5)
	if vuZones[0] != (colorutil.RGB{R: 0x00, G: 0xFF, B: 0xAA}) {
		t.Fatalf("expected bottom mouse VU zone 0 lit to #00FFAA, got %+v", vuZones[0])
	}
	if vuZones[7] != (colorutil.RGB{R: 0, G: 0, B: 0}) {
		t.Fatalf("expected top mouse VU zone 7 unlit (#000000) at 45%% level, got %+v", vuZones[7])
	}

	// 3. Beat Gradient Pulse concentrates peak intensity in center zones (3,4) vs outer tips (0,7)
	cfg.MouseStyle = "pulse"
	er.mousePulse = 0
	pulseZones, _, _ := er.RenderMouseFrame(cfg, 8, nil, colorutil.RGB{}, audio.Snapshot{BassEnergy: 0.75}, telemetry.Snapshot{}, 1.0)
	if pulseZones[3].G <= pulseZones[0].G {
		t.Fatalf("expected center palm zone 3 (%+v) brighter than outer tip zone 0 (%+v)", pulseZones[3], pulseZones[0])
	}

	// 4. Follow Keyboard mirrors active keyboard LED gradient in non-music modes
	cfg.MouseStyle = "follow"
	cfg.Mode = "gradient"
	kbLEDs := []colorutil.RGB{
		{R: 255, G: 0, B: 0},
		{R: 0, G: 255, B: 0},
		{R: 0, G: 0, B: 255},
	}
	followZones, followHW, _ := er.RenderMouseFrame(cfg, 3, kbLEDs, colorutil.RGB{R: 10, G: 20, B: 30}, audio.Snapshot{}, telemetry.Snapshot{}, 1.0)
	if followZones[0] != kbLEDs[0] || followZones[2] != kbLEDs[2] || followHW != (colorutil.RGB{R: 10, G: 20, B: 30}) {
		t.Fatalf("expected follow mode to mirror keyboard LEDs, got zones=%+v hw=%+v", followZones, followHW)
	}

	// 5. Silence Standby smoothly parks mouse to RestingHex
	cfg.MouseStyle = "spectrum"
	cfg.IdleStandby = true
	er.mouseIdleBlend = 1.0
	silentZones, silentHW, silentParked := er.RenderMouseFrame(cfg, 8, nil, colorutil.RGB{}, audio.Snapshot{SilentSecs: 5.0}, telemetry.Snapshot{}, 2.0)
	wantRest := colorutil.RGB{R: 0x22, G: 0xD3, B: 0xEE}
	if !silentParked || silentHW != wantRest || silentZones[0] != wantRest || silentZones[7] != wantRest {
		t.Fatalf("expected mouse parked to RestingHex %+v, got parked=%v hw=%+v z0=%+v", wantRest, silentParked, silentHW, silentZones[0])
	}
}

func TestMouseColorSyncVsCustomColors(t *testing.T) {
	er := NewRenderer(6, 21)
	er.mouseIdleBlend = 0

	cfg := config.Default()
	cfg.Mode = "music"
	cfg.MouseEnabled = true
	cfg.MouseStyle = "vu"
	cfg.IdleStandby = false
	cfg.Brightness = 100
	cfg.BgDim = 0

	// Keyboard has pure Red palette (#FF0000), Mouse custom has pure Green (#00FF00) + pure Blue BG (#000033)
	cfg.Primary = "#FF0000"
	cfg.Secondary = "#FF0000"
	cfg.Accent = "#FF0000"

	cfg.MousePrimary = "#00FF00"
	cfg.MouseSecondary = "#00FF00"
	cfg.MouseAccent = "#00FF00"
	cfg.MouseBgHex = "#000033"

	audioSnap := audio.Snapshot{
		Bands:      []float64{0.5, 0.5, 0.5, 0.5},
		BassEnergy: 0.5,
	}

	// 1. In "sync" mode, mouse uses keyboard's Red palette
	cfg.MouseColorMode = "sync"
	er.mousePeak = 0
	syncZones, syncHW, _ := er.RenderMouseFrame(cfg, 8, nil, colorutil.RGB{}, audioSnap, telemetry.Snapshot{}, 0.5)
	if syncZones[0].R != 255 || syncZones[0].G != 0 || syncHW.R == 0 {
		t.Fatalf("expected 'sync' mouse mode to match keyboard Red palette, got z0=%+v hw=%+v", syncZones[0], syncHW)
	}

	// 2. In "custom" mode, mouse uses its own Green stops + #000033 BG even if keyboard WaveColorMode is custom Red
	cfg.MouseColorMode = "custom"
	cfg.WaveColorMode = "custom"
	cfg.WaveLineHex = "#FF0000"
	cfg.WaveBgHex = "#220000"
	er.mousePeak = 0
	custZones, custHW, _ := er.RenderMouseFrame(cfg, 8, nil, colorutil.RGB{}, audioSnap, telemetry.Snapshot{}, 0.5)
	if custZones[0] != (colorutil.RGB{R: 0x00, G: 0xFF, B: 0x00}) {
		t.Fatalf("expected 'custom' mouse mode zone 0 to be #00FF00 (ignoring keyboard red), got %+v", custZones[0])
	}
	if custZones[7] != (colorutil.RGB{R: 0x00, G: 0x00, B: 0x33}) {
		t.Fatalf("expected 'custom' mouse mode unlit zone 7 to use MouseBgHex #000033, got %+v", custZones[7])
	}
	if custHW.G == 0 || custHW.R != 0 {
		t.Fatalf("expected 'custom' mouse hardware color to be green-dominant, got %+v", custHW)
	}

	// 3. Custom mouse colors must NOT hijack keyboard RenderFrame colors
	kb := makeTestKeyboard(2, 4, nil)
	cfg.Mode = "static"
	cfg.WaveColorMode = "palette"
	kbLEDs, _, _ := er.RenderFrame(cfg, kb, audioSnap, telemetry.Snapshot{}, nil, 0.5)
	if kbLEDs[0] != (colorutil.RGB{R: 0xFF, G: 0x00, B: 0x00}) {
		t.Fatalf("expected keyboard static color to stay Red (#FF0000) when mouse_color_mode=custom, got %+v", kbLEDs[0])
	}
}

func TestKeyboardBeatPulseModeAndWaveStyle(t *testing.T) {
	kb := makeTestKeyboard(5, 15, nil)
	er := NewRenderer(5, 15)
	er.idleBlend = 0

	cfg := config.Default()
	cfg.Mode = "pulse"
	cfg.WaveColorMode = "custom"
	cfg.WaveLineHex = "#00FFAA"
	cfg.WaveBgHex = "#000000"
	cfg.Brightness = 100
	cfg.IdleStandby = false

	// 1. Strong bass hit concentrates peak pulse intensity in center keys (row 2, col 7) vs outer corner (row 0, col 0)
	beatAudio := audio.Snapshot{
		Bands:      []float64{0.85, 0.80, 0.75, 0.30, 0.20, 0.15},
		BassEnergy: 0.85,
		SilentSecs: 0,
	}
	leds, syncCol, parked := er.RenderFrame(cfg, kb, beatAudio, telemetry.Snapshot{}, nil, 1.0)
	if parked || len(leds) != 5*15 {
		t.Fatalf("expected 75 unparked LEDs, got len=%d parked=%v", len(leds), parked)
	}
	centerIdx := 2*15 + 7
	cornerIdx := 0
	if leds[centerIdx].G <= leds[cornerIdx].G || leds[centerIdx].G == 0 {
		t.Fatalf("expected center key (%+v) brighter than corner key (%+v) on beat hit", leds[centerIdx], leds[cornerIdx])
	}
	if syncCol.G == 0 {
		t.Fatalf("expected non-zero AuraSync color on beat hit, got %+v", syncCol)
	}

	// 2. Also activates via Mode="music" + WaveStyle="pulse" and expands shockwave ring outward as core decays
	cfg.Mode = "music"
	cfg.WaveStyle = "pulse"
	prevCornerG := leds[cornerIdx].G
	maxCornerG := prevCornerG
	for step := 0; step < 12; step++ {
		leds, _, _ = er.RenderFrame(cfg, kb, audio.Snapshot{}, telemetry.Snapshot{}, nil, 1.1+float64(step)*0.033)
		if leds[cornerIdx].G > maxCornerG {
			maxCornerG = leds[cornerIdx].G
		}
	}
	if maxCornerG <= prevCornerG {
		t.Fatalf("expected outward shockwave ring to brighten outer corner above initial %d during decay, max=%d", prevCornerG, maxCornerG)
	}

	// 3. Mouse 'follow' (Mirror KB) mirrors Beat Pulse when keyboard is in pulse mode
	cfg.Mode = "pulse"
	cfg.MouseEnabled = true
	cfg.MouseStyle = "follow"
	er.mouseIdleBlend = 0
	er.mousePulse = 0
	mZones, _, _ := er.RenderMouseFrame(cfg, 8, leds, syncCol, beatAudio, telemetry.Snapshot{}, 1.5)
	if mZones[3].G <= mZones[0].G {
		t.Fatalf("expected mouse 'follow' mode to mirror Beat Pulse (center %+v > outer %+v)", mZones[3], mZones[0])
	}

	// 4. Silence Standby parks keyboard Beat Pulse cleanly to RestingHex (0 USB packets/sec)
	cfg.IdleStandby = true
	cfg.RestingHex = "#22D3EE"
	er.idleBlend = 1.0
	restLEDs, restSync, restParked := er.RenderFrame(cfg, kb, audio.Snapshot{SilentSecs: 5.0}, telemetry.Snapshot{}, nil, 3.0)
	wantRest := colorutil.RGB{R: 0x22, G: 0xD3, B: 0xEE}
	if !restParked || restSync != wantRest || restLEDs[centerIdx] != wantRest || restLEDs[cornerIdx] != wantRest {
		t.Fatalf("expected keyboard pulse parked to RestingHex %+v, got parked=%v sync=%+v center=%+v", wantRest, restParked, restSync, restLEDs[centerIdx])
	}
}
