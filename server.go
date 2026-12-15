package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed ui/index.html
var embeddedUI []byte

type StudioDaemon struct {
	mu         sync.Mutex
	rescanMu   sync.Mutex
	cfg        StudioConfig
	orgb       *OpenRGBClient
	audio      *AudioEngine
	tele       *TelemetryEngine
	ambi       *AmbilightSampler
	renderer   *EffectRenderer
	lastLEDs   []RGB
	lastSync   RGB
	lastKBName   string
	kbRev        uint64
	rescanning   bool
	unparkFrames int
	saveDirty    bool
	subsMu     sync.Mutex
	subs       map[chan []byte]struct{}
	orgbAddr   string
	listenAddr string
}

func NewStudioDaemon(orgbAddr, listenAddr string) *StudioDaemon {
	cfg := LoadConfig()
	orgb := NewOpenRGBClient()
	orgb.SetPreferredKeyboard(cfg.DeviceName)
	d := &StudioDaemon{
		cfg:        cfg,
		orgb:       orgb,
		audio:      NewAudioEngine(21),
		tele:       NewTelemetryEngine(),
		ambi:       NewAmbilightSampler(6, 21),
		renderer:   NewEffectRenderer(6, 21),
		subs:       make(map[chan []byte]struct{}),
		orgbAddr:   orgbAddr,
		listenAddr: listenAddr,
	}
	d.audio.SetParams(cfg.Sensitivity/100.0, cfg.Speed/100.0)
	d.ambi.SetActive(cfg.Mode == "ambilight")
	return d
}

func (d *StudioDaemon) broadcast(payload []byte) {
	d.subsMu.Lock()
	defer d.subsMu.Unlock()
	for ch := range d.subs {
		select {
		case ch <- payload:
		default:
		}
	}
}

func (d *StudioDaemon) Run() error {
	go d.renderLoop()
	go d.saveLoop()
	go d.hotplugLoop()

	mux := http.NewServeMux()
	mux.HandleFunc("/", d.handleIndex)
	mux.HandleFunc("/api/state", d.handleState)
	mux.HandleFunc("/api/config", d.handleConfig)
	mux.HandleFunc("/api/rescan", d.handleRescan)
	mux.HandleFunc("/api/paint", d.handlePaint)
	mux.HandleFunc("/api/game-preset", d.handleGamePreset)
	mux.HandleFunc("/api/preset", d.handlePreset)
	mux.HandleFunc("/api/cycle", d.handleCycle)
	mux.HandleFunc("/api/quit", d.handleQuit)
	mux.HandleFunc("/api/stream", d.handleStream)

	return http.ListenAndServe(d.listenAddr, mux)
}

func (d *StudioDaemon) onKeyboardChanged(kb KeyboardInfo) {
	if kb.Connected {
		if d.audio != nil {
			d.audio.SetColumns(kb.Cols)
		}
		if d.ambi != nil {
			d.ambi.SetDimensions(kb.Rows, kb.Cols)
		}
	}

	d.mu.Lock()
	prevName := d.lastKBName
	if kb.Connected {
		d.lastKBName = kb.Name
		// If user switched to a different keyboard model while a game preset is active, remap key labels automatically
		if prevName != "" && !strings.EqualFold(prevName, kb.Name) && d.cfg.ActiveGamePreset != "" {
			if strings.HasPrefix(d.cfg.ActiveGamePreset, "tpl:") {
				d.applyKeyTemplateLocked(strings.TrimPrefix(d.cfg.ActiveGamePreset, "tpl:"), kb)
			} else {
				for _, gp := range d.cfg.GamePresets {
					if gp.ID == d.cfg.ActiveGamePreset && len(gp.KeyLabels) > 0 && len(kb.Cells) > 0 {
						ck := map[int]string{}
						for _, cell := range kb.Cells {
							if col, ok := gp.KeyLabels[cell.Label]; ok {
								ck[cell.LED] = col
							}
						}
						if len(ck) > 0 {
							d.cfg.CustomKeys = ck
						}
						break
					}
				}
			}
		}
	}
	d.kbRev++
	d.unparkFrames = 20
	d.mu.Unlock()
}

