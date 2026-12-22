package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/effects"
	"github.com/Davidjc13/keywave-studio/internal/platform"
	"github.com/Davidjc13/keywave-studio/internal/telemetry"
)

func (d *Daemon) handleState(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	cfg := d.cfg
	leds := d.lastLEDs
	mouseLEDs := d.lastMouseLEDs
	kbRev := d.kbRev
	rescanning := d.rescanning
	d.mu.Unlock()

	var teleSnap telemetry.Snapshot
	if d.tele != nil {
		teleSnap = d.tele.Snapshot()
	}
	var audioStatus audio.Status
	if d.audio != nil {
		audioStatus = d.audio.Status()
	}

	kb, _ := d.activeKeyboardInfo()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"config":     cfg,
		"keyboard":   kb,
		"mouse":      d.activeMouseInfo(),
		"audio":      audioStatus,
		"kb_rev":     kbRev,
		"rescanning": rescanning,
		"palettes":   config.BuiltinPalettes,
		"leds":       leds,
		"mouse_leds": mouseLEDs,
		"telemetry":  teleSnap,
	})
}

func (d *Daemon) handleRescan(w http.ResponseWriter, r *http.Request) {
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
	var audioStatus audio.Status
	if d.audio != nil {
		audioStatus = d.audio.Status()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       kb.Connected,
		"keyboard": kb,
		"mouse":    d.activeMouseInfo(),
		"audio":    audioStatus,
		"kb_rev":   kbRev,
		"error":    errMsg,
	})
}

func (d *Daemon) handleAudioRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var st audio.Status
	if d.audio != nil {
		d.audio.RefreshDevices()
		time.Sleep(65 * time.Millisecond)
		st = d.audio.Status()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(st)
}

