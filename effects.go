package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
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
	Name          string         `json:"name"`
	Mode          string         `json:"mode"`
	Palette       string         `json:"palette"`
	Primary       string         `json:"primary"`
	Secondary     string         `json:"secondary"`
	Accent        string         `json:"accent"`
	WaveStyle     string         `json:"wave_style,omitempty"`
	WaveColorMode string         `json:"wave_color_mode,omitempty"`
	WaveLineHex   string         `json:"wave_line_hex,omitempty"`
	WaveBgHex     string         `json:"wave_bg_hex,omitempty"`
	CustomUseBg   bool           `json:"custom_use_bg,omitempty"`
	CustomBgHex   string         `json:"custom_bg_hex,omitempty"`
	Brightness    float64        `json:"brightness"`
	Speed         float64        `json:"speed"`
	Sensitivity   float64        `json:"sensitivity"`
	BgDim         float64        `json:"bg_dim"`
	CustomKeys    map[int]string `json:"custom_keys,omitempty"`
}

type StudioConfig struct {
	DeviceName       string         `json:"device_name"` // Empty = auto-select first keyboard
	Mode             string         `json:"mode"`        // music, ambilight, aurora, matrix, ember, telemetry, gradient, custom, static
	Palette          string         `json:"palette"`
	Primary          string         `json:"primary"`
	Secondary        string         `json:"secondary"`
	Accent           string         `json:"accent"`
	RestingHex       string         `json:"resting_hex"`
	WaveStyle        string         `json:"wave_style"`      // area, line, osc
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
	AuraSync         bool           `json:"aura_sync"` // Syncs any secondary RGB devices (motherboard, mouse, strips, mat)
	CustomKeys       map[int]string `json:"custom_keys"`
	GamePresets      []GamePreset   `json:"game_presets"`
	Presets          []SavedPreset  `json:"presets"`
}

