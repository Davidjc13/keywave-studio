package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultORGBAddr          = "127.0.0.1:6742"
	DefaultStudioAddr        = "127.0.0.1:18742"
	DefaultMousePreviewZones = 8
)

type PaletteDef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
	Accent    string `json:"accent"`
	Backdrop  string `json:"backdrop"`
}

var BuiltinPalettes = []PaletteDef{
	{
		ID:        "sunset-twilight",
		Name:      "Sunset-Twilight",
		Primary:   "#7C3AED",
		Secondary: "#F43F5E",
		Accent:    "#F5A93B",
		Backdrop:  "#1C0E30",
	},
	{
		ID:        "cyberpunk",
		Name:      "Night City Neon",
		Primary:   "#00E5FF",
		Secondary: "#FF0055",
		Accent:    "#FCEE09",
		Backdrop:  "#081826",
	},
	{
		ID:        "aurora",
		Name:      "Northern Borealis",
		Primary:   "#059669",
		Secondary: "#38BDF8",
		Accent:    "#C084FC",
		Backdrop:  "#041E1C",
	},
	{
		ID:        "baldurs-gate",
		Name:      "Avernus Hellfire",
		Primary:   "#991B1B",
		Secondary: "#F97316",
		Accent:    "#FEF08A",
		Backdrop:  "#220806",
	},
	{
		ID:        "synthwave",
		Name:      "Outrun 1986",
		Primary:   "#4F46E5",
		Secondary: "#EC4899",
		Accent:    "#22D3EE",
		Backdrop:  "#130D2E",
	},
	{
		ID:        "cachy-emerald",
		Name:      "CachyOS Emerald",
		Primary:   "#0D9488",
		Secondary: "#10B981",
		Accent:    "#A7F3D0",
		Backdrop:  "#051F1B",
	},
	{
		ID:        "dracula-bloom",
		Name:      "Dracula Bloom",
		Primary:   "#6272A4",
		Secondary: "#BD93F9",
		Accent:    "#FF79C6",
		Backdrop:  "#161224",
	},
	{
		ID:        "sakura-tokyo",
		Name:      "Sakura Tokyo",
		Primary:   "#BE185D",
		Secondary: "#F472B6",
		Accent:    "#FDE68A",
		Backdrop:  "#210B16",
	},
	{
		ID:        "arctic-frost",
		Name:      "Arctic Frost",
		Primary:   "#1D4ED8",
		Secondary: "#38BDF8",
		Accent:    "#E0F2FE",
		Backdrop:  "#071426",
	},
	{
		ID:        "solar-eclipse",
		Name:      "Solar Eclipse",
		Primary:   "#7C2D12",
		Secondary: "#EA580C",
		Accent:    "#FACC15",
		Backdrop:  "#1F0D06",
	},
	{
		ID:        "acid-volt",
		Name:      "Acid Volt",
		Primary:   "#15803D",
		Secondary: "#84CC16",
		Accent:    "#FEF08A",
		Backdrop:  "#091C0D",
	},
	{
		ID:        "obsidian-white",
		Name:      "Obsidian White",
		Primary:   "#334155",
		Secondary: "#94A3B8",
		Accent:    "#F8FAFC",
		Backdrop:  "#0D1117",
	},
}

type GamePreset struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	UseCustomBg bool              `json:"use_custom_bg"`
	BgHex       string            `json:"bg_hex,omitempty"`
	Keys        map[int]string    `json:"keys"`
	KeyLabels   map[string]string `json:"key_labels,omitempty"`
}