func (d *Daemon) handleConfig(w http.ResponseWriter, r *http.Request) {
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
	var newMouseDev *string
	var newAudioSrc *string
	var newAudioName string
	d.mu.Lock()
	if v, ok := patch["device_name"].(string); ok {
		d.cfg.DeviceName = v
		newDev = &v
	}
	if v, ok := patch["mouse_device"].(string); ok {
		d.cfg.MouseDevice = v
		newMouseDev = &v
	}
	if v, ok := patch["audio_source"].(string); ok {
		s := strings.TrimSpace(v)
		if strings.EqualFold(s, "auto") || strings.EqualFold(s, "default") || s == "" {
			s = ""
			d.cfg.AudioSourceName = ""
		} else {
			if nm, okN := patch["audio_source_name"].(string); okN && strings.TrimSpace(nm) != "" {
				newAudioName = strings.TrimSpace(nm)
			} else if d.audio != nil {
				for _, dev := range d.audio.Status().Devices {
					if dev.ID == s || strings.EqualFold(dev.Name, s) {
						newAudioName = dev.Name
						break
					}
				}
			}
			d.cfg.AudioSourceName = newAudioName
		}
		d.cfg.AudioSource = s
		newAudioSrc = &s
	}
	if v, ok := patch["mode"].(string); ok && v != "" {
		d.cfg.Mode = v
	}
	if v, ok := patch["palette"].(string); ok && v != "" {
		d.cfg.Palette = v
		for _, p := range config.BuiltinPalettes {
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
		case "area", "line", "osc", "pulse":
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
		d.cfg.Brightness = colorutil.ClampF(v, 0, 100)
	}
	if v, ok := patch["speed"].(float64); ok {
		d.cfg.Speed = colorutil.ClampF(v, 10, 250)
	}
	if v, ok := patch["sensitivity"].(float64); ok {
		d.cfg.Sensitivity = colorutil.ClampF(v, 25, 300)
	}
	if v, ok := patch["bg_dim"].(float64); ok {
		d.cfg.BgDim = colorutil.ClampF(v, 0, 60)
	}
	if v, ok := patch["idle_standby"].(bool); ok {
		d.cfg.IdleStandby = v
	}
	if v, ok := patch["aura_sync"].(bool); ok {
		d.cfg.AuraSync = v
	}
	if v, ok := patch["mouse_enabled"].(bool); ok {
		d.cfg.MouseEnabled = v
	}
	if v, ok := patch["mouse_toggle"].(bool); ok && v {
		d.cfg.MouseEnabled = !d.cfg.MouseEnabled
	}
	if v, ok := patch["mouse_style"].(string); ok {
		switch v {
		case "spectrum", "vu", "pulse", "follow":
			d.cfg.MouseStyle = v
		}
	}
	if v, ok := patch["mouse_hw_gradient"].(bool); ok {
		d.cfg.MouseHWGradient = v
	}
	if v, ok := patch["mouse_color_mode"].(string); ok {
		switch v {
		case "sync", "custom":
			d.cfg.MouseColorMode = v
		}
	}
	if v, ok := patch["mouse_primary"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.MousePrimary = v
		d.cfg.MouseColorMode = "custom"
	}
	if v, ok := patch["mouse_secondary"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.MouseSecondary = v
		d.cfg.MouseColorMode = "custom"
	}
	if v, ok := patch["mouse_accent"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.MouseAccent = v
		d.cfg.MouseColorMode = "custom"
	}
	if v, ok := patch["mouse_bg_hex"].(string); ok && strings.HasPrefix(v, "#") && len(v) == 7 {
		d.cfg.MouseBgHex = v
		d.cfg.MouseColorMode = "custom"
	}
	cfg := d.cfg
	d.saveDirty = true
	if d.renderer != nil {
		d.renderer.WakeAll()
	}
	d.unparkFrames = 20
	d.mu.Unlock()

	if newDev != nil {
		if d.w669KB != nil && strings.EqualFold(*newDev, d.w669KB.Info().Name) {
			d.w669KB.ForceRefresh()
		} else {
			d.orgb.SetPreferredKeyboard(*newDev)
			_ = d.orgb.Connect(d.orgbAddr)
		}
		kb, _ := d.activeKeyboardInfo()
		d.onKeyboardChanged(kb)
	}
	if newMouseDev != nil {
		d.orgb.SetPreferredMouse(*newMouseDev)
		_ = d.orgb.Connect(d.orgbAddr)
		kb, _ := d.activeKeyboardInfo()
		d.onKeyboardChanged(kb)
	}

	if d.audio != nil {
		if newAudioSrc != nil {
			d.audio.SetPreferredSourceWithName(*newAudioSrc, newAudioName)
		}
		d.audio.SetParams(cfg.Sensitivity/100.0, cfg.Speed/100.0)
	}
	if d.ambi != nil {
		d.ambi.SetActive(cfg.Mode == "ambilight")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *Daemon) handlePaint(w http.ResponseWriter, r *http.Request) {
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

	kb, _ := d.activeKeyboardInfo()
	d.mu.Lock()
	if d.cfg.CustomKeys == nil || req.Clear {
		d.cfg.CustomKeys = map[int]string{}
	}
	if req.Template != "" {
		effects.ApplyKeyTemplate(&d.cfg, req.Template, kb)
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
	if d.ambi != nil {
		d.ambi.SetActive(false)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *Daemon) handleGamePreset(w http.ResponseWriter, r *http.Request) {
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

	kb, _ := d.activeKeyboardInfo()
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
			pid := config.SlugifyPresetID(name)
			gp := config.GamePreset{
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
			effects.ApplyKeyTemplate(&d.cfg, tplCheck, kb)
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
		var kept []config.GamePreset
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
			kept = []config.GamePreset{}
		}
		d.cfg.GamePresets = kept
		d.saveDirty = true
	}
	cfg := d.cfg
	d.mu.Unlock()

	if d.ambi != nil {
		d.ambi.SetActive(cfg.Mode == "ambilight")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *Daemon) handlePreset(w http.ResponseWriter, r *http.Request) {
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
			mEn := d.cfg.MouseEnabled
			mHW := d.cfg.MouseHWGradient
			p := config.SavedPreset{
				Name:            name,
				Mode:            d.cfg.Mode,
				Palette:         d.cfg.Palette,
				Primary:         d.cfg.Primary,
				Secondary:       d.cfg.Secondary,
				Accent:          d.cfg.Accent,
				WaveStyle:       d.cfg.WaveStyle,
				WaveColorMode:   d.cfg.WaveColorMode,
				WaveLineHex:     d.cfg.WaveLineHex,
				WaveBgHex:       d.cfg.WaveBgHex,
				CustomUseBg:     d.cfg.CustomUseBg,
				CustomBgHex:     d.cfg.CustomBgHex,
				MouseEnabled:    &mEn,
				MouseStyle:      d.cfg.MouseStyle,
				MouseHWGradient: &mHW,
				MouseColorMode:  d.cfg.MouseColorMode,
				MousePrimary:    d.cfg.MousePrimary,
				MouseSecondary:  d.cfg.MouseSecondary,
				MouseAccent:     d.cfg.MouseAccent,
				MouseBgHex:      d.cfg.MouseBgHex,
				Brightness:      d.cfg.Brightness,
				Speed:           d.cfg.Speed,
				Sensitivity:     d.cfg.Sensitivity,
				BgDim:           d.cfg.BgDim,
				CustomKeys:      ck,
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
				if p.MouseEnabled != nil {
					d.cfg.MouseEnabled = *p.MouseEnabled
				}
				if p.MouseStyle != "" {
					d.cfg.MouseStyle = p.MouseStyle
				}
				if p.MouseHWGradient != nil {
					d.cfg.MouseHWGradient = *p.MouseHWGradient
				}
				if p.MouseColorMode != "" {
					d.cfg.MouseColorMode = p.MouseColorMode
				}
				if p.MousePrimary != "" {
					d.cfg.MousePrimary = p.MousePrimary
				}
				if p.MouseSecondary != "" {
					d.cfg.MouseSecondary = p.MouseSecondary
				}
				if p.MouseAccent != "" {
					d.cfg.MouseAccent = p.MouseAccent
				}
				if p.MouseBgHex != "" {
					d.cfg.MouseBgHex = p.MouseBgHex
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
				config.Normalize(&d.cfg)
				d.saveDirty = true
				break
			}
		}
	case "delete":
		var kept []config.SavedPreset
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

	if d.audio != nil {
		d.audio.SetParams(cfg.Sensitivity/100.0, cfg.Speed/100.0)
	}
	if d.ambi != nil {
		d.ambi.SetActive(cfg.Mode == "ambilight")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *Daemon) handleCycle(w http.ResponseWriter, r *http.Request) {
	order := []string{"music", "pulse", "aurora", "ambilight", "ember", "matrix", "telemetry", "gradient", "static"}
	labels := map[string]string{
		"music":     "Music Spectrum Wave (Live Audio FFT)",
		"pulse":     "Beat Pulse Shockwave (Live Audio)",
		"aurora":    "Northern Aurora Plasma",
		"ambilight": "Screen Ambilight Sync",
		"ember":     "Campfire Embers",
		"matrix":    "Cyber Matrix Rain",
		"telemetry": "CPU / RAM / GPU Telemetry HUD",
		"gradient":  "Multi-Stop Wave Gradient",
		"static":    "Solid Glow",
	}

	d.mu.Lock()
	curMode := d.cfg.Mode
	if curMode == "music" && d.cfg.WaveStyle == "pulse" {
		curMode = "pulse"
	}
	next := "music"
	for i, m := range order {
		if m == curMode {
			next = order[(i+1)%len(order)]
			break
		}
	}
	d.cfg.Mode = next
	if next == "music" && d.cfg.WaveStyle == "pulse" {
		d.cfg.WaveStyle = "area"
	}
	if d.renderer != nil {
		d.renderer.WakeKeyboard()
	}
	d.saveDirty = true
	cfg := d.cfg
	d.mu.Unlock()
	if d.ambi != nil {
		d.ambi.SetActive(next == "ambilight")
	}

	go func(mode string) {
		platform.NotifyModeToast("KeyWave Studio", labels[mode])
	}(next)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg)
}

func (d *Daemon) handleQuit(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
	go func() {
		time.Sleep(120 * time.Millisecond)
		if d.w669KB != nil {
			d.w669KB.Close()
		}
		if d.holtekMouse != nil {
			d.holtekMouse.Close()
		}
		if d.orgb != nil {
			d.orgb.Close()
		}
		os.Exit(0)
	}()
}

func (d *Daemon) handleStream(w http.ResponseWriter, r *http.Request) {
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
