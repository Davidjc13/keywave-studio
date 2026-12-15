package effects

import (
	"math"

	"github.com/Davidjc13/keywave-studio/internal/audio"
	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/telemetry"
)

func sampleAudioBand(bands []float64, u float64) float64 {
	if len(bands) == 0 {
		return 0
	}
	if len(bands) == 1 {
		return colorutil.ClampF(bands[0], 0, 1)
	}
	pos := colorutil.ClampF(u, 0, 1) * float64(len(bands)-1)
	i0 := int(math.Floor(pos))
	i1 := min(len(bands)-1, i0+1)
	frac := pos - float64(i0)
	return colorutil.ClampF(bands[i0]*(1.0-frac)+bands[i1]*frac, 0, 1)
}

func macroBandEnergies(audioSnap audio.Snapshot) (bass, mid, high float64) {
	n := len(audioSnap.Bands)
	if n == 0 {
		return colorutil.ClampF(audioSnap.BassEnergy, 0, 1), 0, 0
	}
	bEnd := max(1, n/3)
	mEnd := max(bEnd+1, (2*n)/3)
	if mEnd > n {
		mEnd = n
	}
	for i := 0; i < bEnd; i++ {
		bass += audioSnap.Bands[i]
	}
	bass /= float64(bEnd)
	if audioSnap.BassEnergy > bass {
		bass = audioSnap.BassEnergy
	}
	if mEnd > bEnd {
		for i := bEnd; i < mEnd; i++ {
			mid += audioSnap.Bands[i]
		}
		mid /= float64(mEnd - bEnd)
	} else {
		mid = bass
	}
	if n > mEnd {
		for i := mEnd; i < n; i++ {
			high += audioSnap.Bands[i]
		}
		high /= float64(n - mEnd)
	} else {
		high = mid
	}
	return colorutil.ClampF(bass, 0, 1), colorutil.ClampF(mid, 0, 1), colorutil.ClampF(high, 0, 1)
}

