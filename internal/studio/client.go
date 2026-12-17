package studio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/mouse"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
	"github.com/Davidjc13/keywave-studio/internal/telemetry"
)

// StateResponse mirrors the JSON payload returned by GET /api/state.
type StateResponse struct {
	Config     config.StudioConfig  `json:"config"`
	Keyboard   openrgb.KeyboardInfo `json:"keyboard"`
	Mouse      mouse.Info           `json:"mouse"`
	Audio      audio.Status         `json:"audio"`
	KBRev      uint64               `json:"kb_rev"`
	Rescanning bool                 `json:"rescanning"`
	Palettes   []config.PaletteDef  `json:"palettes"`
	LEDs       []colorutil.RGB      `json:"leds"`
	MouseLEDs  []colorutil.RGB      `json:"mouse_leds"`
	Telemetry  telemetry.Snapshot   `json:"telemetry"`
}

// StreamFrame mirrors the JSON payload pushed over GET /api/stream (SSE).
type StreamFrame struct {
	LEDs           []colorutil.RGB    `json:"leds"`
	MouseLEDs      []colorutil.RGB    `json:"mouse_leds"`
	MouseConnected bool               `json:"mouse_connected"`
	Aura           colorutil.RGB      `json:"aura"`
	RMS            float64            `json:"rms"`
	Bass           float64            `json:"bass"`
	Telemetry      telemetry.Snapshot `json:"telemetry"`
	Parked         bool               `json:"parked"`
	Connected      *bool              `json:"connected"`
	Rescanning     bool               `json:"rescanning"`
	KBRev          uint64             `json:"kb_rev"`
}

// Snapshot is an immutable point-in-time view of daemon state for rendering a UI frame.
type Snapshot struct {
	Loaded        bool
	StreamOnline  bool
	Config        config.StudioConfig
	Keyboard      openrgb.KeyboardInfo
	Mouse         mouse.Info
	Audio         audio.Status
	Palettes      []config.PaletteDef
	LEDs          []colorutil.RGB
	MouseLEDs     []colorutil.RGB
	Aura          colorutil.RGB
	RMS           float64
	Bass          float64
	Telemetry     telemetry.Snapshot
	Parked        bool
	Connected     bool
	Rescanning    bool
	KBRev         uint64
	LastError     string
	AudioUpdating bool
}

// Client manages HTTP/SSE communication with the local KeyWave Studio daemon.
type Client struct {
	baseURL    string
	httpClient *http.Client

	mu           sync.RWMutex
	snap         Snapshot
	refreshing   bool
	onInvalidate func()
}

// NewClient creates a studio daemon client pointing at baseURL (e.g. "http://127.0.0.1:18742").
func NewClient(baseURL string, onInvalidate func()) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		snap: Snapshot{
			Config:   config.Default(),
			Palettes: config.BuiltinPalettes,
		},
		onInvalidate: onInvalidate,
	}
}

func (c *Client) notify() {
	if c.onInvalidate != nil {
		c.onInvalidate()
	}
}

// Snapshot returns a safe copy of the current daemon state for UI rendering.
func (c *Client) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

// RefreshState fetches /api/state and updates the local snapshot.
func (c *Client) RefreshState() error {
	c.mu.Lock()
	if c.refreshing {
		c.mu.Unlock()
		return nil
	}
	c.refreshing = true
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		c.refreshing = false
		c.mu.Unlock()
	}()

	resp, err := c.httpClient.Get(c.baseURL + "/api/state")
	if err != nil {
		c.mu.Lock()
		c.snap.LastError = err.Error()
		c.mu.Unlock()
		c.notify()
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("state HTTP %d", resp.StatusCode)
		c.mu.Lock()
		c.snap.LastError = err.Error()
		c.mu.Unlock()
		c.notify()
		return err
	}

	var st StateResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return err
	}

	c.mu.Lock()
	c.snap.Loaded = true
	c.snap.Config = st.Config
	c.snap.Keyboard = st.Keyboard
	c.snap.Mouse = st.Mouse
	c.snap.Audio = st.Audio
	c.snap.KBRev = st.KBRev
	c.snap.Rescanning = st.Rescanning
	c.snap.Connected = st.Keyboard.Connected
	if len(st.Palettes) > 0 {
		c.snap.Palettes = st.Palettes
	}
	if len(st.LEDs) > 0 {
		c.snap.LEDs = st.LEDs
	}
	if len(st.MouseLEDs) > 0 {
		c.snap.MouseLEDs = st.MouseLEDs
	}
	c.snap.Telemetry = st.Telemetry
	c.snap.LastError = ""
	c.mu.Unlock()

	c.notify()
	return nil
}

// PatchConfig sends a partial configuration update to POST /api/config.
func (c *Client) PatchConfig(patch map[string]any) error {
	return c.postConfigEndpoint("/api/config", patch, 5*time.Second)
}

// Paint sends per-key paint, erase, clear, or template actions to POST /api/paint.
func (c *Client) Paint(leds []int, color string, clear bool, template string) error {
	payload := map[string]any{}
	if len(leds) > 0 {
		payload["leds"] = leds
	}
	if color != "" {
		payload["color"] = color
	}
	if clear {
		payload["clear"] = true
	}
	if template != "" {
		payload["template"] = template
	}
	return c.postConfigEndpoint("/api/paint", payload, 5*time.Second)
}

