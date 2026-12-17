package studio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gioui.org/io/key"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
)

func TestHexAndHSVRoundTrip(t *testing.T) {
	samples := []string{"#7C3AED", "#38BDF8", "#F43F5E", "#F5A93B", "#10B981", "#000000", "#FFFFFF"}
	for _, hex := range samples {
		if !IsValidHex(hex) {
			t.Fatalf("expected valid hex for %s", hex)
		}
		c := HexToNRGBA(hex)
		if got := NRGBAToHex(c); got != hex {
			t.Fatalf("HexToNRGBA/NRGBAToHex mismatch: want %s, got %s", hex, got)
		}
		h, s, v := NRGBAToHSV(c)
		c2 := HSVToNRGBA(h, s, v)
		dr := int(c.R) - int(c2.R)
		dg := int(c.G) - int(c2.G)
		db := int(c.B) - int(c2.B)
		if dr < -1 || dr > 1 || dg < -1 || dg > 1 || db < -1 || db > 1 {
			t.Fatalf("HSV round-trip drift for %s: orig=%+v got=%+v", hex, c, c2)
		}
	}
	if IsValidHex("not-a-hex") || IsValidHex("#12345") {
		t.Fatalf("expected invalid hex to be rejected")
	}
}

func TestResolveKeyNameToLEDs(t *testing.T) {
	kb := openrgb.KeyboardInfo{
		LEDNames: []string{"Key: Escape", "Key: W", "Key: Space", "Key: Left Shift", "Key: Right Shift"},
		Cells: []openrgb.KeyCell{
			{LED: 0, Label: "ESC"},
			{LED: 1, Label: "W"},
			{LED: 2, Label: "SPACE"},
			{LED: 3, Label: "SHIFT"},
			{LED: 4, Label: "SHIFT"},
		},
	}

	if got := ResolveKeyNameToLEDs(key.NameEscape, kb); len(got) != 1 || got[0] != 0 {
		t.Fatalf("Escape expected [0], got %v", got)
	}
	if got := ResolveKeyNameToLEDs(key.Name("W"), kb); len(got) != 1 || got[0] != 1 {
		t.Fatalf("W expected [1], got %v", got)
	}
	if got := ResolveKeyNameToLEDs(key.NameSpace, kb); len(got) != 1 || got[0] != 2 {
		t.Fatalf("Space expected [2], got %v", got)
	}
	if got := ResolveKeyNameToLEDs(key.NameShift, kb); len(got) == 0 || got[0] != 3 {
		t.Fatalf("Shift expected [3], got %v", got)
	}
}

func TestParseSSELine(t *testing.T) {
	if _, ok := ParseSSELine([]byte(": keepalive")); ok {
		t.Fatalf("comment line should not parse as SSE frame")
	}
	line := []byte(`data: {"rms":0.42,"parked":true,"kb_rev":7,"leds":[{"r":255,"g":10,"b":20}]}`)
	f, ok := ParseSSELine(line)
	if !ok {
		t.Fatalf("expected valid SSE frame")
	}
	if f.RMS != 0.42 || !f.Parked || f.KBRev != 7 || len(f.LEDs) != 1 || f.LEDs[0] != (colorutil.RGB{R: 255, G: 10, B: 20}) {
		t.Fatalf("unexpected parsed frame: %+v", f)
	}
}

func TestAPIClientRefreshAndPatch(t *testing.T) {
	cfg := config.Default()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(StateResponse{
			Config:   cfg,
			Keyboard: openrgb.KeyboardInfo{Name: "Test KB", Connected: true, NumLEDs: 4, Rows: 1, Cols: 4},
			KBRev:    3,
			Palettes: config.BuiltinPalettes,
		})
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		_ = json.NewDecoder(r.Body).Decode(&patch)
		if m, ok := patch["mode"].(string); ok {
			cfg.Mode = m
		}
		_ = json.NewEncoder(w).Encode(cfg)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	invalidated := 0
	cl := NewClient(srv.URL, func() { invalidated++ })
	if err := cl.RefreshState(); err != nil {
		t.Fatalf("RefreshState failed: %v", err)
	}
	snap := cl.Snapshot()
	if !snap.Loaded || snap.Keyboard.Name != "Test KB" || snap.KBRev != 3 {
		t.Fatalf("unexpected snapshot after refresh: %+v", snap)
	}
	if err := cl.PatchConfig(map[string]any{"mode": "aurora"}); err != nil {
		t.Fatalf("PatchConfig failed: %v", err)
	}
	if got := cl.Snapshot().Config.Mode; got != "aurora" {
		t.Fatalf("expected mode 'aurora', got %q", got)
	}
	if invalidated < 2 {
		t.Fatalf("expected invalidate callback called >=2 times, got %d", invalidated)
	}
}
