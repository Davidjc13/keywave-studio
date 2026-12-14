package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func makeTestKeyboard(rows, cols int, labels map[[2]int]string) KeyboardInfo {
	cells := make([]KeyCell, 0, rows*cols)
	led := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			lbl := labels[[2]int{r, c}]
			cells = append(cells, KeyCell{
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
	return KeyboardInfo{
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
	er := NewEffectRenderer(6, 10)
	er.idleBlend = 0

	cfg := DefaultConfig()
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
	audio := AudioSnapshot{
		Bands:      bands,
		Peaks:      peaks,
		BassWave:   bass,
		Wave:       make([]float64, 10),
		BassEnergy: 0.8,
	}

	leds, _, _ := er.RenderFrame(cfg, kb, audio, TelemetrySnapshot{}, nil, 1.0)
	if len(leds) != 60 {
		t.Fatalf("expected 60 LEDs, got %d", len(leds))
	}

	wantLine := RGB{0x00, 0xFF, 0x88}
	wantBg := RGB{0x10, 0x20, 0x30}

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
	er := NewEffectRenderer(6, 8)
	er.idleBlend = 0

	cfg := DefaultConfig()
	cfg.Mode = "music"
	cfg.WaveStyle = "osc"
	cfg.WaveColorMode = "custom"
	cfg.WaveLineHex = "#FFFFFF"
	cfg.WaveBgHex = "#000000"
	cfg.Brightness = 100
	cfg.IdleStandby = false

	// Flat zero wave sits at midRow = 2.5 (between Row 2 and Row 3)
	audio := AudioSnapshot{
		Bands: make([]float64, 8),
		Peaks: make([]float64, 8),
		Wave:  make([]float64, 8),
	}
	leds, _, _ := er.RenderFrame(cfg, kb, audio, TelemetrySnapshot{}, nil, 1.0)
	for _, cell := range kb.Cells {
		got := leds[cell.LED]
		if cell.Row == 2 || cell.Row == 3 {
			if got.R == 0 {
				t.Fatalf("expected center rows 2 and 3 to glow on zero wave, got %+v at row %d", got, cell.Row)
			}
		} else if got != (RGB{0, 0, 0}) {
			t.Fatalf("expected outer row %d to remain black #000000, got %+v", cell.Row, got)
		}
	}

	// Steep step from -1.0 at col 2 to +1.0 at col 3 should connect intermediate rows without gaps
	audio.Wave[2] = -1.0
	audio.Wave[3] = 1.0
	leds, _, _ = er.RenderFrame(cfg, kb, audio, TelemetrySnapshot{}, nil, 1.0)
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

func TestCustomGamePresetsAndCustomBackdrop(t *testing.T) {
	kb := makeTestKeyboard(2, 4, map[[2]int]string{
		{0, 0}: "ESC",
		{0, 1}: "W",
		{1, 0}: "A",
		{1, 1}: "S",
		{1, 2}: "D",
	})
	orgb := NewOpenRGBClient()
	orgb.info = kb

	d := &StudioDaemon{
		cfg:      DefaultConfig(),
		orgb:     orgb,
		ambi:     &AmbilightSampler{},
		renderer: NewEffectRenderer(2, 4),
		subs:     make(map[chan []byte]struct{}),
	}

	// Paint W (#FF0044) and enable pure black Game BG
	d.cfg.CustomKeys[1] = "#FF0044"
	d.cfg.CustomUseBg = true
	d.cfg.CustomBgHex = "#000000"

	post := func(handler http.HandlerFunc, payload any) StudioConfig {
		t.Helper()
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
		}
		var out StudioConfig
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		return out
	}

	// Save custom game preset "Valorant"
	cfg := post(d.handleGamePreset, map[string]any{"action": "save", "name": "Valorant"})
	if len(cfg.GamePresets) != 1 || cfg.GamePresets[0].ID != "valorant" {
		t.Fatalf("expected saved game preset 'valorant', got %+v", cfg.GamePresets)
	}
	if cfg.ActiveGamePreset != "valorant" {
		t.Fatalf("expected active_game_preset='valorant', got %q", cfg.ActiveGamePreset)
	}

	// Switch to built-in FPS template
	cfg = post(d.handleGamePreset, map[string]any{"action": "load", "name": "fps"})
	if cfg.ActiveGamePreset != "tpl:fps" || cfg.CustomKeys[1] != "#F43F5E" {
		t.Fatalf("expected built-in fps preset active, got active=%q keys=%v", cfg.ActiveGamePreset, cfg.CustomKeys)
	}

	// Reload "Valorant" and verify custom key + black backdrop rendering
	cfg = post(d.handleGamePreset, map[string]any{"action": "load", "name": "Valorant"})
	if cfg.CustomKeys[1] != "#FF0044" || !cfg.CustomUseBg || cfg.CustomBgHex != "#000000" {
		t.Fatalf("unexpected reloaded preset state: %+v", cfg)
	}

	leds, _, _ := d.renderer.RenderFrame(cfg, kb, AudioSnapshot{}, TelemetrySnapshot{}, nil, 0)
	if leds[1] != (RGB{0xFF, 0x00, 0x44}) {
		t.Fatalf("expected W key LED=1 to be #FF0044, got %+v", leds[1])
	}
	if leds[0] != (RGB{0, 0, 0}) {
		t.Fatalf("expected unpainted ESC key LED=0 to be #000000, got %+v", leds[0])
	}

	// Delete "Valorant"
	cfg = post(d.handleGamePreset, map[string]any{"action": "delete", "id": "valorant"})
	if len(cfg.GamePresets) != 0 || cfg.ActiveGamePreset != "" {
		t.Fatalf("expected preset deleted, got %+v active=%q", cfg.GamePresets, cfg.ActiveGamePreset)
	}
}

func TestLegacyConfigNormalization(t *testing.T) {
	legacyJSON := `{"mode":"music","palette":"sunset-twilight","brightness":90}`
	cfg := DefaultConfig()
	cfg.WaveStyle = ""
	cfg.WaveColorMode = ""
	cfg.WaveLineHex = ""
	cfg.WaveBgHex = ""
	cfg.GamePresets = nil
	if err := json.Unmarshal([]byte(legacyJSON), &cfg); err != nil {
		t.Fatal(err)
	}
	normalizeConfig(&cfg)
	if cfg.WaveStyle != "area" || cfg.WaveColorMode != "palette" || cfg.WaveLineHex != "#38BDF8" || cfg.WaveBgHex != "#000000" || cfg.GamePresets == nil {
		t.Fatalf("unexpected normalized config: %+v", cfg)
	}
}
