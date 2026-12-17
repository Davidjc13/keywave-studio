package studio

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// fillRoundedBox draws a filled rounded rectangle with an optional 1dp border.
func fillRoundedBox(gtx layout.Context, size image.Point, radiusDp unit.Dp, bg, border color.NRGBA) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	r := gtx.Dp(radiusDp)
	rr := clip.UniformRRect(image.Rectangle{Max: size}, r)
	if bg.A > 0 {
		paint.FillShape(gtx.Ops, bg, rr.Op(gtx.Ops))
	}
	if border.A > 0 {
		stroke := clip.Stroke{
			Path:  rr.Path(gtx.Ops),
			Width: float32(max(1, gtx.Dp(1))),
		}.Op()
		paint.FillShape(gtx.Ops, border, stroke)
	}
}

// card wraps inner content inside a sleek dark studio card surface.
func (t *Theme) card(gtx layout.Context, pad unit.Dp, w layout.Widget) layout.Dimensions {
	return t.cardColored(gtx, pad, t.Pal.BgSurface, t.Pal.Border, w)
}

func (t *Theme) cardColored(gtx layout.Context, pad unit.Dp, bg, border color.NRGBA, w layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(pad).Layout(gtx, w)
	call := macro.Stop()
	fillRoundedBox(gtx, dims.Size, 10, bg, border)
	call.Add(gtx.Ops)
	return dims
}

// label renders styled text with the given size, weight, and color.
func (t *Theme) label(gtx layout.Context, txt string, size unit.Sp, weight font.Weight, col color.NRGBA) layout.Dimensions {
	l := material.Label(t.Mat, size, txt)
	l.Color = col
	l.Font.Weight = weight
	return l.Layout(gtx)
}

func (t *Theme) monoLabel(gtx layout.Context, txt string, size unit.Sp, weight font.Weight, col color.NRGBA) layout.Dimensions {
	l := material.Label(t.Mat, size, txt)
	l.Color = col
	l.Font.Typeface = "Go Mono"
	l.Font.Weight = weight
	return l.Layout(gtx)
}

// sectionHeader renders an uppercase studio section heading with optional right-aligned subtitle.
func (t *Theme) sectionHeader(gtx layout.Context, title, rightHint string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.label(gtx, strings.ToUpper(title), 11, font.Bold, t.Pal.TextSecondary)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if rightHint == "" {
				return layout.Dimensions{}
			}
			return t.label(gtx, rightHint, 11, font.Normal, t.Pal.TextMuted)
		}),
	)
}

// ButtonStyle controls StudioButton visual treatment.
type ButtonStyle int

const (
	BtnSecondary ButtonStyle = iota
	BtnPrimary
	BtnActive
	BtnDanger
	BtnGhost
)

// button renders a crisp studio button.
func (t *Theme) button(gtx layout.Context, clk *widget.Clickable, text string, style ButtonStyle, compact bool) layout.Dimensions {
	bg := t.Pal.BgSurfaceAlt
	border := t.Pal.Border
	fg := t.Pal.TextPrimary

	switch style {
	case BtnPrimary:
		bg = t.Pal.Accent
		border = WithAlpha(t.Pal.Cyan, 0x60)
		fg = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	case BtnActive:
		bg = t.Pal.AccentSoft
		border = t.Pal.Cyan
		fg = t.Pal.TextPrimary
	case BtnDanger:
		bg = WithAlpha(t.Pal.Rose, 0x26)
		border = WithAlpha(t.Pal.Rose, 0xAA)
		fg = color.NRGBA{R: 0xFF, G: 0xC2, B: 0xCE, A: 0xFF}
	case BtnGhost:
		bg = color.NRGBA{}
		border = color.NRGBA{}
		fg = t.Pal.TextSecondary
	}

	if clk.Hovered() {
		switch style {
		case BtnPrimary:
			bg = MixNRGBA(bg, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, 0.10)
		case BtnGhost:
			bg = t.Pal.BgSurfaceAlt
			fg = t.Pal.TextPrimary
		default:
			bg = MixNRGBA(bg, t.Pal.BgElevated, 0.55)
			border = t.Pal.BorderBright
		}
	}

	padV := unit.Dp(7)
	padH := unit.Dp(12)
	sp := unit.Sp(12)
	if compact {
		padV = 5
		padH = 10
		sp = 11
	}

	gtx.Constraints.Min.Y = 0
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: padV, Bottom: padV, Left: padH, Right: padH}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return t.label(gtx, text, sp, font.Medium, fg)
			})
		})
		call := macro.Stop()
		fillRoundedBox(gtx, dims.Size, 7, bg, border)
		call.Add(gtx.Ops)
		return dims
	})
}