func DefaultConfig() StudioConfig {
	return StudioConfig{
		DeviceName:    "",
		Mode:          "music",
		Palette:       "sunset-twilight",
		Primary:       "#7C3AED",
		Secondary:     "#F43F5E",
		Accent:        "#F5A93B",
		RestingHex:    "#F5A93B",
		WaveStyle:     "area",
		WaveColorMode: "palette",
		WaveLineHex:   "#38BDF8",
		WaveBgHex:     "#000000",
		CustomUseBg:   false,
		CustomBgHex:   "#000000",
		Brightness:    100,
		Speed:         100,
		Sensitivity:   110,
		BgDim:         22,
		IdleStandby:   true,
		AuraSync:      false,
		CustomKeys:    map[int]string{},
		GamePresets:   []GamePreset{},
		Presets:       []SavedPreset{},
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

func normalizeConfig(cfg *StudioConfig) {
	switch cfg.WaveStyle {
	case "area", "line", "osc":
	default:
		cfg.WaveStyle = "area"
	}
	switch cfg.WaveColorMode {
	case "palette", "custom":
	default:
		cfg.WaveColorMode = "palette"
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

func LoadConfig() StudioConfig {
	cfg := DefaultConfig()
	data, err := os.ReadFile(configFilePath())
	if err != nil {
		return cfg
	}
	_ = json.Unmarshal(data, &cfg)
	normalizeConfig(&cfg)
	return cfg
}

func SaveConfig(cfg StudioConfig) error {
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

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseHex(hexStr string, fallback RGB) RGB {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) != 6 {
		return fallback
	}
	var r, g, b uint8
	_, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b)
	if err != nil {
		return fallback
	}
	return RGB{R: r, G: g, B: b}
}

func lerpRGB(a, b RGB, t float64) RGB {
	t = clampF(t, 0, 1)
	return RGB{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
	}
}

func scaleRGB(c RGB, factor float64) RGB {
	factor = clampF(factor, 0, 2)
	return RGB{
		R: uint8(clampF(float64(c.R)*factor, 0, 255)),
		G: uint8(clampF(float64(c.G)*factor, 0, 255)),
		B: uint8(clampF(float64(c.B)*factor, 0, 255)),
	}
}

func gradient3(cLow, cMid, cHigh RGB, t float64) RGB {
	t = clampF(t, 0, 1)
	if t < 0.5 {
		return lerpRGB(cLow, cMid, t*2.0)
	}
	return lerpRGB(cMid, cHigh, (t-0.5)*2.0)
}

func boostSaturation(c RGB, boost float64) RGB {
	rf, gf, bf := float64(c.R)/255.0, float64(c.G)/255.0, float64(c.B)/255.0
	lum := 0.299*rf + 0.587*gf + 0.114*bf
	rf = clampF(lum+(rf-lum)*boost, 0, 1)
	gf = clampF(lum+(gf-lum)*boost, 0, 1)
	bf = clampF(lum+(bf-lum)*boost, 0, 1)
	return RGB{R: uint8(rf * 255), G: uint8(gf * 255), B: uint8(bf * 255)}
}

type EffectRenderer struct {
	dropY     []float64
	dropSpeed []float64
	emberHeat [][]float64
	idleBlend float64
	rng       *rand.Rand
}

func NewEffectRenderer(rows, cols int) *EffectRenderer {
	er := &EffectRenderer{
		idleBlend: 1.0,
		rng:       rand.New(rand.NewSource(42)),
	}
	er.ensureGrid(rows, cols)
	return er
}

func (er *EffectRenderer) ensureGrid(rows, cols int) {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	if len(er.dropY) != cols {
		er.dropY = make([]float64, cols)
		er.dropSpeed = make([]float64, cols)
		for c := 0; c < cols; c++ {
			er.dropY[c] = -er.rng.Float64() * float64(rows)
			er.dropSpeed[c] = 0.12 + er.rng.Float64()*0.20
		}
	}
	if len(er.emberHeat) != rows || (rows > 0 && len(er.emberHeat[0]) != cols) {
		er.emberHeat = make([][]float64, rows)
		for r := 0; r < rows; r++ {
			er.emberHeat[r] = make([]float64, cols)
		}
	}
}

func (er *EffectRenderer) RenderFrame(
	cfg StudioConfig,
	kb KeyboardInfo,
	audio AudioSnapshot,
	tele TelemetrySnapshot,
	ambi [][]RGB,
	tSec float64,
) (leds []RGB, syncCol RGB, parkedIdle bool) {
	n := kb.NumLEDs
	if n <= 0 {
		return nil, RGB{}, false
	}
	rows, cols := max(1, kb.Rows), max(1, kb.Cols)
	er.ensureGrid(rows, cols)
	leds = make([]RGB, n)

	cPri := parseHex(cfg.Primary, RGB{124, 58, 237})
	cSec := parseHex(cfg.Secondary, RGB{244, 63, 94})
	cAcc := parseHex(cfg.Accent, RGB{245, 169, 59})
	cRest := parseHex(cfg.RestingHex, RGB{245, 169, 59})

	bright := clampF(cfg.Brightness/100.0, 0.0, 1.0)
	spd := clampF(cfg.Speed/100.0, 0.1, 2.5)
	bgScale := clampF(cfg.BgDim/100.0, 0.0, 0.65)
	bgCol := scaleRGB(cPri, bgScale*0.55)

	switch cfg.Mode {
	case "static":
		col := scaleRGB(cAcc, bright)
		for i := range leds {
			leds[i] = col
		}
		return leds, col, false

	case "gradient":
		phase := tSec * spd * 0.45
		for _, cell := range kb.Cells {
			u := float64(cell.Col)/float64(max(1, cols-1)) + 0.15*float64(cell.Row)/float64(max(1, rows-1))
			wave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*0.85-phase))
			c := gradient3(cPri, cSec, cAcc, wave)
			leds[cell.LED] = scaleRGB(c, bright)
		}
		syncCol = scaleRGB(gradient3(cPri, cSec, cAcc, 0.5+0.5*math.Sin(phase*2*math.Pi)), bright)
		return leds, syncCol, false

	case "aurora":
		tt := tSec * spd * 1.15
		for _, cell := range kb.Cells {
			nx := float64(cell.Col) / float64(max(1, cols-1))
			ny := float64(cell.Row) / float64(max(1, rows-1))
			v1 := math.Sin(nx*4.2 + tt)
			v2 := math.Sin(ny*3.1 - tt*0.8 + nx*1.7)
			v3 := math.Sin((nx+ny)*3.6 + tt*0.6)
			val := clampF(0.5+0.22*(v1+v2+0.6*v3), 0, 1)
			c := gradient3(cPri, cSec, cAcc, val)
			c = lerpRGB(bgCol, c, 0.35+0.65*val)
			leds[cell.LED] = scaleRGB(c, bright)
		}
		syncCol = scaleRGB(gradient3(cPri, cSec, cAcc, 0.5+0.5*math.Sin(tt)), bright)
		return leds, syncCol, false

	case "matrix":
		for c := 0; c < cols; c++ {
			er.dropY[c] += er.dropSpeed[c] * spd * 1.35
			if er.dropY[c] > float64(rows)+3.5 {
				er.dropY[c] = -0.5 - er.rng.Float64()*3.0
				er.dropSpeed[c] = 0.11 + er.rng.Float64()*0.22
			}
		}
		for i := range leds {
			leds[i] = scaleRGB(bgCol, bright*0.5)
		}
		for _, cell := range kb.Cells {
			dist := er.dropY[cell.Col] - float64(cell.Row)
			var col RGB
			if dist >= -0.35 && dist < 0.75 {
				col = lerpRGB(cSec, RGB{255, 250, 230}, 0.65)
			} else if dist >= 0.75 && dist < 3.6 {
				fade := 1.0 - (dist-0.75)/2.85
				col = lerpRGB(bgCol, cAcc, fade*fade)
			} else {
				col = scaleRGB(bgCol, 0.55)
			}
			leds[cell.LED] = scaleRGB(col, bright)
		}
		syncCol = scaleRGB(cAcc, bright*0.8)
		return leds, syncCol, false

	case "ember":
		for c := 0; c < cols; c++ {
			target := 0.55 + 0.45*er.rng.Float64()
			er.emberHeat[rows-1][c] = 0.72*er.emberHeat[rows-1][c] + 0.28*target
		}
		cool := 0.14 / clampF(spd, 0.4, 2.0)
		for r := 0; r < rows-1; r++ {
			for c := 0; c < cols; c++ {
				left := er.emberHeat[r+1][max(0, c-1)]
				mid := er.emberHeat[r+1][c]
				right := er.emberHeat[r+1][min(cols-1, c+1)]
				avg := 0.22*left + 0.56*mid + 0.22*right
				flicker := (er.rng.Float64() - 0.5) * 0.08 * spd
				er.emberHeat[r][c] = clampF(0.60*er.emberHeat[r][c]+0.40*(avg-cool+flicker), 0, 1)
			}
		}
		for _, cell := range kb.Cells {
			h := er.emberHeat[cell.Row][cell.Col]
			var c RGB
			if h < 0.15 {
				c = lerpRGB(RGB{10, 4, 12}, cPri, h/0.15*0.5)
			} else {
				c = gradient3(cPri, cSec, cAcc, (h-0.15)/0.85)
			}
			leds[cell.LED] = scaleRGB(c, bright)
		}
		syncCol = scaleRGB(cSec, bright)
		return leds, syncCol, false

	case "ambilight":
		var sumR, sumG, sumB, cnt int
		for _, cell := range kb.Cells {
			c := cAcc
			if cell.Row < len(ambi) && cell.Col < len(ambi[cell.Row]) {
				c = ambi[cell.Row][cell.Col]
			}
			leds[cell.LED] = scaleRGB(c, bright)
			sumR += int(c.R)
			sumG += int(c.G)
			sumB += int(c.B)
			cnt++
		}
		if cnt > 0 {
			syncCol = scaleRGB(RGB{uint8(sumR / cnt), uint8(sumG / cnt), uint8(sumB / cnt)}, bright)
		}
		return leds, syncCol, false

	case "telemetry":
		// Universal Layout-Adaptive Telemetry HUD:
		// - Single-row / multi-zone boards: left third = CPU, mid third = RAM, right third = GPU Temp
		// - Any matrix board (60%, 75%, TKL, Full-size):
		//     Row 0 = CPU bar, Row 1 = RAM bar, rightmost ~20% columns = GPU/Thermal glow
		gpuT := clampF((tele.GPUTemp-35.0)/47.0, 0, 1)
		gpuCol := gradient3(RGB{16, 185, 129}, RGB{245, 169, 59}, RGB{244, 63, 94}, gpuT)
		breath := 0.65 + 0.35*math.Sin(tSec*spd*1.8)
		gpuStartCol := max(1, cols-max(3, cols/5))
		barCols := max(1, gpuStartCol-1)

		for _, cell := range kb.Cells {
			var c RGB
			if rows == 1 {
				u := float64(cell.Col) / float64(max(1, cols-1))
				if u < 0.34 {
					c = gradient3(RGB{52, 211, 153}, cAcc, RGB{244, 63, 94}, tele.CPUPct/100.0)
				} else if u < 0.67 {
					c = lerpRGB(cPri, cAcc, tele.RAMPct/100.0)
				} else {
					c = gpuCol
				}
			} else if cell.Col >= gpuStartCol {
				pulse := 0.72 + 0.28*math.Sin(tSec*3.0*(0.5+tele.GPUPct/100.0))
				c = scaleRGB(gpuCol, pulse)
			} else if cell.Row == 0 {
				pct := float64(cell.Col+1) / float64(barCols) * 100.0
				if tele.CPUPct >= pct-5.0 {
					c = gradient3(RGB{52, 211, 153}, cAcc, RGB{244, 63, 94}, float64(cell.Col)/float64(max(1, barCols-1)))
				} else {
					c = bgCol
				}
			} else if cell.Row == 1 {
				pct := float64(cell.Col+1) / float64(barCols) * 100.0
				if tele.RAMPct >= pct-5.0 {
					c = lerpRGB(cPri, cAcc, float64(cell.Col)/float64(max(1, barCols-1)))
				} else {
					c = bgCol
				}
			} else {
				c = scaleRGB(lerpRGB(bgCol, cPri, 0.35), breath)
			}
			leds[cell.LED] = scaleRGB(c, bright)
		}
		syncCol = scaleRGB(gpuCol, bright)
		return leds, syncCol, false

	case "custom":
		baseSrc := bgCol
		if cfg.CustomUseBg {
			baseSrc = parseHex(cfg.CustomBgHex, RGB{})
		}
		base := scaleRGB(baseSrc, bright)
		for i := range leds {
			leds[i] = base
		}
		for ledID, hexCol := range cfg.CustomKeys {
			if ledID >= 0 && ledID < n {
				leds[ledID] = scaleRGB(parseHex(hexCol, cAcc), bright)
			}
		}
		syncCol = scaleRGB(cAcc, bright)
		return leds, syncCol, false

	default: // "music" — Universal N-Column × M-Row Audio Wave (Area, Spectrum Line, Oscilloscope)
		if cfg.IdleStandby && audio.SilentSecs > 1.8 {
			er.idleBlend = math.Min(1.0, er.idleBlend+0.07)
		} else {
			er.idleBlend = math.Max(0.0, er.idleBlend-0.20)
		}

		if cfg.IdleStandby && er.idleBlend >= 0.999 {
			rest := scaleRGB(cRest, bright)
			for i := range leds {
				leds[i] = rest
			}
			return leds, rest, true
		}

		useCustomColors := cfg.WaveColorMode == "custom"
		cLine := parseHex(cfg.WaveLineHex, cAcc)
		musicBg := bgCol
		if useCustomColors || cfg.WaveStyle == "line" || cfg.WaveStyle == "osc" {
			musicBg = parseHex(cfg.WaveBgHex, bgCol)
		}

		// Single-row / single-zone boards pulse intensity & color directly with audio
		if rows == 1 {
			for _, cell := range kb.Cells {
				lvl := audio.BassEnergy
				if cfg.WaveStyle == "osc" {
					if cell.Col < len(audio.Wave) {
						lvl = math.Abs(audio.Wave[cell.Col])
					}
				} else if cell.Col < len(audio.Bands) {
					lvl = audio.Bands[cell.Col]
				}
				fg := gradient3(cPri, cSec, cAcc, lvl)
				if useCustomColors {
					fg = cLine
				}
				c := lerpRGB(musicBg, fg, clampF(lvl*1.15, 0, 1))
				if er.idleBlend > 0.001 {
					c = lerpRGB(c, cRest, er.idleBlend)
				}
				leds[cell.LED] = scaleRGB(c, bright)
			}
			baseSync := gradient3(cPri, cSec, cAcc, clampF(audio.BassEnergy, 0, 1))
			if useCustomColors {
				baseSync = cLine
			}
			syncCol = scaleRGB(baseSync, bright*clampF(0.35+audio.BassEnergy*0.85, 0.25, 1.0))
			return leds, syncCol, false
		}

		for i := range leds {
			leds[i] = scaleRGB(musicBg, bright)
		}

		if cfg.WaveStyle == "line" || cfg.WaveStyle == "osc" {
			yCol := make([]float64, cols)
			maxRowF := float64(rows - 1)
			midRow := maxRowF * 0.5
			for c := 0; c < cols; c++ {
				if cfg.WaveStyle == "osc" {
					w := 0.0
					if c < len(audio.Wave) {
						w = clampF(audio.Wave[c], -1.0, 1.0)
					}
					yCol[c] = midRow + w*midRow
				} else {
					b := 0.0
					if c < len(audio.Bands) {
						b = clampF(audio.Bands[c], 0.0, 1.0)
					}
					yCol[c] = b * maxRowF
				}
			}

			segLo := make([]float64, cols)
			segHi := make([]float64, cols)
			for c := 0; c < cols; c++ {
				y := yCol[c]
				yL, yR := y, y
				if c > 0 {
					yL = 0.5 * (yCol[c-1] + y)
				}
				if c+1 < cols {
					yR = 0.5 * (y + yCol[c+1])
				}
				segLo[c] = math.Min(y, math.Min(yL, yR))
				segHi[c] = math.Max(y, math.Max(yL, yR))
			}

			const lineRadius = 0.92
			for _, cell := range kb.Cells {
				rowFromBottom := float64((rows - 1) - cell.Row)
				minDist := 999.0
				spans := cell.Span
				if len(spans) == 0 {
					spans = []int{cell.Col}
				}
				for _, sc := range spans {
					if sc < 0 || sc >= cols {
						continue
					}
					var d float64
					if rowFromBottom < segLo[sc] {
						d = segLo[sc] - rowFromBottom
					} else if rowFromBottom > segHi[sc] {
						d = rowFromBottom - segHi[sc]
					}
					if d < minDist {
						minDist = d
					}
				}

				c := musicBg
				if minDist < lineRadius {
					t := (lineRadius - minDist) / lineRadius
					intensity := math.Sin(t * math.Pi * 0.5)
					fg := cLine
					if !useCustomColors {
						colRatio := float64(cell.Col) / float64(max(1, cols-1))
						rowRatio := rowFromBottom / float64(max(1, rows-1))
						fg = gradient3(cPri, cSec, cAcc, clampF(0.45*colRatio+0.55*rowRatio, 0, 1))
					}
					c = lerpRGB(musicBg, fg, intensity)
				}
				if er.idleBlend > 0.001 {
					c = lerpRGB(c, cRest, er.idleBlend)
				}
				leds[cell.LED] = scaleRGB(c, bright)
			}

			bassPulse := clampF(0.35+audio.BassEnergy*0.85, 0.25, 1.0)
			baseSync := gradient3(cPri, cSec, cAcc, clampF(audio.BassEnergy, 0, 1))
			if useCustomColors {
				baseSync = cLine
			}
			syncCol = scaleRGB(baseSync, bright*bassPulse)
			if er.idleBlend > 0.001 {
				syncCol = lerpRGB(syncCol, scaleRGB(cRest, bright), er.idleBlend)
			}
			return leds, syncCol, false
		}

		peakCap := RGB{253, 230, 138}
		for _, cell := range kb.Cells {
			lvl := 0.0
			pk := 0.0
			for _, sc := range cell.Span {
				if sc >= 0 && sc < len(audio.Bands) {
					if audio.Bands[sc] > lvl {
						lvl = audio.Bands[sc]
					}
					if audio.Peaks[sc] > pk {
						pk = audio.Peaks[sc]
					}
				}
			}
			lvl *= float64(rows)
			pk *= float64(rows)

			rowFromBottom := float64((rows - 1) - cell.Row)
			rowRatio := float64((rows-1)-cell.Row) / float64(max(1, rows-1))
			barColor := gradient3(cPri, cSec, cAcc, rowRatio)
			if useCustomColors {
				barColor = cLine
			}

			var c RGB
			if lvl >= rowFromBottom+1.0 {
				c = barColor
			} else if lvl > rowFromBottom {
				c = lerpRGB(musicBg, barColor, lvl-rowFromBottom)
			} else {
				c = musicBg
			}

			if !useCustomColors {
				pkRow := (rows - 1) - min(rows-1, int(math.Round(pk-0.45)))
				if pk > 0.85 && cell.Row == pkRow && lvl < rowFromBottom+0.55 {
					c = lerpRGB(c, peakCap, 0.85)
				}

				if cell.Row == rows-1 && cell.Col < len(audio.BassWave) && audio.BassWave[cell.Col] > 0.35 {
					shock := math.Min(0.78, (audio.BassWave[cell.Col]-0.35)*1.25)
					c = lerpRGB(c, cSec, shock)
				}
			}

			if er.idleBlend > 0.001 {
				c = lerpRGB(c, cRest, er.idleBlend)
			}
			leds[cell.LED] = scaleRGB(c, bright)
		}

		bassPulse := clampF(0.35+audio.BassEnergy*0.85, 0.25, 1.0)
		baseSync := gradient3(cPri, cSec, cAcc, clampF(audio.BassEnergy, 0, 1))
		if useCustomColors {
			baseSync = cLine
		}
		syncCol = scaleRGB(baseSync, bright*bassPulse)
		if er.idleBlend > 0.001 {
			syncCol = lerpRGB(syncCol, scaleRGB(cRest, bright), er.idleBlend)
		}
		return leds, syncCol, false
	}
}