type SavedPreset struct {
	Name            string         `json:"name"`
	Mode            string         `json:"mode"`
	Palette         string         `json:"palette"`
	Primary         string         `json:"primary"`
	Secondary       string         `json:"secondary"`
	Accent          string         `json:"accent"`
	WaveStyle       string         `json:"wave_style,omitempty"`
	WaveColorMode   string         `json:"wave_color_mode,omitempty"`
	WaveLineHex     string         `json:"wave_line_hex,omitempty"`
	WaveBgHex       string         `json:"wave_bg_hex,omitempty"`
	CustomUseBg     bool           `json:"custom_use_bg,omitempty"`
	CustomBgHex     string         `json:"custom_bg_hex,omitempty"`
	MouseEnabled    *bool          `json:"mouse_enabled,omitempty"`
	MouseStyle      string         `json:"mouse_style,omitempty"`
	MouseHWGradient *bool          `json:"mouse_hw_gradient,omitempty"`
	MouseColorMode  string         `json:"mouse_color_mode,omitempty"`
	MousePrimary    string         `json:"mouse_primary,omitempty"`
	MouseSecondary  string         `json:"mouse_secondary,omitempty"`
	MouseAccent     string         `json:"mouse_accent,omitempty"`
	MouseBgHex      string         `json:"mouse_bg_hex,omitempty"`
	Brightness      float64        `json:"brightness"`
	Speed           float64        `json:"speed"`
	Sensitivity     float64        `json:"sensitivity"`
	BgDim           float64        `json:"bg_dim"`
	CustomKeys      map[int]string `json:"custom_keys,omitempty"`
}

type StudioConfig struct {
	DeviceName       string         `json:"device_name"`                 // Empty = auto-select first keyboard
	AudioSource      string         `json:"audio_source,omitempty"`      // Empty = smart auto-follow active output (headphones/speakers)
	AudioSourceName  string         `json:"audio_source_name,omitempty"` // Human-readable label for manually selected audio channel
	Mode             string         `json:"mode"`                   // music, pulse, ambilight, aurora, matrix, ember, telemetry, gradient, custom, static
	Palette          string         `json:"palette"`
	Primary          string         `json:"primary"`
	Secondary        string         `json:"secondary"`
	Accent           string         `json:"accent"`
	RestingHex       string         `json:"resting_hex"`
	WaveStyle        string         `json:"wave_style"`      // area, line, osc, pulse
	WaveColorMode    string         `json:"wave_color_mode"` // palette, custom
	WaveLineHex      string         `json:"wave_line_hex"`
	WaveBgHex        string         `json:"wave_bg_hex"`
	CustomUseBg      bool           `json:"custom_use_bg"`
	CustomBgHex      string         `json:"custom_bg_hex"`
	ActiveGamePreset string         `json:"active_game_preset,omitempty"`
	Brightness       float64        `json:"brightness"`
	Speed            float64        `json:"speed"`
	Sensitivity      float64        `json:"sensitivity"`
	BgDim            float64        `json:"bg_dim"`
	IdleStandby      bool           `json:"idle_standby"`
	AuraSync         bool           `json:"aura_sync"`         // Syncs secondary non-mouse RGB devices (motherboard, strips, mat)
	MouseEnabled     bool           `json:"mouse_enabled"`     // Independent Mouse RGB Music Wave & Gradient control
	MouseStyle       string         `json:"mouse_style"`       // spectrum, vu, pulse, follow
	MouseHWGradient  bool           `json:"mouse_hw_gradient"` // Use onboard hardware spatial gradient wave when supported (e.g. 04d9:fc61)
	MouseColorMode   string         `json:"mouse_color_mode"`  // "sync" (match keyboard colors) or "custom" (independent mouse colors)
	MousePrimary     string         `json:"mouse_primary"`
	MouseSecondary   string         `json:"mouse_secondary"`
	MouseAccent      string         `json:"mouse_accent"`
	MouseBgHex       string         `json:"mouse_bg_hex"`
	MouseDevice      string         `json:"mouse_device,omitempty"`
	CustomKeys       map[int]string `json:"custom_keys"`
	GamePresets      []GamePreset   `json:"game_presets"`
	Presets          []SavedPreset  `json:"presets"`
}