// pillSwitch renders a modern animated-feel toggle pill.
func (t *Theme) pillSwitch(gtx layout.Context, clk *widget.Clickable, checked bool) layout.Dimensions {
	w := gtx.Dp(38)
	h := gtx.Dp(20)
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		trackBg := t.Pal.BgInput
		trackBorder := t.Pal.BorderBright
		knobCol := t.Pal.TextSecondary
		if checked {
			trackBg = t.Pal.Accent
			trackBorder = t.Pal.Cyan
			knobCol = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
		}
		fillRoundedBox(gtx, image.Pt(w, h), 10, trackBg, trackBorder)
		knobSize := h - gtx.Dp(6)
		knobX := gtx.Dp(3)
		if checked {
			knobX = w - knobSize - gtx.Dp(3)
		}
		knobY := gtx.Dp(3)
		rect := image.Rect(knobX, knobY, knobX+knobSize, knobY+knobSize)
		paint.FillShape(gtx.Ops, knobCol, clip.UniformRRect(rect, knobSize/2).Op(gtx.Ops))
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}

// toggleRow renders a titled toggle card row.
func (t *Theme) toggleRow(gtx layout.Context, clk *widget.Clickable, title, subtitle string, checked bool) layout.Dimensions {
	return t.cardColored(gtx, 10, t.Pal.BgSurfaceAlt, t.Pal.Border, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.label(gtx, title, 12.5, font.Medium, t.Pal.TextPrimary)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if subtitle == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return t.label(gtx, subtitle, 10.5, font.Normal, t.Pal.TextMuted)
						})
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.pillSwitch(gtx, clk, checked)
			}),
		)
	})
}

// StudioSlider is a custom sleek dark slider with pointer drag support.
type StudioSlider struct {
	dragging bool
	value    float32 // normalized 0..1
	inited   bool
}

// Layout draws the slider and returns (dimensions, changed, currentRealValue).
func (s *StudioSlider) Layout(gtx layout.Context, t *Theme, label string, currentVal, minVal, maxVal float64, suffix string) (layout.Dimensions, bool, float64) {
	span := maxVal - minVal
	if span <= 0 {
		span = 1
	}
	if !s.dragging || !s.inited {
		s.value = float32((currentVal - minVal) / span)
		if s.value < 0 {
			s.value = 0
		} else if s.value > 1 {
			s.value = 1
		}
		s.inited = true
	}

	changed := false
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.label(gtx, label, 12, font.Medium, t.Pal.TextPrimary)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					val := minVal + float64(s.value)*span
					return t.monoLabel(gtx, fmt.Sprintf("%d%s", int(math.Round(val)), suffix), 12, font.Bold, t.Pal.Cyan)
				}),
			)
		}),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X
			if w <= 0 {
				w = gtx.Dp(200)
			}
			h := gtx.Dp(22)
			size := image.Pt(w, h)

			area := clip.Rect(image.Rectangle{Max: size}).Push(gtx.Ops)
			event.Op(gtx.Ops, s)

			for {
				ev, ok := gtx.Event(pointer.Filter{
					Target: s,
					Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
				})
				if !ok {
					break
				}
				pe, ok := ev.(pointer.Event)
				if !ok {
					continue
				}
				switch pe.Kind {
				case pointer.Press:
					s.dragging = true
					nv := pe.Position.X / float32(max(1, w))
					if nv < 0 {
						nv = 0
					} else if nv > 1 {
						nv = 1
					}
					if math.Abs(float64(nv-s.value)) > 0.001 {
						s.value = nv
						changed = true
					}
				case pointer.Drag:
					if s.dragging {
						nv := pe.Position.X / float32(max(1, w))
						if nv < 0 {
							nv = 0
						} else if nv > 1 {
							nv = 1
						}
						if math.Abs(float64(nv-s.value)) > 0.001 {
							s.value = nv
							changed = true
						}
					}
				case pointer.Release, pointer.Cancel:
					s.dragging = false
				}
			}

			// Draw track
			trackH := gtx.Dp(6)
			trackY := (h - trackH) / 2
			trackRect := image.Rect(0, trackY, w, trackY+trackH)
			paint.FillShape(gtx.Ops, t.Pal.BgInput, clip.UniformRRect(trackRect, trackH/2).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, t.Pal.Border, clip.Stroke{
				Path:  clip.UniformRRect(trackRect, trackH/2).Path(gtx.Ops),
				Width: 1,
			}.Op())

			// Draw filled bar with linear gradient
			fillW := int(float32(w) * s.value)
			if fillW > 0 {
				fillRect := image.Rect(0, trackY, fillW, trackY+trackH)
				stack := clip.UniformRRect(fillRect, trackH/2).Push(gtx.Ops)
				paint.LinearGradientOp{
					Stop1:  f32.Pt(0, float32(trackY)),
					Color1: t.Pal.Accent,
					Stop2:  f32.Pt(float32(max(1, fillW)), float32(trackY)),
					Color2: t.Pal.Cyan,
				}.Add(gtx.Ops)
				paint.PaintOp{}.Add(gtx.Ops)
				stack.Pop()
			}

			// Draw thumb
			thumbR := gtx.Dp(7)
			cx := fillW
			if cx < thumbR {
				cx = thumbR
			} else if cx > w-thumbR {
				cx = w - thumbR
			}
			cy := h / 2
			haloRect := image.Rect(cx-thumbR-2, cy-thumbR-2, cx+thumbR+2, cy+thumbR+2)
			paint.FillShape(gtx.Ops, WithAlpha(t.Pal.Cyan, 0x35), clip.Ellipse(haloRect).Op(gtx.Ops))
			thumbRect := image.Rect(cx-thumbR, cy-thumbR, cx+thumbR, cy+thumbR)
			paint.FillShape(gtx.Ops, color.NRGBA{R: 0xF8, G: 0xFA, B: 0xFC, A: 0xFF}, clip.Ellipse(thumbRect).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, t.Pal.Accent, clip.Stroke{
				Path:  clip.Ellipse(thumbRect).Path(gtx.Ops),
				Width: float32(max(1, gtx.Dp(2))),
			}.Op())

			area.Pop()
			return layout.Dimensions{Size: size}
		}),
	)

	outVal := minVal + float64(s.value)*span
	return dims, changed, outVal
}

