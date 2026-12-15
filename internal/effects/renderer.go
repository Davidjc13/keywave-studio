package effects

import (
	"math"
	"math/rand"

	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
	"github.com/Davidjc13/keywave-studio/internal/telemetry"
)

type Renderer struct {
	dropY          []float64
	dropSpeed      []float64
	emberHeat      [][]float64
	idleBlend      float64
	kbPulse        float64
	kbRingPos      float64
	kbRingAmp      float64
	mouseIdleBlend float64
	mousePeak      float64
	mousePulse     float64
	rng            *rand.Rand
}

func NewRenderer(rows, cols int) *Renderer {
	er := &Renderer{
		idleBlend:      1.0,
		mouseIdleBlend: 1.0,
		rng:            rand.New(rand.NewSource(42)),
	}
	er.ensureGrid(rows, cols)
	return er
}

func (er *Renderer) WakeAll() {
	er.idleBlend = 0
	er.mouseIdleBlend = 0
}

func (er *Renderer) WakeKeyboard() {
	er.idleBlend = 0
}

func (er *Renderer) ensureGrid(rows, cols int) {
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

func ApplyKeyTemplate(cfg *config.StudioConfig, tpl string, kb openrgb.KeyboardInfo) {
	cfg.CustomKeys = map[int]string{}
	byLabel := map[string][]int{}
	for _, cell := range kb.Cells {
		byLabel[cell.Label] = append(byLabel[cell.Label], cell.LED)
	}
	setKeys := func(color string, labels ...string) {
		for _, l := range labels {
			for _, id := range byLabel[l] {
				cfg.CustomKeys[id] = color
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
			cfg.CustomKeys[cell.LED] = cfg.Accent
		}
	}
}

func (er *Renderer) RenderFrame(
	cfg config.StudioConfig,
	kb openrgb.KeyboardInfo,
	audioSnap audio.Snapshot,
	tele telemetry.Snapshot,
	ambi [][]colorutil.RGB,
	tSec float64,
) (leds []colorutil.RGB, syncCol colorutil.RGB, parkedIdle bool) {
	n := kb.NumLEDs
	if n <= 0 {
		return nil, colorutil.RGB{}, false
	}
	rows, cols := max(1, kb.Rows), max(1, kb.Cols)
	er.ensureGrid(rows, cols)
	leds = make([]colorutil.RGB, n)

	cPri := colorutil.ParseHex(cfg.Primary, colorutil.RGB{R: 124, G: 58, B: 237})
	cSec := colorutil.ParseHex(cfg.Secondary, colorutil.RGB{R: 244, G: 63, B: 94})
	cAcc := colorutil.ParseHex(cfg.Accent, colorutil.RGB{R: 245, G: 169, B: 59})
	cRest := colorutil.ParseHex(cfg.RestingHex, colorutil.RGB{R: 245, G: 169, B: 59})

	bright := colorutil.ClampF(cfg.Brightness/100.0, 0.0, 1.0)
	spd := colorutil.ClampF(cfg.Speed/100.0, 0.1, 2.5)
	bgScale := colorutil.ClampF(cfg.BgDim/100.0, 0.0, 0.65)
	bgCol := colorutil.Scale(cPri, bgScale*0.55)

	switch cfg.Mode {
	case "static":
		col := colorutil.Scale(cAcc, bright)
		for i := range leds {
			leds[i] = col
		}
		return leds, col, false

	case "gradient":
		phase := tSec * spd * 0.45
		for _, cell := range kb.Cells {
			u := float64(cell.Col)/float64(max(1, cols-1)) + 0.15*float64(cell.Row)/float64(max(1, rows-1))
			wave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*0.85-phase))
			c := colorutil.Gradient3(cPri, cSec, cAcc, wave)
			leds[cell.LED] = colorutil.Scale(c, bright)
		}
		syncCol = colorutil.Scale(colorutil.Gradient3(cPri, cSec, cAcc, 0.5+0.5*math.Sin(phase*2*math.Pi)), bright)
		return leds, syncCol, false

	case "aurora":
		tt := tSec * spd * 1.15
		for _, cell := range kb.Cells {
			nx := float64(cell.Col) / float64(max(1, cols-1))
			ny := float64(cell.Row) / float64(max(1, rows-1))
			v1 := math.Sin(nx*4.2 + tt)
			v2 := math.Sin(ny*3.1 - tt*0.8 + nx*1.7)
			v3 := math.Sin((nx+ny)*3.6 + tt*0.6)
			val := colorutil.ClampF(0.5+0.22*(v1+v2+0.6*v3), 0, 1)
			c := colorutil.Gradient3(cPri, cSec, cAcc, val)
			c = colorutil.Lerp(bgCol, c, 0.35+0.65*val)
			leds[cell.LED] = colorutil.Scale(c, bright)
		}
		syncCol = colorutil.Scale(colorutil.Gradient3(cPri, cSec, cAcc, 0.5+0.5*math.Sin(tt)), bright)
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
			leds[i] = colorutil.Scale(bgCol, bright*0.5)
		}
		for _, cell := range kb.Cells {
			dist := er.dropY[cell.Col] - float64(cell.Row)
			var col colorutil.RGB
			if dist >= -0.35 && dist < 0.75 {
				col = colorutil.Lerp(cSec, colorutil.RGB{R: 255, G: 250, B: 230}, 0.65)
			} else if dist >= 0.75 && dist < 3.6 {
				fade := 1.0 - (dist-0.75)/2.85
				col = colorutil.Lerp(bgCol, cAcc, fade*fade)
			} else {
				col = colorutil.Scale(bgCol, 0.55)
			}
			leds[cell.LED] = colorutil.Scale(col, bright)
		}
		syncCol = colorutil.Scale(cAcc, bright*0.8)
		return leds, syncCol, false

	case "ember":
		for c := 0; c < cols; c++ {
			target := 0.55 + 0.45*er.rng.Float64()
			er.emberHeat[rows-1][c] = 0.72*er.emberHeat[rows-1][c] + 0.28*target
		}
		cool := 0.14 / colorutil.ClampF(spd, 0.4, 2.0)
		for r := 0; r < rows-1; r++ {
			for c := 0; c < cols; c++ {
				left := er.emberHeat[r+1][max(0, c-1)]
				mid := er.emberHeat[r+1][c]
				right := er.emberHeat[r+1][min(cols-1, c+1)]
				avg := 0.22*left + 0.56*mid + 0.22*right
				flicker := (er.rng.Float64() - 0.5) * 0.08 * spd
				er.emberHeat[r][c] = colorutil.ClampF(0.60*er.emberHeat[r][c]+0.40*(avg-cool+flicker), 0, 1)
			}
		}
		for _, cell := range kb.Cells {
			h := er.emberHeat[cell.Row][cell.Col]
			var c colorutil.RGB
			if h < 0.15 {
				c = colorutil.Lerp(colorutil.RGB{R: 10, G: 4, B: 12}, cPri, h/0.15*0.5)
			} else {
				c = colorutil.Gradient3(cPri, cSec, cAcc, (h-0.15)/0.85)
			}
			leds[cell.LED] = colorutil.Scale(c, bright)
		}
		syncCol = colorutil.Scale(cSec, bright)
		return leds, syncCol, false

	case "ambilight":
		var sumR, sumG, sumB, cnt int
		for _, cell := range kb.Cells {
			c := cAcc
			if cell.Row < len(ambi) && cell.Col < len(ambi[cell.Row]) {
				c = ambi[cell.Row][cell.Col]
			}
			leds[cell.LED] = colorutil.Scale(c, bright)
			sumR += int(c.R)
			sumG += int(c.G)
			sumB += int(c.B)
			cnt++
		}
		if cnt > 0 {
			syncCol = colorutil.Scale(colorutil.RGB{R: uint8(sumR / cnt), G: uint8(sumG / cnt), B: uint8(sumB / cnt)}, bright)
		}
		return leds, syncCol, false

	case "telemetry":
		// Universal Layout-Adaptive Telemetry HUD:
		// - Single-row / multi-zone boards: left third = CPU, mid third = RAM, right third = GPU Temp
		// - Any matrix board (60%, 75%, TKL, Full-size):
		//     Row 0 = CPU bar, Row 1 = RAM bar, rightmost ~20% columns = GPU/Thermal glow
		gpuT := colorutil.ClampF((tele.GPUTemp-35.0)/47.0, 0, 1)
		gpuCol := colorutil.Gradient3(colorutil.RGB{R: 16, G: 185, B: 129}, colorutil.RGB{R: 245, G: 169, B: 59}, colorutil.RGB{R: 244, G: 63, B: 94}, gpuT)
		breath := 0.65 + 0.35*math.Sin(tSec*spd*1.8)
		gpuStartCol := max(1, cols-max(3, cols/5))
		barCols := max(1, gpuStartCol-1)

		for _, cell := range kb.Cells {
			var c colorutil.RGB
			if rows == 1 {
				u := float64(cell.Col) / float64(max(1, cols-1))
				if u < 0.34 {
					c = colorutil.Gradient3(colorutil.RGB{R: 52, G: 211, B: 153}, cAcc, colorutil.RGB{R: 244, G: 63, B: 94}, tele.CPUPct/100.0)
				} else if u < 0.67 {
					c = colorutil.Lerp(cPri, cAcc, tele.RAMPct/100.0)
				} else {
					c = gpuCol
				}
			} else if cell.Col >= gpuStartCol {
				pulse := 0.72 + 0.28*math.Sin(tSec*3.0*(0.5+tele.GPUPct/100.0))
				c = colorutil.Scale(gpuCol, pulse)
			} else if cell.Row == 0 {
				pct := float64(cell.Col+1) / float64(barCols) * 100.0
				if tele.CPUPct >= pct-5.0 {
					c = colorutil.Gradient3(colorutil.RGB{R: 52, G: 211, B: 153}, cAcc, colorutil.RGB{R: 244, G: 63, B: 94}, float64(cell.Col)/float64(max(1, barCols-1)))
				} else {
					c = bgCol
				}
			} else if cell.Row == 1 {
				pct := float64(cell.Col+1) / float64(barCols) * 100.0
				if tele.RAMPct >= pct-5.0 {
					c = colorutil.Lerp(cPri, cAcc, float64(cell.Col)/float64(max(1, barCols-1)))
				} else {
					c = bgCol
				}
			} else {
				c = colorutil.Scale(colorutil.Lerp(bgCol, cPri, 0.35), breath)
			}
			leds[cell.LED] = colorutil.Scale(c, bright)
		}
		syncCol = colorutil.Scale(gpuCol, bright)
		return leds, syncCol, false

	case "custom":
		baseSrc := bgCol
		if cfg.CustomUseBg {
			baseSrc = colorutil.ParseHex(cfg.CustomBgHex, colorutil.RGB{})
		}
		base := colorutil.Scale(baseSrc, bright)
		for i := range leds {
			leds[i] = base
		}
		for ledID, hexCol := range cfg.CustomKeys {
			if ledID >= 0 && ledID < n {
				leds[ledID] = colorutil.Scale(colorutil.ParseHex(hexCol, cAcc), bright)
			}
		}
		syncCol = colorutil.Scale(cAcc, bright)
		return leds, syncCol, false

	default: // "music", "pulse" — Universal Audio Wave (Area, Spectrum Line, Oscilloscope, Beat Pulse)
		if cfg.IdleStandby && audioSnap.SilentSecs > 1.8 {
			er.idleBlend = math.Min(1.0, er.idleBlend+0.07)
		} else {
			er.idleBlend = math.Max(0.0, er.idleBlend-0.20)
		}

		if cfg.IdleStandby && er.idleBlend >= 0.999 {
			rest := colorutil.Scale(cRest, bright)
			for i := range leds {
				leds[i] = rest
			}
			return leds, rest, true
		}

		isPulse := cfg.Mode == "pulse" || cfg.WaveStyle == "pulse"
		useCustomColors := cfg.WaveColorMode == "custom"
		cLine := colorutil.ParseHex(cfg.WaveLineHex, cAcc)
		musicBg := bgCol
		if useCustomColors || (!isPulse && (cfg.WaveStyle == "line" || cfg.WaveStyle == "osc")) {
			musicBg = colorutil.ParseHex(cfg.WaveBgHex, bgCol)
		}

		if isPulse {
			bassLvl, midLvl, _ := macroBandEnergies(audioSnap)
			target := colorutil.ClampF(math.Max(math.Max(bassLvl, audioSnap.BassEnergy), midLvl*0.65), 0, 1)
			prevPulse := er.kbPulse
			if target > er.kbPulse {
				er.kbPulse = 0.22*er.kbPulse + 0.78*target
			} else {
				decay := colorutil.ClampF(0.85-0.08*(spd-1.0), 0.62, 0.93)
				er.kbPulse *= decay
			}

			if target > 0.40 && target-prevPulse > 0.14 && (er.kbRingAmp < 0.35 || target > er.kbRingAmp+0.22) {
				er.kbRingPos = 0.06
				er.kbRingAmp = target
			}
			if er.kbRingAmp > 0.02 {
				er.kbRingPos += 0.07 + 0.045*spd
				er.kbRingAmp *= colorutil.ClampF(0.88-0.05*(spd-1.0), 0.72, 0.93)
				if er.kbRingPos > 1.35 {
					er.kbRingAmp = 0
				}
			} else {
				er.kbRingAmp = 0
			}

			for i := range leds {
				leds[i] = colorutil.Scale(musicBg, bright)
			}

			cx := 0.5 * float64(max(1, cols-1))
			cy := 0.5 * float64(max(1, rows-1))
			halfX := math.Max(0.5, cx)
			halfY := math.Max(0.5, cy)

			for _, cell := range kb.Cells {
				cellX := float64(cell.Col) + 0.5*float64(max(1, cell.ColSpan)-1)
				cellY := float64(cell.Row) + 0.5*float64(max(1, cell.RowSpan)-1)

				var dist float64
				if cols <= 1 && rows <= 1 {
					dist = 0
				} else if rows == 1 {
					dist = colorutil.ClampF(math.Abs(cellX-cx)/halfX, 0, 1)
				} else {
					dx := (cellX - cx) / halfX
					dy := (cellY - cy) / halfY
					dist = colorutil.ClampF(math.Hypot(dx, dy*0.88)/1.18, 0, 1)
				}

				core := colorutil.ClampF(er.kbPulse*1.32-dist*0.62, 0, 1)
				ring := 0.0
				if er.kbRingAmp > 0.02 && (cols > 1 || rows > 1) {
					ringDist := math.Abs(dist - er.kbRingPos)
					if ringDist < 0.24 {
						ring = er.kbRingAmp * math.Cos((ringDist/0.24)*math.Pi*0.5) * 0.88
					}
				}
				wave := colorutil.ClampF(math.Max(core, ring), 0, 1)

				fg := colorutil.Gradient3(cAcc, cSec, cPri, dist)
				if !useCustomColors && ring > core {
					fg = colorutil.Lerp(fg, cAcc, colorutil.ClampF((ring-core)*0.65, 0, 0.55))
				}
				if useCustomColors {
					fg = cLine
				}

				c := colorutil.Lerp(musicBg, fg, wave)
				if er.idleBlend > 0.001 {
					c = colorutil.Lerp(c, cRest, er.idleBlend)
				}
				leds[cell.LED] = colorutil.Scale(c, bright)
			}

			syncFg := colorutil.Gradient3(cPri, cSec, cAcc, er.kbPulse)
			if useCustomColors {
				syncFg = cLine
			}
			syncCol = colorutil.Scale(colorutil.Lerp(musicBg, syncFg, colorutil.ClampF(er.kbPulse*1.15, 0, 1)), bright)
			if er.idleBlend > 0.001 {
				syncCol = colorutil.Lerp(syncCol, colorutil.Scale(cRest, bright), er.idleBlend)
			}
			return leds, syncCol, false
		}

		// Single-row / single-zone boards pulse intensity & color directly with audio
		if rows == 1 {
			for _, cell := range kb.Cells {
				lvl := audioSnap.BassEnergy
				if cfg.WaveStyle == "osc" {
					if cell.Col < len(audioSnap.Wave) {
						lvl = math.Abs(audioSnap.Wave[cell.Col])
					}
				} else if cell.Col < len(audioSnap.Bands) {
					lvl = audioSnap.Bands[cell.Col]
				}
				fg := colorutil.Gradient3(cPri, cSec, cAcc, lvl)
				if useCustomColors {
					fg = cLine
				}
				c := colorutil.Lerp(musicBg, fg, colorutil.ClampF(lvl*1.15, 0, 1))
				if er.idleBlend > 0.001 {
					c = colorutil.Lerp(c, cRest, er.idleBlend)
				}
				leds[cell.LED] = colorutil.Scale(c, bright)
			}
			baseSync := colorutil.Gradient3(cPri, cSec, cAcc, colorutil.ClampF(audioSnap.BassEnergy, 0, 1))
			if useCustomColors {
				baseSync = cLine
			}
			syncCol = colorutil.Scale(baseSync, bright*colorutil.ClampF(0.35+audioSnap.BassEnergy*0.85, 0.25, 1.0))
			return leds, syncCol, false
		}

		for i := range leds {
			leds[i] = colorutil.Scale(musicBg, bright)
		}

		if cfg.WaveStyle == "line" || cfg.WaveStyle == "osc" {
			yCol := make([]float64, cols)
			maxRowF := float64(rows - 1)
			midRow := maxRowF * 0.5
			for c := 0; c < cols; c++ {
				if cfg.WaveStyle == "osc" {
					w := 0.0
					if c < len(audioSnap.Wave) {
						w = colorutil.ClampF(audioSnap.Wave[c], -1.0, 1.0)
					}
					yCol[c] = midRow + w*midRow
				} else {
					b := 0.0
					if c < len(audioSnap.Bands) {
						b = colorutil.ClampF(audioSnap.Bands[c], 0.0, 1.0)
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
						fg = colorutil.Gradient3(cPri, cSec, cAcc, colorutil.ClampF(0.45*colRatio+0.55*rowRatio, 0, 1))
					}
					c = colorutil.Lerp(musicBg, fg, intensity)
				}
				if er.idleBlend > 0.001 {
					c = colorutil.Lerp(c, cRest, er.idleBlend)
				}
				leds[cell.LED] = colorutil.Scale(c, bright)
			}

			bassPulse := colorutil.ClampF(0.35+audioSnap.BassEnergy*0.85, 0.25, 1.0)
			baseSync := colorutil.Gradient3(cPri, cSec, cAcc, colorutil.ClampF(audioSnap.BassEnergy, 0, 1))
			if useCustomColors {
				baseSync = cLine
			}
			syncCol = colorutil.Scale(baseSync, bright*bassPulse)
			if er.idleBlend > 0.001 {
				syncCol = colorutil.Lerp(syncCol, colorutil.Scale(cRest, bright), er.idleBlend)
			}
			return leds, syncCol, false
		}

		peakCap := colorutil.RGB{R: 253, G: 230, B: 138}
		for _, cell := range kb.Cells {
			lvl := 0.0
			pk := 0.0
			for _, sc := range cell.Span {
				if sc >= 0 && sc < len(audioSnap.Bands) {
					if audioSnap.Bands[sc] > lvl {
						lvl = audioSnap.Bands[sc]
					}
					if audioSnap.Peaks[sc] > pk {
						pk = audioSnap.Peaks[sc]
					}
				}
			}
			lvl *= float64(rows)
			pk *= float64(rows)

			rowFromBottom := float64((rows - 1) - cell.Row)
			rowRatio := float64((rows-1)-cell.Row) / float64(max(1, rows-1))
			barColor := colorutil.Gradient3(cPri, cSec, cAcc, rowRatio)
			if useCustomColors {
				barColor = cLine
			}

			var c colorutil.RGB
			if lvl >= rowFromBottom+1.0 {
				c = barColor
			} else if lvl > rowFromBottom {
				c = colorutil.Lerp(musicBg, barColor, lvl-rowFromBottom)
			} else {
				c = musicBg
			}

			if !useCustomColors {
				pkRow := (rows - 1) - min(rows-1, int(math.Round(pk-0.45)))
				if pk > 0.85 && cell.Row == pkRow && lvl < rowFromBottom+0.55 {
					c = colorutil.Lerp(c, peakCap, 0.85)
				}

				if cell.Row == rows-1 && cell.Col < len(audioSnap.BassWave) && audioSnap.BassWave[cell.Col] > 0.35 {
					shock := math.Min(0.78, (audioSnap.BassWave[cell.Col]-0.35)*1.25)
					c = colorutil.Lerp(c, cSec, shock)
				}
			}

			if er.idleBlend > 0.001 {
				c = colorutil.Lerp(c, cRest, er.idleBlend)
			}
			leds[cell.LED] = colorutil.Scale(c, bright)
		}

		bassPulse := colorutil.ClampF(0.35+audioSnap.BassEnergy*0.85, 0.25, 1.0)
		baseSync := colorutil.Gradient3(cPri, cSec, cAcc, colorutil.ClampF(audioSnap.BassEnergy, 0, 1))
		if useCustomColors {
			baseSync = cLine
		}
		syncCol = colorutil.Scale(baseSync, bright*bassPulse)
		if er.idleBlend > 0.001 {
			syncCol = colorutil.Lerp(syncCol, colorutil.Scale(cRest, bright), er.idleBlend)
		}
		return leds, syncCol, false
	}
}