// RenderMouseFrame generates a multi-zone RGB color gradient for OpenRGB multi-LED mice and the 30 FPS GUI preview,
// plus a dominant spectral/beat RGB color (hwCol) for single-register / hardware-gradient mice (e.g. Holtek 04d9:fc61).
func (er *Renderer) RenderMouseFrame(
	cfg config.StudioConfig,
	numZones int,
	kbLEDs []colorutil.RGB,
	kbSync colorutil.RGB,
	audioSnap audio.Snapshot,
	tele telemetry.Snapshot,
	tSec float64,
) (zones []colorutil.RGB, hwCol colorutil.RGB, parkedIdle bool) {
	if numZones < 1 {
		numZones = config.DefaultMousePreviewZones
	}
	zones = make([]colorutil.RGB, numZones)

	cPri := colorutil.ParseHex(cfg.Primary, colorutil.RGB{R: 124, G: 58, B: 237})
	cSec := colorutil.ParseHex(cfg.Secondary, colorutil.RGB{R: 244, G: 63, B: 94})
	cAcc := colorutil.ParseHex(cfg.Accent, colorutil.RGB{R: 245, G: 169, B: 59})
	cRest := colorutil.ParseHex(cfg.RestingHex, colorutil.RGB{R: 245, G: 169, B: 59})

	mouseCustomPalette := cfg.MouseColorMode == "custom"
	if mouseCustomPalette {
		cPri = colorutil.ParseHex(cfg.MousePrimary, colorutil.RGB{R: 0, G: 229, B: 255})
		cSec = colorutil.ParseHex(cfg.MouseSecondary, colorutil.RGB{R: 236, G: 72, B: 153})
		cAcc = colorutil.ParseHex(cfg.MouseAccent, colorutil.RGB{R: 245, G: 169, B: 59})
		cRest = cAcc
	}

	bright := colorutil.ClampF(cfg.Brightness/100.0, 0.0, 1.0)
	spd := colorutil.ClampF(cfg.Speed/100.0, 0.1, 2.5)
	bgScale := colorutil.ClampF(cfg.BgDim/100.0, 0.0, 0.65)
	bgCol := colorutil.Scale(cPri, bgScale*0.55)
	if mouseCustomPalette {
		bgCol = colorutil.ParseHex(cfg.MouseBgHex, colorutil.RGB{R: 0, G: 0, B: 0})
	}

	style := cfg.MouseStyle
	if style == "" {
		style = "spectrum"
	}

	kbIsPulse := cfg.Mode == "pulse" || (cfg.Mode == "music" && cfg.WaveStyle == "pulse")
	if style == "follow" && kbIsPulse {
		style = "pulse"
	}

	// "follow" mirrors non-music keyboard effects directly onto the mouse LED zones
	if style == "follow" && cfg.Mode != "music" && cfg.Mode != "pulse" && cfg.Mode != "" {
		er.mouseIdleBlend = 0
		if cfg.Mode == "telemetry" {
			gpuT := colorutil.ClampF((tele.GPUTemp-35.0)/47.0, 0, 1)
			gpuCol := colorutil.Gradient3(colorutil.RGB{R: 16, G: 185, B: 129}, colorutil.RGB{R: 245, G: 169, B: 59}, colorutil.RGB{R: 244, G: 63, B: 94}, gpuT)
			cpuCol := colorutil.Gradient3(colorutil.RGB{R: 52, G: 211, B: 153}, cAcc, colorutil.RGB{R: 244, G: 63, B: 94}, tele.CPUPct/100.0)
			ramCol := colorutil.Lerp(cPri, cAcc, tele.RAMPct/100.0)
			for i := 0; i < numZones; i++ {
				u := float64(i) / float64(max(1, numZones-1))
				zones[i] = colorutil.Scale(colorutil.Gradient3(cpuCol, ramCol, gpuCol, u), bright)
			}
			return zones, colorutil.Scale(gpuCol, bright), false
		}
		if len(kbLEDs) > 0 && !mouseCustomPalette {
			var sr, sg, sb int
			for i := 0; i < numZones; i++ {
				idx := (i * (len(kbLEDs) - 1)) / max(1, numZones-1)
				c := kbLEDs[idx]
				zones[i] = c
				sr += int(c.R)
				sg += int(c.G)
				sb += int(c.B)
			}
			avg := colorutil.RGB{R: uint8(sr / numZones), G: uint8(sg / numZones), B: uint8(sb / numZones)}
			if kbSync != (colorutil.RGB{}) {
				avg = kbSync
			}
			return zones, avg, false
		}
		phase := tSec * spd * 0.45
		for i := 0; i < numZones; i++ {
			u := float64(i) / float64(max(1, numZones-1))
			w := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*0.85-phase))
			zones[i] = colorutil.Scale(colorutil.Gradient3(cPri, cSec, cAcc, w), bright)
		}
		hwCol = colorutil.Scale(colorutil.Gradient3(cPri, cSec, cAcc, 0.5+0.5*math.Sin(phase*2*math.Pi)), bright)
		return zones, hwCol, false
	}

	// Audio-reactive styles: "spectrum" (and "follow" while keyboard is in music mode), "vu", "pulse"
	if cfg.IdleStandby && audioSnap.SilentSecs > 1.8 {
		er.mouseIdleBlend = math.Min(1.0, er.mouseIdleBlend+0.07)
	} else {
		er.mouseIdleBlend = math.Max(0.0, er.mouseIdleBlend-0.20)
	}

	if cfg.IdleStandby && er.mouseIdleBlend >= 0.999 {
		rest := colorutil.Scale(cRest, bright)
		for i := range zones {
			zones[i] = rest
		}
		return zones, rest, true
	}

	useCustomColors := !mouseCustomPalette && cfg.WaveColorMode == "custom"
	cLine := colorutil.ParseHex(cfg.WaveLineHex, cAcc)
	musicBg := bgCol
	if useCustomColors {
		musicBg = colorutil.ParseHex(cfg.WaveBgHex, bgCol)
	}

	blendIdle := func(c colorutil.RGB) colorutil.RGB {
		if er.mouseIdleBlend > 0.001 {
			return colorutil.Lerp(c, cRest, er.mouseIdleBlend)
		}
		return c
	}

	bassLvl, midLvl, highLvl := macroBandEnergies(audioSnap)
	meanEnergy := (bassLvl + midLvl + highLvl) / 3.0
	centroid := colorutil.ClampF(bassLvl, 0, 1)
	if sumE := bassLvl + midLvl + highLvl; sumE > 0.02 {
		centroid = colorutil.ClampF(((midLvl*0.5+highLvl*1.0)/sumE)*1.35, 0, 1)
	}

	switch style {
	case "vu":
		vuLvl := colorutil.ClampF(math.Max(bassLvl*0.95, meanEnergy*1.18), 0, 1)
		if vuLvl >= er.mousePeak {
			er.mousePeak = vuLvl
		} else {
			er.mousePeak = math.Max(0, er.mousePeak-0.024*spd)
		}
		peakCap := colorutil.RGB{R: 253, G: 230, B: 138}
		pkZone := min(numZones-1, int(math.Floor(er.mousePeak*float64(numZones))))

		for i := 0; i < numZones; i++ {
			u := float64(i) / float64(max(1, numZones-1))
			zLo := float64(i) / float64(numZones)
			zSpan := 1.0 / float64(numZones)
			fill := colorutil.ClampF((vuLvl-zLo)/zSpan, 0, 1)

			barCol := colorutil.Gradient3(cPri, cSec, cAcc, u)
			if useCustomColors {
				barCol = cLine
			}
			c := colorutil.Lerp(musicBg, barCol, fill)
			if !useCustomColors && er.mousePeak > 0.16 && i == pkZone && fill < 0.65 {
				c = colorutil.Lerp(c, peakCap, 0.82)
			}
			zones[i] = colorutil.Scale(blendIdle(c), bright)
		}

		hwFg := colorutil.Gradient3(cPri, cSec, cAcc, vuLvl)
		if useCustomColors {
			hwFg = cLine
		}
		hwMix := colorutil.ClampF(vuLvl*1.15, 0, 1)
		if cfg.MouseHWGradient && vuLvl > 0.03 {
			hwMix = colorutil.ClampF(0.45+vuLvl*0.55, 0, 1)
		}
		hwCol = colorutil.Scale(blendIdle(colorutil.Lerp(musicBg, hwFg, hwMix)), bright)
		return zones, hwCol, false

	case "pulse":
		target := colorutil.ClampF(math.Max(bassLvl, audioSnap.BassEnergy), 0, 1)
		if target > er.mousePulse {
			er.mousePulse = 0.22*er.mousePulse + 0.78*target
		} else {
			decay := colorutil.ClampF(0.85-0.08*(spd-1.0), 0.62, 0.93)
			er.mousePulse *= decay
		}

		center := 0.5 * float64(max(1, numZones-1))
		half := math.Max(0.5, center)
		for i := 0; i < numZones; i++ {
			dist := colorutil.ClampF(math.Abs(float64(i)-center)/half, 0, 1)
			wave := colorutil.ClampF(er.mousePulse*1.32-dist*0.58, 0, 1)
			fg := colorutil.Gradient3(cAcc, cSec, cPri, dist)
			if useCustomColors {
				fg = cLine
			}
			c := colorutil.Lerp(musicBg, fg, wave)
			zones[i] = colorutil.Scale(blendIdle(c), bright)
		}

		hwFg := colorutil.Gradient3(cPri, cSec, cAcc, er.mousePulse)
		if useCustomColors {
			hwFg = cLine
		}
		hwMix := colorutil.ClampF(er.mousePulse*1.15, 0, 1)
		if cfg.MouseHWGradient && er.mousePulse > 0.04 {
			hwMix = colorutil.ClampF(0.42+er.mousePulse*0.58, 0, 1)
		}
		hwCol = colorutil.Scale(blendIdle(colorutil.Lerp(musicBg, hwFg, hwMix)), bright)
		return zones, hwCol, false

	default: // "spectrum" (and "follow" in music mode) — Flowing FFT Spectrum Gradient Wave
		phase := tSec * spd * 0.36
		for i := 0; i < numZones; i++ {
			u := float64(i) / float64(max(1, numZones-1))
			bandLvl := sampleAudioBand(audioSnap.Bands, u)
			energy := colorutil.ClampF(bandLvl*0.80+bassLvl*0.30, 0, 1)

			ripple := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*0.85-phase)+bassLvl*1.1)
			gradPos := colorutil.ClampF(0.62*u+0.38*ripple, 0, 1)
			fg := colorutil.Gradient3(cPri, cSec, cAcc, gradPos)
			if useCustomColors {
				fg = cLine
			}
			mix := 0.0
			if energy > 0.005 {
				mix = colorutil.ClampF(0.18+energy*0.92, 0, 1)
			}
			c := colorutil.Lerp(musicBg, fg, mix)
			zones[i] = colorutil.Scale(blendIdle(c), bright)
		}

		hwTone := colorutil.ClampF(0.55*centroid+0.45*bassLvl, 0, 1)
		hwFg := colorutil.Gradient3(cPri, cSec, cAcc, hwTone)
		if useCustomColors {
			hwFg = cLine
		}
		hwEnergy := math.Max(bassLvl, meanEnergy)
		hwMix := 0.0
		if hwEnergy > 0.005 {
			hwMix = colorutil.ClampF(0.28+hwEnergy*0.85, 0, 1)
			if cfg.MouseHWGradient {
				hwMix = colorutil.ClampF(0.48+hwEnergy*0.52, 0, 1)
			}
		}
		hwCol = colorutil.Scale(blendIdle(colorutil.Lerp(musicBg, hwFg, hwMix)), bright)
		return zones, hwCol, false
	}
}
