package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/ambilight"
	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/mouse"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
	"github.com/Davidjc13/keywave-studio/internal/devices/w669"
	"github.com/Davidjc13/keywave-studio/internal/effects"
	"github.com/Davidjc13/keywave-studio/internal/platform"
	"github.com/Davidjc13/keywave-studio/internal/telemetry"
)

type Daemon struct {
	mu            sync.Mutex
	rescanMu      sync.Mutex
	cfg           config.StudioConfig
	orgb          *openrgb.Client
	w669KB        *w669.Driver
	holtekMouse   *mouse.HoltekDriver
	audio         *audio.Engine
	tele          *telemetry.Engine
	ambi          *ambilight.Sampler
	renderer      *effects.Renderer
	lastLEDs      []colorutil.RGB
	lastMouseLEDs []colorutil.RGB
	lastSync      colorutil.RGB
	lastKBName    string
	lastAudioRev  uint64
	kbRev         uint64
	rescanning    bool
	unparkFrames  int
	saveDirty     bool
	subsMu        sync.Mutex
	subs          map[chan []byte]struct{}
	orgbAddr      string
	listenAddr    string
}

func NewDaemon(orgbAddr, listenAddr string) *Daemon {
	cfg := config.Load()
	orgb := openrgb.NewClient()
	orgb.SetPreferredKeyboard(cfg.DeviceName)
	orgb.SetPreferredMouse(cfg.MouseDevice)
	d := &Daemon{
		cfg:         cfg,
		orgb:        orgb,
		w669KB:      w669.NewDriver(),
		holtekMouse: mouse.NewHoltekDriver(),
		audio:       audio.NewEngine(21),
		tele:        telemetry.NewEngine(),
		ambi:        ambilight.NewSampler(6, 21),
		renderer:    effects.NewRenderer(6, 21),
		subs:        make(map[chan []byte]struct{}),
		orgbAddr:    orgbAddr,
		listenAddr:  listenAddr,
	}
	d.audio.SetParams(cfg.Sensitivity/100.0, cfg.Speed/100.0)
	d.audio.SetPreferredSourceWithName(cfg.AudioSource, cfg.AudioSourceName)
	d.ambi.SetActive(cfg.Mode == "ambilight")
	if kb, _ := d.activeKeyboardInfo(); kb.Connected {
		d.onKeyboardChanged(kb)
	}
	return d
}

// activeKeyboardInfo selects the active keyboard across OpenRGB and direct USB HID drivers (such as Artery W669),
// merging both device lists so the studio UI can switch seamlessly between them.
func (d *Daemon) activeKeyboardInfo() (openrgb.KeyboardInfo, bool) {
	d.mu.Lock()
	pref := strings.TrimSpace(d.cfg.DeviceName)
	d.mu.Unlock()

	var orgbKB openrgb.KeyboardInfo
	if d.orgb != nil {
		orgbKB = d.orgb.Info()
	}
	var wKB openrgb.KeyboardInfo
	if d.w669KB != nil {
		wKB = d.w669KB.Info()
	}

	mergedList := make([]openrgb.DeviceSummary, 0, len(wKB.Keyboards)+len(orgbKB.Keyboards))
	seen := make(map[string]bool)
	if wKB.Connected {
		for _, item := range wKB.Keyboards {
			key := strings.ToLower(item.Name)
			if !seen[key] {
				mergedList = append(mergedList, item)
				seen[key] = true
			}
		}
	}
	if orgbKB.Connected {
		for _, item := range orgbKB.Keyboards {
			key := strings.ToLower(item.Name)
			if !seen[key] {
				mergedList = append(mergedList, item)
				seen[key] = true
			}
		}
	}

	useW669 := false
	switch {
	case wKB.Connected && pref != "" && strings.EqualFold(pref, wKB.Name):
		useW669 = true
	case orgbKB.Connected && pref != "" && strings.EqualFold(pref, orgbKB.Name):
		useW669 = false
	case wKB.Connected && (!orgbKB.Connected || !orgbKB.HasKeyboard):
		useW669 = true
	case orgbKB.Connected && orgbKB.HasKeyboard:
		useW669 = false
	case wKB.Connected:
		useW669 = true
	}

	if useW669 {
		wKB.Keyboards = mergedList
		if d.orgb != nil {
			wKB.SyncDevices = d.orgb.SyncDeviceNamesForExternalKB()
		}
		return wKB, true
	}
	if len(mergedList) > 0 {
		orgbKB.Keyboards = mergedList
	}
	return orgbKB, false
}

func (d *Daemon) activeMouseInfo() mouse.Info {
	if d.orgb != nil {
		mi := d.orgb.MouseInfo()
		if mi.Connected || mi.Detected {
			return mi
		}
	}
	if d.holtekMouse != nil {
		return d.holtekMouse.Info()
	}
	return mouse.Info{}
}