// RescanDevices triggers an OpenRGB hardware bus rescan and re-initializes Direct mode on the active keyboard.
func (d *StudioDaemon) RescanDevices() (KeyboardInfo, error) {
	d.rescanMu.Lock()
	defer d.rescanMu.Unlock()

	d.mu.Lock()
	d.rescanning = true
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.rescanning = false
		d.unparkFrames = 20
		d.mu.Unlock()
	}()

	rescanErr := d.orgb.RequestRescan(d.orgbAddr)
	connErr := d.orgb.Connect(d.orgbAddr)
	if connErr != nil {
		time.Sleep(400 * time.Millisecond)
		connErr = d.orgb.Connect(d.orgbAddr)
	}
	kb := d.orgb.Info()
	d.onKeyboardChanged(kb)
	if connErr != nil {
		return kb, connErr
	}
	return kb, rescanErr
}

// hotplugLoop monitors OS USB/HID device changes (and stale deleted hidraw handles in OpenRGB)
// and automatically triggers an OpenRGB rescan once a newly plugged or re-plugged keyboard settles.
func (d *StudioDaemon) hotplugLoop() {
	baseFP, baseCount := readHIDFingerprint()

	// Catch keyboards that were already unplugged & replugged before keywave-studio started
	time.Sleep(900 * time.Millisecond)
	if openRGBHasStaleHID() {
		_, _ = d.RescanDevices()
		baseFP, baseCount = readHIDFingerprint()
	}

	if baseFP == "" {
		return
	}

	ticker := time.NewTicker(450 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		fp, count := readHIDFingerprint()
		staleHID := openRGBHasStaleHID()
		if (fp == "" || fp == baseFP) && !staleHID {
			continue
		}

		// Debounce multi-interface USB enumeration, KVM hub switching, and udev ACL rule application (~1.2s quiet window)
		stableFP := fp
		stableCount := count
		stableSince := time.Now()
		maxWait := time.Now().Add(5 * time.Second)
		for time.Now().Before(maxWait) {
			time.Sleep(300 * time.Millisecond)
			curFP, curCount := readHIDFingerprint()
			if curFP != "" && curFP != stableFP {
				stableFP = curFP
				stableCount = curCount
				stableSince = time.Now()
				continue
			}
			if time.Since(stableSince) >= 1200*time.Millisecond {
				break
			}
		}

		addedOrReplugged := stableCount >= baseCount
		hadKB := d.orgb.Info().HasKeyboard
		baseFP = stableFP
		baseCount = stableCount

		kb, _ := d.RescanDevices()

		// Retry once if a slow-booting keyboard MCU needed an extra ~2s after USB power-on before answering HID probes
		if (addedOrReplugged || hadKB) && !kb.HasKeyboard {
			aborted := false
			for i := 0; i < 5; i++ {
				time.Sleep(400 * time.Millisecond)
				if curFP, _ := readHIDFingerprint(); curFP != "" && curFP != baseFP {
					aborted = true
					break
				}
			}
			if !aborted && !d.orgb.Info().HasKeyboard {
				_, _ = d.RescanDevices()
			}
		}
	}
}

func (d *StudioDaemon) saveLoop() {
	for {
		time.Sleep(800 * time.Millisecond)
		d.mu.Lock()
		dirty := d.saveDirty
		var cfgCopy StudioConfig
		if dirty {
			cfgCopy = d.cfg
			d.saveDirty = false
		}
		d.mu.Unlock()
		if dirty {
			_ = SaveConfig(cfgCopy)
		}
	}
}

