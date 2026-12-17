package studio

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
)

// KeyboardCanvas renders the live 30 FPS interactive OpenRGB keycap matrix.
type KeyboardCanvas struct {
	tag          int
	painting     bool
	dragErase    bool
	lastPaintLED int
	hoverLED     int
	flashUntil   map[int]time.Time
}

// NewKeyboardCanvas constructs a new interactive keyboard matrix canvas.
func NewKeyboardCanvas() *KeyboardCanvas {
	return &KeyboardCanvas{
		lastPaintLED: -1,
		hoverLED:     -1,
		flashUntil:   make(map[int]time.Time),
	}
}

// FlashLEDs highlights the given LED indices briefly (e.g. on physical keypress capture).
func (kc *KeyboardCanvas) FlashLEDs(leds []int) {
	until := time.Now().Add(220 * time.Millisecond)
	for _, id := range leds {
		kc.flashUntil[id] = until
	}
}

// Layout draws the keyboard chassis and keycaps, handling pointer paint/erase events.
func (kc *KeyboardCanvas) Layout(
	gtx layout.Context,
	t *Theme,
	kb openrgb.KeyboardInfo,
	leds []colorutil.RGB,
	aura colorutil.RGB,
	eraseMode bool,
	onPaint func(led int, erase bool),
) layout.Dimensions {
	w := gtx.Constraints.Max.X
	if w <= 0 {
		w = gtx.Dp(760)
	}

	if !kb.Connected || len(kb.Cells) == 0 {
		h := gtx.Dp(170)
		size := image.Pt(w, h)
		fillRoundedBox(gtx, size, 12, t.Pal.BgInput, t.Pal.Border)
		return layout.Center.Layout(layout.Context{
			Ops: gtx.Ops,
			Constraints: layout.Exact(size),
			Metric: gtx.Metric,
			Source: gtx.Source,
			Now: gtx.Now,
		}, func(gtx layout.Context) layout.Dimensions {
			return t.label(gtx, "Waiting for OpenRGB keyboard connection...", 13, font.Medium, t.Pal.TextMuted)
		})
	}

	cols := max(1, kb.Cols)
	rows := max(1, kb.Rows)

	padX := gtx.Dp(14)
	padY := gtx.Dp(14)
	gap := gtx.Dp(4)

	innerW := max(1, w-padX*2)
	cellW := float32(innerW-gap*(cols-1)) / float32(cols)
	var cellH float32
	switch {
	case rows == 1:
		cellH = float32(gtx.Dp(54))
	case rows <= 4:
		cellH = float32(gtx.Dp(42))
	default:
		cellH = float32(gtx.Dp(36))
	}
	if cellH > cellW*1.25 && rows > 1 {
		cellH = cellW * 1.25
	}
	if cellH < float32(gtx.Dp(26)) {
		cellH = float32(gtx.Dp(26))
	}

	gridH := int(float32(rows)*cellH) + gap*(rows-1)
	totalH := gridH + padY*2
	size := image.Pt(w, totalH)

	// Precompute hit rects for cells
	type cellRect struct {
		cell openrgb.KeyCell
		rect image.Rectangle
	}
	rects := make([]cellRect, 0, len(kb.Cells))
	for _, c := range kb.Cells {
		cSpan := max(1, c.ColSpan)
		rSpan := max(1, c.RowSpan)
		x0 := padX + int(float32(c.Col)*(cellW+float32(gap)))
		y0 := padY + int(float32(c.Row)*(cellH+float32(gap)))
		x1 := x0 + int(float32(cSpan)*cellW) + (cSpan-1)*gap
		y1 := y0 + int(float32(rSpan)*cellH) + (rSpan-1)*gap
		rects = append(rects, cellRect{
			cell: c,
			rect: image.Rect(x0, y0, x1, y1),
		})
	}

	hitTest := func(pt f32.Point) int {
		p := image.Pt(int(pt.X), int(pt.Y))
		for _, cr := range rects {
			if p.In(cr.rect) {
				return cr.cell.LED
			}
		}
		return -1
	}

	area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
	event.Op(gtx.Ops, &kc.tag)

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &kc.tag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Move | pointer.Leave | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Move:
			kc.hoverLED = hitTest(pe.Position)
		case pointer.Leave:
			kc.hoverLED = -1
		case pointer.Press:
			kc.painting = true
			kc.dragErase = eraseMode || pe.Buttons.Contain(pointer.ButtonSecondary)
			kc.lastPaintLED = -1
			if led := hitTest(pe.Position); led >= 0 {
				kc.lastPaintLED = led
				if onPaint != nil {
					onPaint(led, kc.dragErase)
				}
			}
		case pointer.Drag:
			if kc.painting {
				if led := hitTest(pe.Position); led >= 0 && led != kc.lastPaintLED {
					kc.lastPaintLED = led
					if onPaint != nil {
						onPaint(led, kc.dragErase)
					}
				}
			}
		case pointer.Release, pointer.Cancel:
			kc.painting = false
			kc.lastPaintLED = -1
		}
	}

	// Draw anodized keyboard chassis + subtle ambient aura
	chassisBg := color.NRGBA{R: 0x0A, G: 0x0C, B: 0x13, A: 0xFF}
	chassisBorder := t.Pal.Border
	if aura.R > 12 || aura.G > 12 || aura.B > 12 {
		chassisBorder = MixNRGBA(t.Pal.Border, RGBToNRGBA(aura, 0xFF), 0.35)
	}
	fillRoundedBox(gtx, size, 12, chassisBg, chassisBorder)

	// Subtle top ambient sheen on chassis
	if aura.R > 8 || aura.G > 8 || aura.B > 8 {
		sheenStack := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(12)).Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1:  f32.Pt(0, 0),
			Color1: RGBToNRGBA(aura, 0x1E),
			Stop2:  f32.Pt(0, float32(totalH)),
			Color2: color.NRGBA{},
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		sheenStack.Pop()
	}

	now := time.Now()
	keyRad := gtx.Dp(5)
	for _, cr := range rects {
		var rgb colorutil.RGB
		if cr.cell.LED >= 0 && cr.cell.LED < len(leds) {
			rgb = leds[cr.cell.LED]
		}
		mag := max(rgb.R, max(rgb.G, rgb.B))
		r := cr.rect
		kSize := r.Size()
		if kSize.X <= 0 || kSize.Y <= 0 {
			continue
		}

		// Soft outer underglow when LED is illuminated
		if mag > 16 {
			glowRect := image.Rect(r.Min.X-2, r.Min.Y-2, r.Max.X+2, r.Max.Y+2)
			paint.FillShape(gtx.Ops, RGBToNRGBA(rgb, 0x36), clip.UniformRRect(glowRect, keyRad+2).Op(gtx.Ops))
		}

		// Keycap body with top-to-bottom LED tint gradient
		kStack := clip.UniformRRect(r, keyRad).Push(gtx.Ops)
		topCol := color.NRGBA{R: 0x17, G: 0x1B, B: 0x29, A: 0xFF}
		botCol := color.NRGBA{R: 0x0F, G: 0x12, B: 0x1C, A: 0xFF}
		if mag > 10 {
			topCol = MixNRGBA(topCol, RGBToNRGBA(rgb, 0xFF), 0.34)
			botCol = MixNRGBA(botCol, RGBToNRGBA(rgb, 0xFF), 0.14)
		}
		paint.LinearGradientOp{
			Stop1:  f32.Pt(float32(r.Min.X), float32(r.Min.Y)),
			Color1: topCol,
			Stop2:  f32.Pt(float32(r.Min.X), float32(r.Max.Y)),
			Color2: botCol,
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		kStack.Pop()

		// Keycap glowing LED border
		borderCol := color.NRGBA{R: 0x26, G: 0x2D, B: 0x42, A: 0xFF}
		borderW := float32(1.1)
		if mag > 12 {
			borderCol = RGBToNRGBA(rgb, 0xE6)
			borderW = float32(1.5)
		}
		if cr.cell.LED == kc.hoverLED {
			borderCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xE0}
			borderW = float32(1.8)
		}
		if until, ok := kc.flashUntil[cr.cell.LED]; ok {
			if now.Before(until) {
				borderCol = t.Pal.Amber
				borderW = float32(2.4)
				gtx.Execute(op.InvalidateCmd{At: until})
			} else {
				delete(kc.flashUntil, cr.cell.LED)
			}
		}
		paint.FillShape(gtx.Ops, borderCol, clip.Stroke{
			Path:  clip.UniformRRect(r, keyRad).Path(gtx.Ops),
			Width: borderW,
		}.Op())

		// Keycap label
		if cr.cell.Label != "" {
			off := op.Offset(r.Min).Push(gtx.Ops)
			lblGtx := gtx
			lblGtx.Constraints = layout.Exact(kSize)
			lblCol := color.NRGBA{R: 0xCB, G: 0xD5, B: 0xE1, A: 0xE8}
			if mag > 80 {
				lblCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
			}
			fontSz := unit.Sp(9.5)
			if len(cr.cell.Label) > 4 {
				fontSz = 8
			}
			layout.Center.Layout(lblGtx, func(gtx layout.Context) layout.Dimensions {
				return t.label(gtx, cr.cell.Label, fontSz, font.Bold, lblCol)
			})
			off.Pop()
		}
	}

	area.Pop()
	return layout.Dimensions{Size: size}
}

