package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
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

func appendORGBTestStr(buf []byte, s string) []byte {
	var hdr [2]byte
	binary.LittleEndian.PutUint16(hdr[:], uint16(len(s)+1))
	buf = append(buf, hdr[:]...)
	buf = append(buf, s...)
	buf = append(buf, 0)
	return buf
}

func encodeMockORGBController(devType int32, name string, ledNames []string) []byte {
	var b []byte
	b = append(b, 0, 0, 0, 0) // total size placeholder
	var u4 [4]byte
	var u2 [2]byte
	binary.LittleEndian.PutUint32(u4[:], uint32(devType))
	b = append(b, u4[:]...)
	b = appendORGBTestStr(b, name)
	for i := 0; i < 5; i++ {
		b = appendORGBTestStr(b, "")
	}

	// 1 mode: "Direct"
	binary.LittleEndian.PutUint16(u2[:], 1)
	b = append(b, u2[:]...)
	b = append(b, 0, 0, 0, 0) // active mode
	b = appendORGBTestStr(b, "Direct")
	b = append(b, make([]byte, 48)...) // mode meta
	b = append(b, 0, 0)                // 0 mode colors

	// 1 matrix zone (1 x len(ledNames))
	binary.LittleEndian.PutUint16(u2[:], 1)
	b = append(b, u2[:]...)
	b = appendORGBTestStr(b, "Keyboard")
	b = append(b, make([]byte, 16)...)
	n := len(ledNames)
	matLen := 8 + n*4
	binary.LittleEndian.PutUint16(u2[:], uint16(matLen))
	b = append(b, u2[:]...)
	binary.LittleEndian.PutUint32(u4[:], 1)
	b = append(b, u4[:]...)
	binary.LittleEndian.PutUint32(u4[:], uint32(n))
	b = append(b, u4[:]...)
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint32(u4[:], uint32(i))
		b = append(b, u4[:]...)
	}
	b = append(b, 0, 0) // 0 segments (proto v4)

	// LEDs
	binary.LittleEndian.PutUint16(u2[:], uint16(n))
	b = append(b, u2[:]...)
	for _, ln := range ledNames {
		b = appendORGBTestStr(b, ln)
		b = append(b, 0, 0, 0, 0)
	}

	binary.LittleEndian.PutUint32(b[0:4], uint32(len(b)))
	return b
}