func (d *StudioDaemon) renderLoop() {
	t0 := time.Now()
	ticker := time.NewTicker(time.Second / TargetFPS)
	defer ticker.Stop()

	wasParked := false
	frameIdx := 0
	var lastConnAttempt time.Time

	for range ticker.C {
		d.mu.Lock()
		rescanning := d.rescanning
		keepUnparked := d.unparkFrames > 0
		if keepUnparked {
			d.unparkFrames--
		}
		cfg := d.cfg
		d.mu.Unlock()

		if keepUnparked {
			wasParked = false
		}

		if !rescanning && d.orgb.ConsumeDeviceListUpdate() {
			if err := d.orgb.Connect(d.orgbAddr); err == nil {
				d.onKeyboardChanged(d.orgb.Info())
				wasParked = false
			}
		}

		kb := d.orgb.Info()
		if !rescanning && !kb.Connected && time.Since(lastConnAttempt) >= 1200*time.Millisecond {
			lastConnAttempt = time.Now()
			if err := d.orgb.Connect(d.orgbAddr); err == nil {
				kb = d.orgb.Info()
				d.onKeyboardChanged(kb)
				wasParked = false
			}
		}

		audioSnap := d.audio.Snapshot()
		teleSnap := d.tele.Snapshot()
		var ambiGrid [][]RGB
		if cfg.Mode == "ambilight" {
			ambiGrid = d.ambi.Grid()
		}

		tSec := time.Since(t0).Seconds()
		var leds []RGB
		var syncCol RGB
		parked := false
		if kb.Connected {
			leds, syncCol, parked = d.renderer.RenderFrame(cfg, kb, audioSnap, teleSnap, ambiGrid, tSec)
		}

		if !rescanning && kb.Connected && len(leds) > 0 {
			if !parked || !wasParked {
				var syncPtr *RGB
				if cfg.AuraSync {
					syncPtr = &syncCol
				}
				if err := d.orgb.UpdateKeyboardLEDs(leds, syncPtr); err == nil {
					wasParked = parked
				} else {
					wasParked = false
				}
			}
			d.mu.Lock()
			d.lastLEDs = leds
			d.lastSync = syncCol
			d.mu.Unlock()
		}

		frameIdx++
		d.subsMu.Lock()
		numSubs := len(d.subs)
		d.subsMu.Unlock()
		if numSubs > 0 && frameIdx%2 == 0 {
			d.mu.Lock()
			kbRev := d.kbRev
			isRescan := d.rescanning
			d.mu.Unlock()

			msg, err := json.Marshal(map[string]any{
				"leds":       leds,
				"aura":       syncCol,
				"rms":        audioSnap.RMS,
				"bass":       audioSnap.BassEnergy,
				"telemetry":  teleSnap,
				"parked":     parked,
				"connected":  kb.Connected,
				"rescanning": isRescan,
				"kb_rev":     kbRev,
			})
			if err == nil {
				d.broadcast(msg)
			}
		}
	}
}

func (d *StudioDaemon) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(embeddedUI)
}

func (d *StudioDaemon) handleState(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	cfg := d.cfg
	leds := d.lastLEDs
	kbRev := d.kbRev
	rescanning := d.rescanning
	d.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"config":     cfg,
		"keyboard":   d.orgb.Info(),
		"kb_rev":     kbRev,
		"rescanning": rescanning,
		"palettes":   BuiltinPalettes,
		"leds":       leds,
		"telemetry":  d.tele.Snapshot(),
	})
}

func (d *StudioDaemon) handleRescan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	kb, err := d.RescanDevices()
	d.mu.Lock()
	kbRev := d.kbRev
	d.mu.Unlock()

	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       kb.Connected,
		"keyboard": kb,
		"kb_rev":   kbRev,
		"error":    errMsg,
	})
}

