package studio

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

// LayoutMouseCanvas draws the GPU-accelerated 8-zone vector mouse RGB preview.
func LayoutMouseCanvas(gtx layout.Context, t *Theme, mleds []colorutil.RGB, enabled bool, widthDp, heightDp unit.Dp) layout.Dimensions {
	w := gtx.Dp(widthDp)
	h := gtx.Dp(heightDp)
	size := image.Pt(w, h)

	// Scale from 80x128 design coordinate space while keeping aspect ratio centered
	sx := float32(w) / 80.0
	sy := float32(h) / 128.0
	sc := sx
	if sy < sc {
		sc = sy
	}
	ox := (float32(w) - 80.0*sc) / 2
	oy := (float32(h) - 128.0*sc) / 2
	pt := func(x, y float32) f32.Point {
		return f32.Pt(ox+x*sc, oy+y*sc)
	}

	zoneColor := func(idx int, isFill bool) (strokeCol, fillCol color.NRGBA) {
		strokeCol = color.NRGBA{R: 0x26, G: 0x2B, B: 0x40, A: 0xFF}
		fillCol = color.NRGBA{R: 0x1A, G: 0x1F, B: 0x30, A: 0xFF}
		if !enabled || len(mleds) == 0 {
			return strokeCol, fillCol
		}
		if idx >= len(mleds) {
			idx = len(mleds) - 1
		}
		c := mleds[idx]
		if max(c.R, max(c.G, c.B)) <= 6 {
			return strokeCol, fillCol
		}
		strokeCol = RGBToNRGBA(c, 0xFF)
		if isFill {
			fillCol = RGBToNRGBA(c, 0xBB)
		}
		return strokeCol, fillCol
	}

	// Ambient glow behind mouse chassis when enabled
	if enabled && len(mleds) > 0 {
		var sr, sg, sb int
		for _, c := range mleds {
			sr += int(c.R)
			sg += int(c.G)
			sb += int(c.B)
		}
		n := len(mleds)
		avg := color.NRGBA{R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: 0x2A}
		if max(avg.R, max(avg.G, avg.B)) > 10 {
			glowRect := image.Rect(int(ox+6*sc), int(oy+4*sc), int(ox+74*sc), int(oy+124*sc))
			paint.FillShape(gtx.Ops, avg, clip.Ellipse(glowRect).Op(gtx.Ops))
		}
	}

	// Outer mouse chassis silhouette
	var body clip.Path
	body.Begin(gtx.Ops)
	body.MoveTo(pt(40, 6))
	body.CubeTo(pt(21, 6), pt(12, 20), pt(12, 44))
	body.LineTo(pt(12, 84))
	body.CubeTo(pt(12, 108), pt(23, 122), pt(40, 122))
	body.CubeTo(pt(57, 122), pt(68, 108), pt(68, 84))
	body.LineTo(pt(68, 44))
	body.CubeTo(pt(68, 20), pt(59, 6), pt(40, 6))
	body.Close()
	bodySpec := body.End()
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0x11, G: 0x14, B: 0x20, A: 0xFF}, clip.Outline{Path: bodySpec}.Op())
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x28}, clip.Stroke{Path: bodySpec, Width: 1.5 * sc}.Op())

	// Button split seams
	var seamH clip.Path
	seamH.Begin(gtx.Ops)
	seamH.MoveTo(pt(13, 49))
	seamH.QuadTo(pt(40, 54), pt(67, 49))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x1C}, clip.Stroke{Path: seamH.End(), Width: 1.1 * sc}.Op())

	var seamV clip.Path
	seamV.Begin(gtx.Ops)
	seamV.MoveTo(pt(40, 7))
	seamV.LineTo(pt(40, 51))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x1C}, clip.Stroke{Path: seamV.End(), Width: 1.1 * sc}.Op())

	// DPI button
	dpiRect := image.Rect(int(ox+37.5*sc), int(oy+38*sc), int(ox+42.5*sc), int(oy+45*sc))
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0x20, G: 0x25, B: 0x38, A: 0xFF}, clip.UniformRRect(dpiRect, max(1, int(2*sc))).Op(gtx.Ops))

	// Helper to draw a stroked glowing LED strip
	drawStrip := func(spec clip.PathSpec, col color.NRGBA, width float32) {
		if enabled && max(col.R, max(col.G, col.B)) > 45 {
			paint.FillShape(gtx.Ops, WithAlpha(col, 0x45), clip.Stroke{Path: spec, Width: (width + 4) * sc}.Op())
		}
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: spec, Width: width * sc}.Op())
	}

	// Zone 7: Scroll Wheel LED
	s7, f7 := zoneColor(7, true)
	wheelRect := image.Rect(int(ox+35.5*sc), int(oy+17*sc), int(ox+44.5*sc), int(oy+34*sc))
	wheelRR := clip.UniformRRect(wheelRect, max(2, int(4.5*sc)))
	paint.FillShape(gtx.Ops, f7, wheelRR.Op(gtx.Ops))
	paint.FillShape(gtx.Ops, s7, clip.Stroke{Path: wheelRR.Path(gtx.Ops), Width: 1.8 * sc}.Op())

	// Zone 6: Front L/R shoulder accents
	s6, _ := zoneColor(6, false)
	var p6a clip.Path
	p6a.Begin(gtx.Ops)
	p6a.MoveTo(pt(15, 38))
	p6a.CubeTo(pt(15, 25), pt(20, 16), pt(28, 12))
	drawStrip(p6a.End(), s6, 3.0)

	var p6b clip.Path
	p6b.Begin(gtx.Ops)
	p6b.MoveTo(pt(65, 38))
	p6b.CubeTo(pt(65, 25), pt(60, 16), pt(52, 12))
	drawStrip(p6b.End(), s6, 3.0)

	// Zone 4 & 5: Mid-body side gradient strips
	s4, _ := zoneColor(4, false)
	var p4 clip.Path
	p4.Begin(gtx.Ops)
	p4.MoveTo(pt(14.5, 46))
	p4.LineTo(pt(14.5, 69))
	drawStrip(p4.End(), s4, 3.2)

	s5, _ := zoneColor(5, false)
	var p5 clip.Path
	p5.Begin(gtx.Ops)
	p5.MoveTo(pt(65.5, 46))
	p5.LineTo(pt(65.5, 69))
	drawStrip(p5.End(), s5, 3.2)

	// Zone 3: Palm emblem glow
	s3, f3 := zoneColor(3, true)
	var palm clip.Path
	palm.Begin(gtx.Ops)
	palm.MoveTo(pt(40, 71))
	palm.LineTo(pt(48, 78))
	palm.LineTo(pt(45, 88))
	palm.LineTo(pt(35, 88))
	palm.LineTo(pt(32, 78))
	palm.Close()
	palmSpec := palm.End()
	paint.FillShape(gtx.Ops, f3, clip.Outline{Path: palmSpec}.Op())
	paint.FillShape(gtx.Ops, s3, clip.Stroke{Path: palmSpec, Width: 1.6 * sc}.Op())

	// Zone 1 & 2: Lower skirt gradient strips
	s1, _ := zoneColor(1, false)
	var p1 clip.Path
	p1.Begin(gtx.Ops)
	p1.MoveTo(pt(14.5, 76))
	p1.CubeTo(pt(14.5, 88), pt(16.5, 97), pt(21.5, 104))
	drawStrip(p1.End(), s1, 3.4)

	s2, _ := zoneColor(2, false)
	var p2 clip.Path
	p2.Begin(gtx.Ops)
	p2.MoveTo(pt(65.5, 76))
	p2.CubeTo(pt(65.5, 88), pt(63.5, 97), pt(58.5, 104))
	drawStrip(p2.End(), s2, 3.4)

	// Zone 0: Rear wrap-around U-tail gradient arc
	s0, _ := zoneColor(0, false)
	var p0 clip.Path
	p0.Begin(gtx.Ops)
	p0.MoveTo(pt(25, 109))
	p0.CubeTo(pt(30, 117), pt(50, 117), pt(55, 109))
	drawStrip(p0.End(), s0, 3.8)

	return layout.Dimensions{Size: size}
}