// colorSwatch renders a clickable rounded color chip with optional label and hex readout.
func (t *Theme) colorSwatch(gtx layout.Context, clk *widget.Clickable, label, hex string, showHex bool) layout.Dimensions {
	col := HexToNRGBA(hex)
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(18)
					fillRoundedBox(gtx, image.Pt(sz, sz), 5, col, WithAlpha(color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, 0x55))
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !showHex {
						return t.label(gtx, label, 11.5, font.Medium, t.Pal.TextPrimary)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return t.label(gtx, label, 10.5, font.Medium, t.Pal.TextSecondary)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return t.monoLabel(gtx, strings.ToUpper(hex), 10.5, font.Bold, t.Pal.TextPrimary)
						}),
					)
				}),
			)
		})
		call := macro.Stop()
		border := t.Pal.Border
		bg := t.Pal.BgSurfaceAlt
		if clk.Hovered() {
			border = t.Pal.Cyan
			bg = t.Pal.BgElevated
		}
		fillRoundedBox(gtx, dims.Size, 8, bg, border)
		call.Add(gtx.Ops)
		return dims
	})
}

// vuMeter renders a sleek live audio VU level bar.
func (t *Theme) vuMeter(gtx layout.Context, rms float64, widthDp, heightDp unit.Dp) layout.Dimensions {
	w := gtx.Dp(widthDp)
	h := gtx.Dp(heightDp)
	size := image.Pt(w, h)
	fillRoundedBox(gtx, size, 4, t.Pal.BgInput, t.Pal.Border)

	level := math.Pow(math.Min(1, rms*12.0), 0.55)
	if level < 0 {
		level = 0
	} else if level > 1 {
		level = 1
	}
	fillW := int(float64(w-2) * level)
	if fillW > 0 {
		r := image.Rect(1, 1, 1+fillW, h-1)
		stack := clip.UniformRRect(r, max(1, h/2-1)).Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1:  f32.Pt(1, 0),
			Color1: t.Pal.Green,
			Stop2:  f32.Pt(float32(w), 0),
			Color2: t.Pal.Rose,
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		stack.Pop()
	}
	return layout.Dimensions{Size: size}
}

// textInput renders a dark-styled single-line text editor.
func (t *Theme) textInput(gtx layout.Context, ed *widget.Editor, hint string) layout.Dimensions {
	ed.SingleLine = true
	ed.Submit = true
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 7, Bottom: 7, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		e := material.Editor(t.Mat, ed, hint)
		e.Color = t.Pal.TextPrimary
		e.HintColor = t.Pal.TextMuted
		e.TextSize = 12
		return e.Layout(gtx)
	})
	call := macro.Stop()
	border := t.Pal.Border
	if gtx.Focused(ed) {
		border = t.Pal.Cyan
	}
	fillRoundedBox(gtx, dims.Size, 7, t.Pal.BgInput, border)
	call.Add(gtx.Ops)
	return dims
}