// GamePresetOp runs save/load/delete on POST /api/game-preset.
func (c *Client) GamePresetOp(action, name, id string) error {
	return c.postConfigEndpoint("/api/game-preset", map[string]any{
		"action": action,
		"name":   name,
		"id":     id,
	}, 5*time.Second)
}

// PresetOp runs save/load/delete on POST /api/preset.
func (c *Client) PresetOp(action, name string) error {
	return c.postConfigEndpoint("/api/preset", map[string]any{
		"action": action,
		"name":   name,
	}, 5*time.Second)
}

// Rescan triggers a hardware USB/HID rescan via POST /api/rescan.
func (c *Client) Rescan() error {
	c.mu.Lock()
	c.snap.Rescanning = true
	c.mu.Unlock()
	c.notify()

	cl := &http.Client{Timeout: 20 * time.Second}
	resp, err := cl.Post(c.baseURL+"/api/rescan", "application/json", bytes.NewReader([]byte("{}")))
	if err == nil {
		_ = resp.Body.Close()
	}
	_ = c.RefreshState()

	c.mu.Lock()
	c.snap.Rescanning = false
	c.mu.Unlock()
	c.notify()
	return err
}

// RefreshAudio refreshes the list of available audio output devices.
func (c *Client) RefreshAudio() error {
	c.mu.Lock()
	c.snap.AudioUpdating = true
	c.mu.Unlock()
	c.notify()

	defer func() {
		c.mu.Lock()
		c.snap.AudioUpdating = false
		c.mu.Unlock()
		c.notify()
	}()

	resp, err := c.httpClient.Post(c.baseURL+"/api/audio-refresh", "application/json", bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		var st audio.Status
		if err := json.NewDecoder(resp.Body).Decode(&st); err == nil {
			c.mu.Lock()
			c.snap.Audio = st
			c.mu.Unlock()
			c.notify()
			return nil
		}
	}
	return c.RefreshState()
}

func (c *Client) postConfigEndpoint(path string, payload any, timeout time.Duration) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	cl := c.httpClient
	if timeout != cl.Timeout {
		cl = &http.Client{Timeout: timeout}
	}
	resp, err := cl.Post(c.baseURL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s HTTP %d", path, resp.StatusCode)
	}
	var cfg config.StudioConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return err
	}
	c.mu.Lock()
	c.snap.Config = cfg
	c.mu.Unlock()
	c.notify()
	return nil
}

// ParseSSELine parses a single SSE "data: {...}" line into a StreamFrame.
func ParseSSELine(line []byte) (StreamFrame, bool) {
	trimmed := bytes.TrimSpace(line)
	if !bytes.HasPrefix(trimmed, []byte("data:")) {
		return StreamFrame{}, false
	}
	payload := bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("data:")))
	if len(payload) == 0 {
		return StreamFrame{}, false
	}
	var frame StreamFrame
	if err := json.Unmarshal(payload, &frame); err != nil {
		return StreamFrame{}, false
	}
	return frame, true
}

// StartStream subscribes to GET /api/stream until ctx is cancelled, automatically reconnecting on error.
func (c *Client) StartStream(ctx context.Context) {
	go func() {
		streamClient := &http.Client{}
		for {
			if ctx.Err() != nil {
				return
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/stream", nil)
			if err != nil {
				return
			}
			resp, err := streamClient.Do(req)
			if err != nil {
				c.mu.Lock()
				c.snap.StreamOnline = false
				c.mu.Unlock()
				c.notify()
				select {
				case <-ctx.Done():
					return
				case <-time.After(900 * time.Millisecond):
					continue
				}
			}

			c.mu.Lock()
			c.snap.StreamOnline = true
			c.mu.Unlock()
			c.notify()

			scanner := bufio.NewScanner(resp.Body)
			scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
			for scanner.Scan() {
				frame, ok := ParseSSELine(scanner.Bytes())
				if !ok {
					continue
				}
				needRefresh := false
				c.mu.Lock()
				if frame.KBRev != c.snap.KBRev {
					needRefresh = true
				}
				if len(frame.LEDs) > 0 {
					c.snap.LEDs = frame.LEDs
				}
				if len(frame.MouseLEDs) > 0 {
					c.snap.MouseLEDs = frame.MouseLEDs
				}
				c.snap.Aura = frame.Aura
				c.snap.RMS = frame.RMS
				c.snap.Bass = frame.Bass
				c.snap.Telemetry = frame.Telemetry
				c.snap.Parked = frame.Parked
				c.snap.Rescanning = frame.Rescanning
				if frame.Connected != nil {
					c.snap.Connected = *frame.Connected
				}
				c.mu.Unlock()

				if needRefresh {
					go func() { _ = c.RefreshState() }()
				}
				c.notify()
			}
			_ = resp.Body.Close()

			c.mu.Lock()
			c.snap.StreamOnline = false
			c.mu.Unlock()
			c.notify()

			select {
			case <-ctx.Done():
				return
			case <-time.After(750 * time.Millisecond):
			}
		}
	}()
}