func Default() StudioConfig {
	return StudioConfig{
		DeviceName:      "",
		Mode:            "music",
		Palette:         "sunset-twilight",
		Primary:         "#7C3AED",
		Secondary:       "#F43F5E",
		Accent:          "#F5A93B",
		RestingHex:      "#F5A93B",
		WaveStyle:       "area",
		WaveColorMode:   "palette",
		WaveLineHex:     "#38BDF8",
		WaveBgHex:       "#000000",
		CustomUseBg:     false,
		CustomBgHex:     "#000000",
		Brightness:      100,
		Speed:           100,
		Sensitivity:     110,
		BgDim:           22,
		IdleStandby:     true,
		AuraSync:        false,
		MouseEnabled:    false,
		MouseStyle:      "spectrum",
		MouseHWGradient: true,
		MouseColorMode:  "sync",
		MousePrimary:    "#00E5FF",
		MouseSecondary:  "#EC4899",
		MouseAccent:     "#F5A93B",
		MouseBgHex:      "#000000",
		CustomKeys:      map[int]string{},
		GamePresets:     []GamePreset{},
		Presets:         []SavedPreset{},
	}
}

func configFilePath() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		home, _ := os.UserHomeDir()
		cfgDir = filepath.Join(home, ".config")
	}
	primary := filepath.Join(cfgDir, "keywave-studio", "config.json")
	if _, err := os.Stat(primary); err == nil {
		return primary
	}
	// Migrate smoothly from earlier g512-studio config if present
	legacy := filepath.Join(cfgDir, "g512-studio", "config.json")
	if data, err := os.ReadFile(legacy); err == nil {
		_ = os.MkdirAll(filepath.Dir(primary), 0o755)
		_ = os.WriteFile(primary, data, 0o644)
	}
	return primary
}

func Normalize(cfg *StudioConfig) {
	cfg.AudioSource = strings.TrimSpace(cfg.AudioSource)
	cfg.AudioSourceName = strings.TrimSpace(cfg.AudioSourceName)
	if strings.EqualFold(cfg.AudioSource, "auto") || strings.EqualFold(cfg.AudioSource, "default") || cfg.AudioSource == "" {
		cfg.AudioSource = ""
		cfg.AudioSourceName = ""
	}
	switch cfg.WaveStyle {
	case "area", "line", "osc", "pulse":
	default:
		cfg.WaveStyle = "area"
	}
	switch cfg.WaveColorMode {
	case "palette", "custom":
	default:
		cfg.WaveColorMode = "palette"
	}
	switch cfg.MouseStyle {
	case "spectrum", "vu", "pulse", "follow":
	default:
		cfg.MouseStyle = "spectrum"
	}
	switch cfg.MouseColorMode {
	case "sync", "custom":
	default:
		cfg.MouseColorMode = "sync"
	}
	if !strings.HasPrefix(cfg.MousePrimary, "#") || len(cfg.MousePrimary) != 7 {
		cfg.MousePrimary = "#00E5FF"
	}
	if !strings.HasPrefix(cfg.MouseSecondary, "#") || len(cfg.MouseSecondary) != 7 {
		cfg.MouseSecondary = "#EC4899"
	}
	if !strings.HasPrefix(cfg.MouseAccent, "#") || len(cfg.MouseAccent) != 7 {
		cfg.MouseAccent = "#F5A93B"
	}
	if !strings.HasPrefix(cfg.MouseBgHex, "#") || len(cfg.MouseBgHex) != 7 {
		cfg.MouseBgHex = "#000000"
	}
	if !strings.HasPrefix(cfg.WaveLineHex, "#") || len(cfg.WaveLineHex) != 7 {
		cfg.WaveLineHex = "#38BDF8"
	}
	if !strings.HasPrefix(cfg.WaveBgHex, "#") || len(cfg.WaveBgHex) != 7 {
		cfg.WaveBgHex = "#000000"
	}
	if !strings.HasPrefix(cfg.CustomBgHex, "#") || len(cfg.CustomBgHex) != 7 {
		cfg.CustomBgHex = "#000000"
	}
	if cfg.CustomKeys == nil {
		cfg.CustomKeys = map[int]string{}
	}
	if cfg.GamePresets == nil {
		cfg.GamePresets = []GamePreset{}
	}
	if cfg.Presets == nil {
		cfg.Presets = []SavedPreset{}
	}
}

func Load() StudioConfig {
	cfg := Default()
	data, err := os.ReadFile(configFilePath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	Normalize(&cfg)
	return cfg
}

func Save(cfg StudioConfig) error {
	p := configFilePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

func SlugifyPresetID(name string) string {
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