func (d *Daemon) broadcast(payload []byte) {
	d.subsMu.Lock()
	defer d.subsMu.Unlock()
	for ch := range d.subs {
		select {
		case ch <- payload:
		default:
		}
	}
}

func (d *Daemon) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"service":"keywave-studio","ui":"pure-go-gio","api":"/api/state"}`))
	})
	mux.HandleFunc("/api/state", d.handleState)
	mux.HandleFunc("/api/config", d.handleConfig)
	mux.HandleFunc("/api/rescan", d.handleRescan)
	mux.HandleFunc("/api/audio-refresh", d.handleAudioRefresh)
	mux.HandleFunc("/api/paint", d.handlePaint)
	mux.HandleFunc("/api/game-preset", d.handleGamePreset)
	mux.HandleFunc("/api/preset", d.handlePreset)
	mux.HandleFunc("/api/cycle", d.handleCycle)
	mux.HandleFunc("/api/quit", d.handleQuit)
	mux.HandleFunc("/api/stream", d.handleStream)
	return mux
}

func (d *Daemon) Run() error {
	go d.renderLoop()
	go d.saveLoop()
	go d.hotplugLoop()

	return http.ListenAndServe(d.listenAddr, d.Handler())
}

func (d *Daemon) onKeyboardChanged(kb openrgb.KeyboardInfo) {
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
				effects.ApplyKeyTemplate(&d.cfg, strings.TrimPrefix(d.cfg.ActiveGamePreset, "tpl:"), kb)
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
func (d *Daemon) RescanDevices() (openrgb.KeyboardInfo, error) {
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

	if d.audio != nil {
		d.audio.RefreshDevices()
	}
	if d.w669KB != nil {
		d.w669KB.Probe()
	}
	var rescanErr, connErr error
	if d.orgb != nil {
		rescanErr = d.orgb.RequestRescan(d.orgbAddr)
		connErr = d.orgb.Connect(d.orgbAddr)
		if connErr != nil {
			time.Sleep(400 * time.Millisecond)
			connErr = d.orgb.Connect(d.orgbAddr)
		}
	}
	if (d.orgb == nil || !d.orgb.MouseInfo().Connected) && d.holtekMouse != nil {
		d.holtekMouse.Probe()
	}
	kb, usingW669 := d.activeKeyboardInfo()
	d.onKeyboardChanged(kb)
	if usingW669 && kb.Connected {
		return kb, nil
	}
	if connErr != nil {
		return kb, connErr
	}
	return kb, rescanErr
}

// hotplugLoop monitors OS USB/HID device changes (and stale deleted hidraw handles in OpenRGB)
// and automatically triggers an OpenRGB rescan once a newly plugged or re-plugged keyboard settles.
func (d *Daemon) hotplugLoop() {
	baseFP, baseCount := platform.ReadHIDFingerprint()

	// Catch keyboards that were already unplugged & replugged before keywave-studio started
	time.Sleep(900 * time.Millisecond)
	if platform.OpenRGBHasStaleHID() {
		_, _ = d.RescanDevices()
		baseFP, baseCount = platform.ReadHIDFingerprint()
	}

	if baseFP == "" {
		return
	}

	ticker := time.NewTicker(450 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		fp, count := platform.ReadHIDFingerprint()
		staleHID := platform.OpenRGBHasStaleHID()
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
			curFP, curCount := platform.ReadHIDFingerprint()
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
		curKB, _ := d.activeKeyboardInfo()
		hadKB := curKB.HasKeyboard
		baseFP = stableFP
		baseCount = stableCount

		kb, _ := d.RescanDevices()

		// Retry once if a slow-booting keyboard MCU needed an extra ~2s after USB power-on before answering HID probes
		if (addedOrReplugged || hadKB) && !kb.HasKeyboard {
			aborted := false
			for i := 0; i < 5; i++ {
				time.Sleep(400 * time.Millisecond)
				if curFP, _ := platform.ReadHIDFingerprint(); curFP != "" && curFP != baseFP {
					aborted = true
					break
				}
			}
			afterKB, _ := d.activeKeyboardInfo()
			if !aborted && !afterKB.HasKeyboard {
				_, _ = d.RescanDevices()
			}
		}
	}
}

func (d *Daemon) saveLoop() {
	for {
		time.Sleep(800 * time.Millisecond)
		d.mu.Lock()
		dirty := d.saveDirty
		var cfgCopy config.StudioConfig
		if dirty {
			cfgCopy = d.cfg
			d.saveDirty = false
		}
		d.mu.Unlock()
		if dirty {
			_ = config.Save(cfgCopy)
		}
	}
}

func (d *Daemon) renderLoop() {
	t0 := time.Now()
	ticker := time.NewTicker(time.Second / audio.TargetFPS)
	defer ticker.Stop()

	wasParked := false
	wasMouseParked := false
	lastMouseConn := d.activeMouseInfo().Connected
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
			wasMouseParked = false
		}

		if !rescanning && d.orgb.ConsumeDeviceListUpdate() {
			if err := d.orgb.Connect(d.orgbAddr); err == nil {
				kbNow, _ := d.activeKeyboardInfo()
				d.onKeyboardChanged(kbNow)
				wasParked = false
			}
		}

		if !rescanning && d.w669KB != nil {
			if _, reconnected := d.w669KB.ProbeIfStale(); reconnected {
				kbNow, _ := d.activeKeyboardInfo()
				d.onKeyboardChanged(kbNow)
				wasParked = false
			}
		}

		orgbKB := d.orgb.Info()
		if !rescanning && !orgbKB.Connected && time.Since(lastConnAttempt) >= 1200*time.Millisecond {
			lastConnAttempt = time.Now()
			if err := d.orgb.Connect(d.orgbAddr); err == nil {
				kbNow, _ := d.activeKeyboardInfo()
				d.onKeyboardChanged(kbNow)
				wasParked = false
			}
		}

		kb, usingW669 := d.activeKeyboardInfo()

		audioSnap := d.audio.Snapshot()
		audioSt := d.audio.Status()
		if audioSt.Rev != d.lastAudioRev {
			d.lastAudioRev = audioSt.Rev
			d.mu.Lock()
			d.kbRev++
			d.mu.Unlock()
		}
		teleSnap := d.tele.Snapshot()
		var ambiGrid [][]colorutil.RGB
		if cfg.Mode == "ambilight" {
			ambiGrid = d.ambi.Grid()
		}

		tSec := time.Since(t0).Seconds()
		var leds []colorutil.RGB
		var syncCol colorutil.RGB
		parked := false
		if kb.Connected {
			leds, syncCol, parked = d.renderer.RenderFrame(cfg, kb, audioSnap, teleSnap, ambiGrid, tSec)
		}

		if !rescanning && kb.Connected && len(leds) > 0 {
			if !parked || !wasParked {
				var syncPtr *colorutil.RGB
				if cfg.AuraSync {
					syncPtr = &syncCol
				}
				var sendErr error
				if usingW669 && d.w669KB != nil {
					sendErr = d.w669KB.UpdateLEDs(leds)
					if syncPtr != nil && d.orgb != nil {
						_ = d.orgb.UpdateSyncOnly(*syncPtr)
					}
				} else {
					sendErr = d.orgb.UpdateKeyboardLEDs(leds, syncPtr)
				}
				if sendErr == nil {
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

		mouseInfo := d.activeMouseInfo()
		if mouseInfo.Connected != lastMouseConn {
			lastMouseConn = mouseInfo.Connected
			d.mu.Lock()
			d.kbRev++
			d.mu.Unlock()
		}

		previewMouseLEDs := make([]colorutil.RGB, config.DefaultMousePreviewZones)
		if cfg.MouseEnabled {
			zoneCount := max(config.DefaultMousePreviewZones, mouseInfo.NumLEDs)
			mouseZones, mouseHWCol, mouseParked := d.renderer.RenderMouseFrame(cfg, zoneCount, leds, syncCol, audioSnap, teleSnap, tSec)
			previewMouseLEDs = colorutil.ResampleZones(mouseZones, config.DefaultMousePreviewZones, mouseHWCol)

			if !rescanning {
				if mouseInfo.Backend == "openrgb" && mouseInfo.Connected {
					if !mouseParked || !wasMouseParked {
						if err := d.orgb.UpdateMouseLEDs(mouseZones, mouseHWCol, mouseParked); err == nil {
							wasMouseParked = mouseParked
						} else {
							wasMouseParked = false
						}
					}
				} else if d.holtekMouse != nil && (mouseInfo.Backend == "hid-04d9" || mouseInfo.Backend == "") {
					d.holtekMouse.Submit(mouseHWCol, cfg.MouseHWGradient, mouseParked)
					wasMouseParked = mouseParked
				}
			}
		} else {
			wasMouseParked = false
		}
		d.mu.Lock()
		d.lastMouseLEDs = previewMouseLEDs
		d.mu.Unlock()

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
				"leds":            leds,
				"mouse_leds":      previewMouseLEDs,
				"mouse_connected": mouseInfo.Connected,
				"aura":            syncCol,
				"rms":             audioSnap.RMS,
				"bass":            audioSnap.BassEnergy,
				"telemetry":       teleSnap,
				"parked":          parked,
				"connected":       kb.Connected,
				"rescanning":      isRescan,
				"kb_rev":          kbRev,
			})
			if err == nil {
				d.broadcast(msg)
			}
		}
	}
}