func (d *StudioDaemon) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var patch map[string]any
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var newDev *string
	d.mu.Lock()
	if v, ok := patch["device_name"].(string); ok {
		d.cfg.DeviceName = v
		newDev = &v
	}
	if v, ok := patch["mode"].(string); ok && v != "" {
		d.cfg.Mode = v
	}
	if v, ok := patch["palette"].(string); ok && v != "" {
		d.cfg.Palette = v
		for _, p := range BuiltinPalettes {
			if p.ID == v {
				d.cfg.Primary = p.Primary
				d.cfg.Secondary = p.Secondary
				d.cfg.Accent = p.Accent
				d.cfg.RestingHex = p.Accent
				break
			}
		}
	}
	if v, ok := patch["primary"].(string); ok && strings.HasPrefix(v, "#") {
		d.cfg.Primary = v
		d.cfg.Palette = "custom"
	}
	if v, ok := patch["secondary"].(string); ok && strings.HasPrefix(v, "#") {
		d.cfg.Secondary = v
		d.cfg.Palette = "custom"
	}
	if v, ok := patch["accent"].(string); ok && strings.HasPrefix(v, "#") {
		d.cfg.Accent = v
		d.cfg.Palette = "custom"
	}
	if v, ok := patch["resting_hex"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.RestingHex = v
	}
	if v, ok := patch["wave_style"].(string); ok {
		switch v {
		case "area", "line", "osc":
			d.cfg.WaveStyle = v
		}
	}
	if v, ok := patch["wave_color_mode"].(string); ok {
		switch v {
		case "palette", "custom":
			d.cfg.WaveColorMode = v
		}
	}
	if v, ok := patch["wave_line_hex"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.WaveLineHex = v
	}
	if v, ok := patch["wave_bg_hex"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.WaveBgHex = v
	}
	if v, ok := patch["custom_use_bg"].(bool); ok {
		d.cfg.CustomUseBg = v
	}
	if v, ok := patch["custom_bg_hex"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.CustomBgHex = v
	}
	if v, ok := patch["brightness"].(float64); ok {
		d.cfg.Brightness = clampF(v, 0, 100)
	}
	if v, ok := patch["speed"].(float64); ok {
		d.cfg.Speed = clampF(v, 10, 250)
	}
	if v, ok := patch["sensitivity"].(float64); ok {
		d.cfg.Sensitivity = clampF(v, 25, 300)
	}
	if v, ok := patch["bg_dim"].(float64); ok {
		d.cfg.BgDim = clampF(v, 0, 60)
	}
	if v, ok := patch["idle_standby"].(bool); ok {
		d.cfg.IdleStandby = v
	}
	if v, ok := patch["aura_sync"].(bool); ok {
		d.cfg.AuraSync = v
	}
	cfg := d.cfg
	d.saveDirty = true
	d.renderer.idleBlend = 0
	d.mu.Unlock()

	if newDev != nil {
		d.orgb.SetPreferredKeyboard(*newDev)
		_ = d.orgb.Connect(d.orgbAddr)
		d.onKeyboardChanged(d.orgb.Info())
	}

	d.audio.SetParams(cfg.Sensitivity/100.0, cfg.Speed/100.0)
	d.ambi.SetActive(cfg.Mode == "ambilight")

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *StudioDaemon) handlePaint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		LEDs     []int  `json:"leds"`
		Color    string `json:"color"`
		Clear    bool   `json:"clear"`
		Template string `json:"template"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	kb := d.orgb.Info()
	d.mu.Lock()
	if d.cfg.CustomKeys == nil || req.Clear {
		d.cfg.CustomKeys = map[int]string{}
	}
	if req.Template != "" {
		d.applyKeyTemplateLocked(req.Template, kb)
		if req.Template == "fps" || req.Template == "bg3" || req.Template == "coder" {
			d.cfg.ActiveGamePreset = "tpl:" + req.Template
		} else {
			d.cfg.ActiveGamePreset = ""
		}
	} else {
		for _, id := range req.LEDs {
			if req.Color == "" || req.Color == "erase" {
				delete(d.cfg.CustomKeys, id)
			} else {
				d.cfg.CustomKeys[id] = req.Color
			}
		}
		d.cfg.ActiveGamePreset = ""
	}
	d.cfg.Mode = "custom"
	d.saveDirty = true
	cfg := d.cfg
	d.mu.Unlock()
	d.ambi.SetActive(false)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *StudioDaemon) applyKeyTemplateLocked(tpl string, kb KeyboardInfo) {
	d.cfg.CustomKeys = map[int]string{}
	byLabel := map[string][]int{}
	for _, cell := range kb.Cells {
		byLabel[cell.Label] = append(byLabel[cell.Label], cell.LED)
	}
	setKeys := func(color string, labels ...string) {
		for _, l := range labels {
			for _, id := range byLabel[l] {
				d.cfg.CustomKeys[id] = color
			}
		}
	}
	switch tpl {
	case "fps":
		setKeys("#F43F5E", "W", "A", "S", "D")
		setKeys("#F5A93B", "1", "2", "3", "4", "5", "R", "E", "F", "G", "Q")
		setKeys("#38BDF8", "SHIFT", "CTRL", "SPACE", "TAB", "ESC")
	case "bg3":
		setKeys("#F5A93B", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0")
		setKeys("#F43F5E", "F1", "F2", "F3", "F4", "F5", "F8")
		setKeys("#C084FC", "W", "A", "S", "D", "Q", "E", "SPACE", "SHIFT", "ALT")
		setKeys("#34D399", "I", "M", "J", "K", "L", "C", "G")
	case "coder":
		setKeys("#38BDF8", "H", "J", "K", "L", "↑", "↓", "←", "→")
		setKeys("#F5A93B", "ESC", "ENTER", "TAB", "BKSP", "/", ";", "'", "[", "]")
		setKeys("#A855F7", "CTRL", "SUPER", "ALT", "ALTGR", "SHIFT")
	case "fill":
		for _, cell := range kb.Cells {
			d.cfg.CustomKeys[cell.LED] = d.cfg.Accent
		}
	}
}

func slugifyPresetID(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "game-preset"
	}
	return res
}

func (d *StudioDaemon) handleGamePreset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Action string `json:"action"`
		Name   string `json:"name"`
		ID     string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	kb := d.orgb.Info()
	name := strings.TrimSpace(req.Name)
	id := strings.TrimSpace(req.ID)

	d.mu.Lock()
	switch req.Action {
	case "save":
		if name != "" {
			keys := map[int]string{}
			for k, v := range d.cfg.CustomKeys {
				keys[k] = v
			}
			labels := map[string]string{}
			for _, cell := range kb.Cells {
				if col, ok := d.cfg.CustomKeys[cell.LED]; ok && cell.Label != "" {
					labels[cell.Label] = col
				}
			}
			pid := slugifyPresetID(name)
			gp := GamePreset{
				ID:          pid,
				Name:        name,
				UseCustomBg: d.cfg.CustomUseBg,
				BgHex:       d.cfg.CustomBgHex,
				Keys:        keys,
				KeyLabels:   labels,
			}
			replaced := false
			for i := range d.cfg.GamePresets {
				if d.cfg.GamePresets[i].ID == pid || strings.EqualFold(d.cfg.GamePresets[i].Name, name) {
					d.cfg.GamePresets[i] = gp
					replaced = true
					break
				}
			}
			if !replaced {
				d.cfg.GamePresets = append(d.cfg.GamePresets, gp)
			}
			d.cfg.Mode = "custom"
			d.cfg.ActiveGamePreset = gp.ID
			d.saveDirty = true
		}

	case "load":
		target := id
		if target == "" {
			target = name
		}
		tplCheck := strings.TrimPrefix(strings.ToLower(target), "tpl:")
		if tplCheck == "fps" || tplCheck == "bg3" || tplCheck == "coder" {
			d.applyKeyTemplateLocked(tplCheck, kb)
			d.cfg.Mode = "custom"
			d.cfg.ActiveGamePreset = "tpl:" + tplCheck
			d.saveDirty = true
		} else {
			for _, gp := range d.cfg.GamePresets {
				if (id != "" && gp.ID == id) || (name != "" && (strings.EqualFold(gp.Name, name) || gp.ID == strings.ToLower(name))) {
					ck := map[int]string{}
					for k, v := range gp.Keys {
						if k >= 0 && (kb.NumLEDs <= 0 || k < kb.NumLEDs) {
							ck[k] = v
						}
					}
					if len(ck) == 0 && len(gp.KeyLabels) > 0 && len(kb.Cells) > 0 {
						for _, cell := range kb.Cells {
							if col, ok := gp.KeyLabels[cell.Label]; ok {
								ck[cell.LED] = col
							}
						}
					}
					d.cfg.CustomKeys = ck
					d.cfg.CustomUseBg = gp.UseCustomBg
					if strings.HasPrefix(gp.BgHex, "#") && len(gp.BgHex) == 7 {
						d.cfg.CustomBgHex = gp.BgHex
					}
					d.cfg.Mode = "custom"
					d.cfg.ActiveGamePreset = gp.ID
					d.saveDirty = true
					break
				}
			}
		}

	case "delete":
		var kept []GamePreset
		for _, gp := range d.cfg.GamePresets {
			matchID := id != "" && gp.ID == id
			matchName := name != "" && strings.EqualFold(gp.Name, name)
			if matchID || matchName {
				if d.cfg.ActiveGamePreset == gp.ID {
					d.cfg.ActiveGamePreset = ""
				}
				continue
			}
			kept = append(kept, gp)
		}
		if kept == nil {
			kept = []GamePreset{}
		}
		d.cfg.GamePresets = kept
		d.saveDirty = true
	}
	cfg := d.cfg
	d.mu.Unlock()

	d.ambi.SetActive(cfg.Mode == "ambilight")

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *StudioDaemon) handlePreset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Action string `json:"action"`
		Name   string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	d.mu.Lock()
	switch req.Action {
	case "save":
		if name != "" {
			ck := map[int]string{}
			for k, v := range d.cfg.CustomKeys {
				ck[k] = v
			}
			p := SavedPreset{
				Name:          name,
				Mode:          d.cfg.Mode,
				Palette:       d.cfg.Palette,
				Primary:       d.cfg.Primary,
				Secondary:     d.cfg.Secondary,
				Accent:        d.cfg.Accent,
				WaveStyle:     d.cfg.WaveStyle,
				WaveColorMode: d.cfg.WaveColorMode,
				WaveLineHex:   d.cfg.WaveLineHex,
				WaveBgHex:     d.cfg.WaveBgHex,
				CustomUseBg:   d.cfg.CustomUseBg,
				CustomBgHex:   d.cfg.CustomBgHex,
				Brightness:    d.cfg.Brightness,
				Speed:         d.cfg.Speed,
				Sensitivity:   d.cfg.Sensitivity,
				BgDim:         d.cfg.BgDim,
				CustomKeys:    ck,
			}
			replaced := false
			for i := range d.cfg.Presets {
				if strings.EqualFold(d.cfg.Presets[i].Name, name) {
					d.cfg.Presets[i] = p
					replaced = true
					break
				}
			}
			if !replaced {
				d.cfg.Presets = append(d.cfg.Presets, p)
			}
			d.saveDirty = true
		}
	case "load":
		for _, p := range d.cfg.Presets {
			if strings.EqualFold(p.Name, name) {
				d.cfg.Mode = p.Mode
				d.cfg.Palette = p.Palette
				d.cfg.Primary = p.Primary
				d.cfg.Secondary = p.Secondary
				d.cfg.Accent = p.Accent
				if p.WaveStyle != "" {
					d.cfg.WaveStyle = p.WaveStyle
				}
				if p.WaveColorMode != "" {
					d.cfg.WaveColorMode = p.WaveColorMode
				}
				if p.WaveLineHex != "" {
					d.cfg.WaveLineHex = p.WaveLineHex
				}
				if p.WaveBgHex != "" {
					d.cfg.WaveBgHex = p.WaveBgHex
				}
				d.cfg.CustomUseBg = p.CustomUseBg
				if p.CustomBgHex != "" {
					d.cfg.CustomBgHex = p.CustomBgHex
				}
				d.cfg.Brightness = p.Brightness
				d.cfg.Speed = p.Speed
				d.cfg.Sensitivity = p.Sensitivity
				d.cfg.BgDim = p.BgDim
				ck := map[int]string{}
				for k, v := range p.CustomKeys {
					ck[k] = v
				}
				d.cfg.CustomKeys = ck
				normalizeConfig(&d.cfg)
				d.saveDirty = true
				break
			}
		}
	case "delete":
		var kept []SavedPreset
		for _, p := range d.cfg.Presets {
			if !strings.EqualFold(p.Name, name) {
				kept = append(kept, p)
			}
		}
		d.cfg.Presets = kept
		d.saveDirty = true
	}
	cfg := d.cfg
	d.mu.Unlock()

	d.audio.SetParams(cfg.Sensitivity/100.0, cfg.Speed/100.0)
	d.ambi.SetActive(cfg.Mode == "ambilight")

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *StudioDaemon) handleCycle(w http.ResponseWriter, r *http.Request) {
	order := []string{"music", "aurora", "ambilight", "ember", "matrix", "telemetry", "gradient", "static"}
	labels := map[string]string{
		"music":     "Music Spectrum Wave (Live Audio FFT)",
		"aurora":    "Northern Aurora Plasma",
		"ambilight": "Screen Ambilight Sync",
		"ember":     "Campfire Embers",
		"matrix":    "Cyber Matrix Rain",
		"telemetry": "CPU / RAM / GPU Telemetry HUD",
		"gradient":  "Multi-Stop Wave Gradient",
		"static":    "Solid Glow",
	}

	d.mu.Lock()
	next := "music"
	for i, m := range order {
		if m == d.cfg.Mode {
			next = order[(i+1)%len(order)]
			break
		}
	}
	d.cfg.Mode = next
	d.renderer.idleBlend = 0
	d.saveDirty = true
	cfg := d.cfg
	d.mu.Unlock()
	d.ambi.SetActive(next == "ambilight")

	go func(mode string) {
		notifyModeToast("KeyWave Studio", labels[mode])
	}(next)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *StudioDaemon) handleQuit(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
	go func() {
		time.Sleep(120 * time.Millisecond)
		d.orgb.Close()
		os.Exit(0)
	}()
}

func (d *StudioDaemon) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan []byte, 4)
	d.subsMu.Lock()
	d.subs[ch] = struct{}{}
	d.subsMu.Unlock()

	defer func() {
		d.subsMu.Lock()
		delete(d.subs, ch)
		d.subsMu.Unlock()
	}()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		}
	}
}