// ColorPickerState manages the pure-Go interactive HSV color picker modal.
type ColorPickerState struct {
	Open     bool
	Title    string
	AllowOff bool
	H, S, V  float64
	OnChange func(hex string)

	svTag      int
	hueTag     int
	svDragging bool
	hueDrag    bool

	hexEditor widget.Editor
	btnClose  widget.Clickable
	btnOff    widget.Clickable
	backdrop  widget.Clickable
	swatches  [12]widget.Clickable
}

var quickPickerSwatches = []string{
	"#7C3AED", "#38BDF8", "#00E5FF", "#10B981",
	"#F5A93B", "#F97316", "#F43F5E", "#EC4899",
	"#FEF08A", "#FFFFFF", "#4F46E5", "#000000",
}

// Show opens the HSV color picker modal bound to the given hex color and callback.
func (p *ColorPickerState) Show(title, currentHex string, allowOff bool, onChange func(hex string)) {
	p.Open = true
	p.Title = title
	p.AllowOff = allowOff
	p.OnChange = onChange
	col := HexToNRGBA(currentHex)
	p.H, p.S, p.V = NRGBAToHSV(col)
	p.hexEditor.SetText(NRGBAToHex(col))
}

func (p *ColorPickerState) emitCurrent() {
	hex := NRGBAToHex(HSVToNRGBA(p.H, p.S, p.V))
	p.hexEditor.SetText(hex)
	if p.OnChange != nil {
		p.OnChange(hex)
	}
}

// Layout draws the centered HSV color picker modal overlay when Open is true.
func (p *ColorPickerState) Layout(gtx layout.Context, t *Theme) layout.Dimensions {
	if !p.Open {
		return layout.Dimensions{}
	}

	if p.btnClose.Clicked(gtx) || p.backdrop.Clicked(gtx) {
		p.Open = false
		return layout.Dimensions{}
	}
	if p.AllowOff && p.btnOff.Clicked(gtx) {
		p.H, p.S, p.V = 0, 0, 0
		p.emitCurrent()
		p.Open = false
		return layout.Dimensions{}
	}

	for {
		ev, ok := p.hexEditor.Update(gtx)
		if !ok {
			break
		}
		if _, isSubmit := ev.(widget.SubmitEvent); isSubmit {
			txt := strings.TrimSpace(p.hexEditor.Text())
			if !strings.HasPrefix(txt, "#") {
				txt = "#" + txt
			}
			if IsValidHex(txt) {
				c := HexToNRGBA(txt)
				p.H, p.S, p.V = NRGBAToHSV(c)
				if p.OnChange != nil {
					p.OnChange(strings.ToUpper(txt))
				}
			}
		}
	}

	for i, hex := range quickPickerSwatches {
		if p.swatches[i].Clicked(gtx) {
			c := HexToNRGBA(hex)
			p.H, p.S, p.V = NRGBAToHSV(c)
			p.emitCurrent()
		}
	}

	// Dim backdrop
	return layout.Stack{Alignment: layout.Center}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return p.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				paint.FillShape(gtx.Ops, color.NRGBA{R: 0x05, G: 0x07, B: 0x0D, A: 0xC8}, clip.Rect{Max: gtx.Constraints.Max}.Op())
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(330))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return t.cardColored(gtx, 16, t.Pal.BgSurface, t.Pal.BorderBright, func(gtx layout.Context) layout.Dimensions {
				curCol := HSVToNRGBA(p.H, p.S, p.V)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					// Header
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.label(gtx, p.Title, 13.5, font.Bold, t.Pal.TextPrimary)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &p.btnClose, "Done", BtnPrimary, true)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					// 2D Saturation/Value square
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return p.layoutSVSquare(gtx, t)
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					// Hue spectrum bar
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return p.layoutHueBar(gtx, t)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					// Preview swatch + Hex input + Off button
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(32)
								fillRoundedBox(gtx, image.Pt(sz, sz), 7, curCol, t.Pal.BorderBright)
								return layout.Dimensions{Size: image.Pt(sz, sz)}
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.textInput(gtx, &p.hexEditor, "#RRGGBB")
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !p.AllowOff {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return t.button(gtx, &p.btnOff, "Off", BtnSecondary, true)
								})
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					// Quick swatches
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						var rows []layout.FlexChild
						for row := 0; row < 2; row++ {
							r := row
							if r > 0 {
								rows = append(rows, layout.Rigid(layout.Spacer{Height: 6}.Layout))
							}
							rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								var cols []layout.FlexChild
								for c := 0; c < 6; c++ {
									idx := r*6 + c
									hex := quickPickerSwatches[idx]
									if c > 0 {
										cols = append(cols, layout.Rigid(layout.Spacer{Width: 6}.Layout))
									}
									cols = append(cols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return p.swatches[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(22))
											fillRoundedBox(gtx, sz, 5, HexToNRGBA(hex), t.Pal.BorderBright)
											return layout.Dimensions{Size: sz}
										})
									}))
								}
								return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cols...)
							}))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					}),
				)
			})
		}),
	)
}

