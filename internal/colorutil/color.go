package colorutil

import (
	"fmt"
	"math"
	"strings"
)

type RGB struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
}

func ClampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ParseHex(hexStr string, fallback RGB) RGB {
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

func Lerp(a, b RGB, t float64) RGB {
	t = ClampF(t, 0, 1)
	return RGB{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
	}
}

func Scale(c RGB, factor float64) RGB {
	factor = ClampF(factor, 0, 2)
	return RGB{
		R: uint8(ClampF(float64(c.R)*factor, 0, 255)),
		G: uint8(ClampF(float64(c.G)*factor, 0, 255)),
		B: uint8(ClampF(float64(c.B)*factor, 0, 255)),
	}
}

func Gradient3(cLow, cMid, cHigh RGB, t float64) RGB {
	t = ClampF(t, 0, 1)
	if t < 0.5 {
		return Lerp(cLow, cMid, t*2.0)
	}
	return Lerp(cMid, cHigh, (t-0.5)*2.0)
}

func BoostSaturation(c RGB, boost float64) RGB {
	rf, gf, bf := float64(c.R)/255.0, float64(c.G)/255.0, float64(c.B)/255.0
	lum := 0.299*rf + 0.587*gf + 0.114*bf
	rf = ClampF(lum+(rf-lum)*boost, 0, 1)
	gf = ClampF(lum+(gf-lum)*boost, 0, 1)
	bf = ClampF(lum+(bf-lum)*boost, 0, 1)
	return RGB{R: uint8(rf * 255), G: uint8(gf * 255), B: uint8(bf * 255)}
}

func ResampleZones(zones []RGB, count int, fallback RGB) []RGB {
	if count <= 0 {
		return nil
	}
	out := make([]RGB, count)
	if len(zones) == 0 {
		for i := range out {
			out[i] = fallback
		}
		return out
	}
	if count == 1 {
		out[0] = fallback
		return out
	}
	if len(zones) == count {
		copy(out, zones)
		return out
	}
	if len(zones) == 1 {
		for i := range out {
			out[i] = zones[0]
		}
		return out
	}
	for i := 0; i < count; i++ {
		pos := (float64(i) / float64(count-1)) * float64(len(zones)-1)
		i0 := int(math.Floor(pos))
		i1 := min(len(zones)-1, i0+1)
		out[i] = Lerp(zones[i0], zones[i1], pos-float64(i0))
	}
	return out
}

func absDiffU8(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func MaxDelta(a, b RGB) int {
	dr := absDiffU8(a.R, b.R)
	dg := absDiffU8(a.G, b.G)
	db := absDiffU8(a.B, b.B)
	return max(dr, max(dg, db))
}
