package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/ambilight"
	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
	"github.com/Davidjc13/keywave-studio/internal/devices/w669"
	"github.com/Davidjc13/keywave-studio/internal/effects"
	"github.com/Davidjc13/keywave-studio/internal/platform"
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

func TestDaemonHealthAndStateAPI(t *testing.T) {
	d := &Daemon{
		cfg:  config.Default(),
		orgb: openrgb.NewClient(),
		subs: make(map[chan []byte]struct{}),
	}
	handler := d.Handler()

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", `"ui":"pure-go-gio"`},
		{"/api/state", `"palettes"`},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned HTTP %d", tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("GET %s body missing %q", tc.path, tc.want)
		}
	}
}

func TestAudioSourceConfigSelectionAndResetToAuto(t *testing.T) {
	d := &Daemon{
		cfg:   config.Default(),
		orgb:  openrgb.NewClient(),
		audio: audio.NewEngine(8),
		subs:  make(map[chan []byte]struct{}),
	}

	b, _ := json.Marshal(map[string]any{
		"audio_source":      "{0.0.0.00000000}.{bt-guid}",
		"audio_source_name": "Headphones (WH-1000XM5 Stereo)",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewReader(b))
	rec := httptest.NewRecorder()
	d.handleConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/config HTTP %d: %s", rec.Code, rec.Body.String())
	}
	gotSrc, gotName := d.audio.PreferredSourceInfo()
	if gotSrc != "{0.0.0.00000000}.{bt-guid}" || gotName != "Headphones (WH-1000XM5 Stereo)" {
		t.Fatalf("expected preferred audio source & name set, got src=%q name=%q", gotSrc, gotName)
	}

	reqRef := httptest.NewRequest(http.MethodPost, "/api/audio-refresh", nil)
	recRef := httptest.NewRecorder()
	d.handleAudioRefresh(recRef, reqRef)
	if recRef.Code != http.StatusOK {
		t.Fatalf("POST /api/audio-refresh HTTP %d", recRef.Code)
	}

	b2, _ := json.Marshal(map[string]any{"audio_source": "auto"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewReader(b2))
	rec2 := httptest.NewRecorder()
	d.handleConfig(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /api/config auto HTTP %d: %s", rec2.Code, rec2.Body.String())
	}
	if got := d.audio.PreferredSource(); got != "" || d.cfg.AudioSource != "" {
		t.Fatalf("expected auto audio_source normalized to empty string, got pref=%q cfg=%q", got, d.cfg.AudioSource)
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
	orgb := openrgb.NewClient()
	orgb.SetInfoForTest(kb)

	d := &Daemon{
		cfg:      config.Default(),
		orgb:     orgb,
		ambi:     &ambilight.Sampler{},
		renderer: effects.NewRenderer(2, 4),
		subs:     make(map[chan []byte]struct{}),
	}

	// Paint W (#FF0044) and enable pure black Game BG
	d.cfg.CustomKeys[1] = "#FF0044"
	d.cfg.CustomUseBg = true
	d.cfg.CustomBgHex = "#000000"

	post := func(handler http.HandlerFunc, payload any) config.StudioConfig {
		t.Helper()
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
		}
		var out config.StudioConfig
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

	leds, _, _ := d.renderer.RenderFrame(cfg, kb, audio.Snapshot{}, telemetry.Snapshot{}, nil, 0)
	if leds[1] != (colorutil.RGB{R: 0xFF, G: 0x00, B: 0x44}) {
		t.Fatalf("expected W key LED=1 to be #FF0044, got %+v", leds[1])
	}
	if leds[0] != (colorutil.RGB{R: 0, G: 0, B: 0}) {
		t.Fatalf("expected unpainted ESC key LED=0 to be #000000, got %+v", leds[0])
	}

	// Delete "Valorant"
	cfg = post(d.handleGamePreset, map[string]any{"action": "delete", "id": "valorant"})
	if len(cfg.GamePresets) != 0 || cfg.ActiveGamePreset != "" {
		t.Fatalf("expected preset deleted, got %+v active=%q", cfg.GamePresets, cfg.ActiveGamePreset)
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
					devIdx, pktID, payload, rerr := openrgb.RecvPacketTimeout(c, 5*time.Second)
					if rerr != nil {
						return
					}
					switch pktID {
					case openrgb.PktSetClientName:
						// no response
					case openrgb.PktRequestProtocolVersion:
						clientProto := uint32(4)
						if len(payload) >= 4 {
							clientProto = binary.LittleEndian.Uint32(payload)
						}
						srvProto := min(uint32(5), clientProto)
						rsp := make([]byte, 4)
						binary.LittleEndian.PutUint32(rsp, srvProto)
						_ = openrgb.SendPacket(c, 0, openrgb.PktRequestProtocolVersion, rsp)
					case openrgb.PktRequestControllerCount:
						mu.Lock()
						cnt := uint32(len(controllers))
						mu.Unlock()
						rsp := make([]byte, 4)
						binary.LittleEndian.PutUint32(rsp, cnt)
						_ = openrgb.SendPacket(c, 0, openrgb.PktRequestControllerCount, rsp)
					case openrgb.PktRequestControllerData:
						mu.Lock()
						var data []byte
						if int(devIdx) < len(controllers) {
							data = controllers[devIdx]
						}
						mu.Unlock()
						_ = openrgb.SendPacket(c, devIdx, openrgb.PktRequestControllerData, data)
					case openrgb.PktSetCustomMode:
						mu.Lock()
						directModesSet[devIdx]++
						mu.Unlock()
					case openrgb.PktRequestRescanDevices:
						mu.Lock()
						rescanCount++
						if nextScanControllers != nil {
							controllers = nextScanControllers
							nextScanControllers = nil
						}
						mu.Unlock()
						// Simulate OpenRGB clearing and re-populating device list
						_ = openrgb.SendPacket(c, 0, openrgb.PktDeviceListUpdated, nil)
						time.Sleep(40 * time.Millisecond)
						_ = openrgb.SendPacket(c, 0, openrgb.PktDeviceListUpdated, nil)
					}
				}
			}(conn)
		}
	}()

	d := &Daemon{
		cfg:      config.Default(),
		orgb:     openrgb.NewClient(),
		ambi:     &ambilight.Sampler{},
		renderer: effects.NewRenderer(1, 5),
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
	effects.ApplyKeyTemplate(&d.cfg, "fps", kb)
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

	// 3. Verify ReadHIDFingerprint determinism on host OS
	fp1, c1 := platform.ReadHIDFingerprint()
	fp2, c2 := platform.ReadHIDFingerprint()
	if fp1 != fp2 || c1 != c2 {
		t.Fatalf("expected deterministic HID fingerprint across consecutive reads, got %d vs %d", c1, c2)
	}
}

