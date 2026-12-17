package studio

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/widget/material"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

// Palette defines the Pro Hardware Studio dark surface & semantic accent tokens.
type Palette struct {
	BgCanvas      color.NRGBA
	BgRail        color.NRGBA
	BgTopBar      color.NRGBA
	BgSurface     color.NRGBA
	BgSurfaceAlt  color.NRGBA
	BgElevated    color.NRGBA
	BgInput       color.NRGBA
	Border        color.NRGBA
	BorderBright  color.NRGBA
	TextPrimary   color.NRGBA
	TextSecondary color.NRGBA
	TextMuted     color.NRGBA
	Accent        color.NRGBA
	AccentSoft    color.NRGBA
	Cyan          color.NRGBA
	Green         color.NRGBA
	Amber         color.NRGBA
	Rose          color.NRGBA
}

// Theme wraps Gio's material.Theme with our custom dark studio color palette.
type Theme struct {
	Mat *material.Theme
	Pal Palette
}

// NewTheme constructs the KeyWave Pro Hardware Studio theme with embedded Go fonts.
func NewTheme() *Theme {
	pal := Palette{
		BgCanvas:      color.NRGBA{R: 0x0B, G: 0x0D, B: 0x14, A: 0xFF},
		BgRail:        color.NRGBA{R: 0x0E, G: 0x11, B: 0x1B, A: 0xFF},
		BgTopBar:      color.NRGBA{R: 0x0F, G: 0x13, B: 0x1F, A: 0xFF},
		BgSurface:     color.NRGBA{R: 0x14, G: 0x19, B: 0x26, A: 0xFF},
		BgSurfaceAlt:  color.NRGBA{R: 0x19, G: 0x1F, B: 0x30, A: 0xFF},
		BgElevated:    color.NRGBA{R: 0x1F, G: 0x26, B: 0x3A, A: 0xFF},
		BgInput:       color.NRGBA{R: 0x0D, G: 0x10, B: 0x19, A: 0xFF},
		Border:        color.NRGBA{R: 0x24, G: 0x2B, B: 0x40, A: 0xFF},
		BorderBright:  color.NRGBA{R: 0x38, G: 0x43, B: 0x61, A: 0xFF},
		TextPrimary:   color.NRGBA{R: 0xF1, G: 0xF5, B: 0xF9, A: 0xFF},
		TextSecondary: color.NRGBA{R: 0x94, G: 0xA3, B: 0xB8, A: 0xFF},
		TextMuted:     color.NRGBA{R: 0x64, G: 0x74, B: 0x8B, A: 0xFF},
		Accent:        color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0xFF},
		AccentSoft:    color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0x2E},
		Cyan:          color.NRGBA{R: 0x38, G: 0xBD, B: 0xF8, A: 0xFF},
		Green:         color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0xFF},
		Amber:         color.NRGBA{R: 0xF5, G: 0x9E, B: 0x0B, A: 0xFF},
		Rose:          color.NRGBA{R: 0xF4, G: 0x3F, B: 0x5E, A: 0xFF},
	}

	mat := material.NewTheme()
	mat.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	mat.Palette = material.Palette{
		Bg:         pal.BgCanvas,
		Fg:         pal.TextPrimary,
		ContrastBg: pal.Accent,
		ContrastFg: color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	}

	return &Theme{
		Mat: mat,
		Pal: pal,
	}
}

// RGBToNRGBA converts colorutil.RGB to Gio's color.NRGBA with alpha a.
func RGBToNRGBA(c colorutil.RGB, a uint8) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: a}
}

// WithAlpha returns c with its alpha channel replaced.
func WithAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// MixNRGBA linearly blends a and b by t in [0, 1].
func MixNRGBA(a, b color.NRGBA, t float32) color.NRGBA {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	inv := 1 - t
	return color.NRGBA{
		R: uint8(float32(a.R)*inv + float32(b.R)*t),
		G: uint8(float32(a.G)*inv + float32(b.G)*t),
		B: uint8(float32(a.B)*inv + float32(b.B)*t),
		A: uint8(float32(a.A)*inv + float32(b.A)*t),
	}
}

// HexToNRGBA parses "#RRGGBB" (or "RRGGBB") into opaque color.NRGBA.
func HexToNRGBA(hex string) color.NRGBA {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(hex), "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0xFF}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0xFF}
	}
	return color.NRGBA{
		R: uint8((v >> 16) & 0xFF),
		G: uint8((v >> 8) & 0xFF),
		B: uint8(v & 0xFF),
		A: 0xFF,
	}
}

// NRGBAToHex formats c as uppercase "#RRGGBB".
func NRGBAToHex(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// IsValidHex reports whether s is a valid "#RRGGBB" hex string.
func IsValidHex(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// HSVToNRGBA converts h in [0, 360), s in [0, 1], v in [0, 1] to opaque NRGBA.
func HSVToNRGBA(h, s, v float64) color.NRGBA {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if s < 0 {
		s = 0
	} else if s > 1 {
		s = 1
	}
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60.0, 2)-1))
	m := v - c
	var r1, g1, b1 float64
	switch {
	case h < 60:
		r1, g1, b1 = c, x, 0
	case h < 120:
		r1, g1, b1 = x, c, 0
	case h < 180:
		r1, g1, b1 = 0, c, x
	case h < 240:
		r1, g1, b1 = 0, x, c
	case h < 300:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return color.NRGBA{
		R: uint8(math.Round((r1 + m) * 255)),
		G: uint8(math.Round((g1 + m) * 255)),
		B: uint8(math.Round((b1 + m) * 255)),
		A: 0xFF,
	}
}

// NRGBAToHSV converts c to h in [0, 360), s in [0, 1], v in [0, 1].
func NRGBAToHSV(c color.NRGBA) (h, s, v float64) {
	r := float64(c.R) / 255.0
	g := float64(c.G) / 255.0
	b := float64(c.B) / 255.0
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	d := mx - mn
	v = mx
	if mx > 0 {
		s = d / mx
	}
	if d == 0 {
		return 0, s, v
	}
	switch mx {
	case r:
		h = 60 * math.Mod((g-b)/d, 6)
	case g:
		h = 60 * (((b - r) / d) + 2)
	case b:
		h = 60 * (((r - g) / d) + 4)
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}