// ResolveKeyNameToLEDs maps a Gio key.Name to matching OpenRGB LED indices.
func ResolveKeyNameToLEDs(name key.Name, kb openrgb.KeyboardInfo) []int {
	if len(kb.Cells) == 0 && len(kb.LEDNames) == 0 {
		return nil
	}
	raw := string(name)
	var candidates []string

	switch name {
	case key.NameEscape:
		candidates = []string{"Key: Escape", "ESC"}
	case key.NameReturn, key.NameEnter:
		candidates = []string{"Key: Enter", "Key: ISO Enter", "Key: ANSI Enter", "ENTER"}
	case key.NameSpace:
		candidates = []string{"Key: Space", "SPACE"}
	case key.NameTab:
		candidates = []string{"Key: Tab", "TAB"}
	case key.NameDeleteBackward:
		candidates = []string{"Key: Backspace", "BKSP"}
	case key.NameDeleteForward:
		candidates = []string{"Key: Delete", "DEL"}
	case key.NameHome:
		candidates = []string{"Key: Home", "HOM"}
	case key.NameEnd:
		candidates = []string{"Key: End", "END"}
	case key.NamePageUp:
		candidates = []string{"Key: Page Up", "PGU"}
	case key.NamePageDown:
		candidates = []string{"Key: Page Down", "PGD"}
	case key.NameUpArrow:
		candidates = []string{"Key: Up Arrow", "↑"}
	case key.NameDownArrow:
		candidates = []string{"Key: Down Arrow", "↓"}
	case key.NameLeftArrow:
		candidates = []string{"Key: Left Arrow", "←"}
	case key.NameRightArrow:
		candidates = []string{"Key: Right Arrow", "→"}
	case key.NameShift:
		candidates = []string{"Key: Left Shift", "Key: Right Shift", "SHIFT"}
	case key.NameCtrl:
		candidates = []string{"Key: Left Control", "Key: Right Control", "CTRL"}
	case key.NameAlt:
		candidates = []string{"Key: Left Alt", "Key: Right Alt", "ALT"}
	case key.NameSuper:
		candidates = []string{"Key: Left Windows", "Key: Right Windows", "SUPER"}
	default:
		up := strings.ToUpper(raw)
		candidates = []string{"Key: " + up, up}
	}

	// 1. Exact match against OpenRGB LED names
	for _, cand := range candidates {
		low := strings.ToLower(cand)
		var hits []int
		for i, ln := range kb.LEDNames {
			if strings.ToLower(ln) == low {
				hits = append(hits, i)
			}
		}
		if len(hits) > 0 {
			return hits
		}
	}

	// 2. Fallback to normalized KeyCell label
	for _, cand := range candidates {
		up := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(cand, "Key:")))
		for _, cell := range kb.Cells {
			if strings.ToUpper(cell.Label) == up {
				return []int{cell.LED}
			}
		}
	}
	return nil
}