func TestW669PreferredOverOpenRGBNonKeyboardFallback(t *testing.T) {
	orgb := openrgb.NewClient()
	orgb.SetInfoForTest(openrgb.KeyboardInfo{
		DevIdx:      0,
		Name:        "ASUS TUF GAMING A620M-PLUS",
		NumLEDs:     1,
		Rows:        1,
		Cols:        1,
		HasDirect:   true,
		HasKeyboard: false,
		Connected:   true,
		Keyboards: []openrgb.DeviceSummary{
			{DevIdx: 0, Name: "ASUS TUF GAMING A620M-PLUS", NumLEDs: 1, Rows: 1, Cols: 1, HasDirect: true},
		},
	})

	id := w669.ParseIdentity("W669,34,KB,FR,7388USHEXYXREHJARGB,V3.13.04", "", "Gaming Keyboard")
	wKBInfo, _, _ := w669.BuildKeyboardLayout(id)
	wDrv := &w669.Driver{}
	wDrv.SetInfoForTest(wKBInfo)

	d := &Daemon{
		cfg:    config.Default(),
		orgb:   orgb,
		w669KB: wDrv,
		subs:   make(map[chan []byte]struct{}),
	}

	kb, usingW669 := d.activeKeyboardInfo()
	if !usingW669 || !kb.HasKeyboard || kb.NumLEDs != 87 {
		t.Fatalf("expected W669 87-key TKL selected over motherboard fallback, got usingW669=%v kb=%+v", usingW669, kb)
	}
	if len(kb.Keyboards) != 2 {
		t.Fatalf("expected merged keyboard list of 2 devices, got %+v", kb.Keyboards)
	}
	if len(kb.SyncDevices) != 1 || kb.SyncDevices[0] != "ASUS TUF GAMING A620M-PLUS" {
		t.Fatalf("expected motherboard exposed in SyncDevices, got %v", kb.SyncDevices)
	}
}