func TestOpenRGBRescanReplugAndNewKeyboardHotplug(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("loopback listen unavailable in sandbox: %v", err)
	}
	defer ln.Close()

	var mu sync.Mutex
	controllers := [][]byte{
		encodeMockORGBController(0, "AsusTek AURA Motherboard", []string{"Zone 1"}),
		encodeMockORGBController(5, "Logitech G512 RGB Keyboard", []string{"Key: ESC", "Key: W", "Key: A", "Key: S", "Key: D"}),
	}
	var nextScanControllers [][]byte
	rescanCount := 0
	directModesSet := map[uint32]int{}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				for {
					devIdx, pktID, payload, rerr := recvPktTimeout(c, 5*time.Second)
					if rerr != nil {
						return
					}
					switch pktID {
					case orgbPktSetClientName:
						// no response
					case orgbPktRequestProtocolVersion:
						clientProto := uint32(4)
						if len(payload) >= 4 {
							clientProto = binary.LittleEndian.Uint32(payload)
						}
						srvProto := min(uint32(5), clientProto)
						rsp := make([]byte, 4)
						binary.LittleEndian.PutUint32(rsp, srvProto)
						_ = sendPkt(c, 0, orgbPktRequestProtocolVersion, rsp)
					case orgbPktRequestControllerCount:
						mu.Lock()
						cnt := uint32(len(controllers))
						mu.Unlock()
						rsp := make([]byte, 4)
						binary.LittleEndian.PutUint32(rsp, cnt)
						_ = sendPkt(c, 0, orgbPktRequestControllerCount, rsp)
					case orgbPktRequestControllerData:
						mu.Lock()
						var data []byte
						if int(devIdx) < len(controllers) {
							data = controllers[devIdx]
						}
						mu.Unlock()
						_ = sendPkt(c, devIdx, orgbPktRequestControllerData, data)
					case orgbPktSetCustomMode:
						mu.Lock()
						directModesSet[devIdx]++
						mu.Unlock()
					case orgbPktRequestRescanDevices:
						mu.Lock()
						rescanCount++
						if nextScanControllers != nil {
							controllers = nextScanControllers
							nextScanControllers = nil
						}
						mu.Unlock()
						// Simulate OpenRGB clearing and re-populating device list
						_ = sendPkt(c, 0, orgbPktDeviceListUpdated, nil)
						time.Sleep(40 * time.Millisecond)
						_ = sendPkt(c, 0, orgbPktDeviceListUpdated, nil)
					}
				}
			}(conn)
		}
	}()

	d := &StudioDaemon{
		cfg:      DefaultConfig(),
		orgb:     NewOpenRGBClient(),
		ambi:     &AmbilightSampler{},
		renderer: NewEffectRenderer(1, 5),
		subs:     make(map[chan []byte]struct{}),
		orgbAddr: ln.Addr().String(),
	}
	defer d.orgb.Close()

	// 1. Initial connection picks the keyboard over the motherboard and enables Direct mode
	if err := d.orgb.Connect(d.orgbAddr); err != nil {
		t.Fatalf("initial connect failed: %v", err)
	}
	kb := d.orgb.Info()
	d.onKeyboardChanged(kb)
	if !kb.Connected || !kb.HasKeyboard || kb.Name != "Logitech G512 RGB Keyboard" {
		t.Fatalf("expected Logitech G512 keyboard selected, got %+v", kb)
	}

	// Activate FPS WASD template on keyboard 1 (W is LED index 1)
	d.mu.Lock()
	d.applyKeyTemplateLocked("fps", kb)
	d.cfg.ActiveGamePreset = "tpl:fps"
	d.cfg.Mode = "custom"
	d.mu.Unlock()
	if d.cfg.CustomKeys[1] != "#F43F5E" {
		t.Fatalf("expected W at LED 1 painted on first keyboard, got %v", d.cfg.CustomKeys)
	}

	// 2. Simulate unplug + replug AND plugging in a brand-new keyboard (where W is now LED index 3!)
	mu.Lock()
	nextScanControllers = [][]byte{
		encodeMockORGBController(0, "AsusTek AURA Motherboard", []string{"Zone 1"}),
		encodeMockORGBController(5, "Logitech G512 RGB Keyboard", []string{"Key: ESC", "Key: W", "Key: A", "Key: S", "Key: D"}),
		encodeMockORGBController(5, "Keychron Q1 Pro Keyboard", []string{"Key: ESC", "Key: F1", "Key: TAB", "Key: W", "Key: A", "Key: S", "Key: D"}),
	}
	mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/rescan", nil)
	rec := httptest.NewRecorder()
	d.handleRescan(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /api/rescan, got %d: %s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	rc := rescanCount
	direct2 := directModesSet[2]
	mu.Unlock()
	if rc != 1 {
		t.Fatalf("expected OpenRGB rescan packet (140) to be processed once, got %d", rc)
	}
	if direct2 == 0 {
		t.Fatalf("expected Direct mode (1100) to be enabled on hotplugged keyboard idx=2")
	}

	kb2 := d.orgb.Info()
	if kb2.Name != "Keychron Q1 Pro Keyboard" || len(kb2.Keyboards) != 2 {
		t.Fatalf("expected newly hotplugged Keychron keyboard auto-selected with 2 keyboards listed, got %+v", kb2)
	}
	// Verify active FPS template automatically remapped W from LED 1 -> LED 3 on the new keyboard!
	if d.cfg.CustomKeys[3] != "#F43F5E" {
		t.Fatalf("expected active FPS template to remap W to LED 3 on new keyboard, got %v", d.cfg.CustomKeys)
	}

	// 3. Verify readHIDFingerprint determinism on host OS
	fp1, c1 := readHIDFingerprint()
	fp2, c2 := readHIDFingerprint()
	if fp1 != fp2 || c1 != c2 {
		t.Fatalf("expected deterministic HID fingerprint across consecutive reads, got %d vs %d", c1, c2)
	}
}