func (p *ColorPickerState) layoutSVSquare(gtx layout.Context, t *Theme) layout.Dimensions {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(156)
	size := image.Pt(w, h)

	area := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Push(gtx.Ops)
	event.Op(gtx.Ops, &p.svTag)

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &p.svTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			p.svDragging = true
			p.updateSV(pe.Position, w, h)
		case pointer.Drag:
			if p.svDragging {
				p.updateSV(pe.Position, w, h)
			}
		case pointer.Release, pointer.Cancel:
			p.svDragging = false
		}
	}

	// Render crisp 2D SV gradient grid (16x12 tiles)
	const cols, rows = 18, 14
	for r := 0; r < rows; r++ {
		y0 := r * h / rows
		y1 := (r + 1) * h / rows
		v := 1.0 - (float64(r)+0.5)/float64(rows)
		for c := 0; c < cols; c++ {
			x0 := c * w / cols
			x1 := (c + 1) * w / cols
			s := (float64(c) + 0.5) / float64(cols)
			paint.FillShape(gtx.Ops, HSVToNRGBA(p.H, s, v), clip.Rect(image.Rect(x0, y0, x1, y1)).Op())
		}
	}

	// Crosshair cursor
	cx := int(p.S * float64(w))
	cy := int((1.0 - p.V) * float64(h))
	rad := gtx.Dp(7)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xCC}, clip.Stroke{
		Path:  clip.Ellipse(image.Rect(cx-rad-1, cy-rad-1, cx+rad+1, cy+rad+1)).Path(gtx.Ops),
		Width: 2,
	}.Op())
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, clip.Stroke{
		Path:  clip.Ellipse(image.Rect(cx-rad, cy-rad, cx+rad, cy+rad)).Path(gtx.Ops),
		Width: 2,
	}.Op())

	area.Pop()
	fillRoundedBox(gtx, size, 8, color.NRGBA{}, t.Pal.BorderBright)
	return layout.Dimensions{Size: size}
}

func (p *ColorPickerState) updateSV(pos f32.Point, w, h int) {
	s := float64(pos.X) / float64(max(1, w))
	v := 1.0 - float64(pos.Y)/float64(max(1, h))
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
	p.S = s
	p.V = v
	p.emitCurrent()
}

func (p *ColorPickerState) layoutHueBar(gtx layout.Context, t *Theme) layout.Dimensions {
	w := gtx.Constraints.Max.X
	h := gtx.Dp(18)
	size := image.Pt(w, h)

	area := clip.UniformRRect(image.Rectangle{Max: size}, h/2).Push(gtx.Ops)
	event.Op(gtx.Ops, &p.hueTag)

	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &p.hueTag,
			Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			p.hueDrag = true
			p.updateHue(pe.Position.X, w)
		case pointer.Drag:
			if p.hueDrag {
				p.updateHue(pe.Position.X, w)
			}
		case pointer.Release, pointer.Cancel:
			p.hueDrag = false
		}
	}

	const segs = 36
	for i := 0; i < segs; i++ {
		x0 := i * w / segs
		x1 := (i + 1) * w / segs
		hue := (float64(i) + 0.5) * 360.0 / float64(segs)
		paint.FillShape(gtx.Ops, HSVToNRGBA(hue, 1, 1), clip.Rect(image.Rect(x0, 0, x1, h)).Op())
	}

	cx := int((p.H / 360.0) * float64(w))
	if cx < 4 {
		cx = 4
	} else if cx > w-4 {
		cx = w - 4
	}
	marker := image.Rect(cx-3, 1, cx+3, h-1)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}, clip.UniformRRect(marker, 2).Op(gtx.Ops))

	area.Pop()
	fillRoundedBox(gtx, size, 9, color.NRGBA{}, t.Pal.BorderBright)
	return layout.Dimensions{Size: size}
}

func (p *ColorPickerState) updateHue(x float32, w int) {
	ratio := float64(x) / float64(max(1, w))
	if ratio < 0 {
		ratio = 0
	} else if ratio > 0.999 {
		ratio = 0.999
	}
	p.H = ratio * 360.0
	p.emitCurrent()
}
