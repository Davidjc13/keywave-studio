package studio

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/Davidjc13/keywave-studio/internal/config"
)

func (s *StudioApp) layoutTopBar(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme

	if s.btnRescan.Clicked(gtx) {
		go func() { _ = s.client.Rescan() }()
	}
	if s.btnKBSelect.Clicked(gtx) && len(snap.Keyboard.Keyboards) > 1 {
		opts := make([]selectorOption, 0, len(snap.Keyboard.Keyboards))
		for _, kb := range snap.Keyboard.Keyboards {
			opts = append(opts, selectorOption{
				ID:       kb.Name,
				Label:    kb.Name,
				Sublabel: fmt.Sprintf("%s • %d LEDs", kb.LayoutTag, kb.NumLEDs),
				Active:   kb.Name == snap.Keyboard.Name,
			})
		}
		s.selector.Show("Select Keyboard Device", opts, func(id, _ string) {
			go func() {
				_ = s.client.PatchConfig(map[string]any{"device_name": id})
				_ = s.client.RefreshState()
			}()
		})
	}
	if s.btnAudioPick.Clicked(gtx) {
		s.openAudioSelector(snap)
	}

	barH := gtx.Dp(58)
	barW := gtx.Constraints.Max.X
	paint.FillShape(gtx.Ops, t.Pal.BgTopBar, clip.Rect{Max: image.Pt(barW, barH)}.Op())

	barGtx := gtx
	barGtx.Constraints = layout.Exact(image.Pt(barW, barH))
	layout.W.Layout(barGtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = barW
		gtx.Constraints.Max.X = barW
		gtx.Constraints.Min.Y = 0
		return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			// Left: Brand + Keyboard selector + Rescan (flexes to push status pills right)
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(32)
						r := image.Rectangle{Max: image.Pt(sz, sz)}
						stack := clip.UniformRRect(r, gtx.Dp(8)).Push(gtx.Ops)
						paint.LinearGradientOp{
							Stop1:  f32.Pt(0, 0),
							Color1: t.Pal.Accent,
							Stop2:  f32.Pt(float32(sz), float32(sz)),
							Color2: t.Pal.Cyan,
						}.Add(gtx.Ops)
						paint.PaintOp{}.Add(gtx.Ops)
						stack.Pop()
						cGtx := gtx
						cGtx.Constraints = layout.Exact(image.Pt(sz, sz))
						layout.Center.Layout(cGtx, func(gtx layout.Context) layout.Dimensions {
							return t.label(gtx, "KW", 12, font.Bold, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
						})
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						kbName := "Detecting keyboard..."
						badgeTxt := "No Device"
						if snap.Keyboard.Connected {
							kbName = snap.Keyboard.Name
							badgeTxt = fmt.Sprintf("%s • %d LEDs", snap.Keyboard.LayoutTag, snap.Keyboard.NumLEDs)
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.label(gtx, "KEYWAVE STUDIO", 13, font.Bold, t.Pal.TextPrimary)
									}),
									layout.Rigid(layout.Spacer{Width: 8}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.pillBadge(gtx, badgeTxt, t.Pal.AccentSoft, t.Pal.Cyan)
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: 2}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if len(snap.Keyboard.Keyboards) > 1 {
									return t.button(gtx, &s.btnKBSelect, kbName+" ▾", BtnGhost, true)
								}
								return t.label(gtx, kbName, 11, font.Normal, t.Pal.TextSecondary)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := "Rescan"
						if snap.Rescanning {
							lbl = "Scanning..."
						}
						return t.button(gtx, &s.btnRescan, lbl, BtnSecondary, true)
					}),
				)
			}),

			// Right: Live status pills (Audio VU, Telemetry, Daemon Status)
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					// Audio pill + VU
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						activeAudio := snap.Audio.Active
						if activeAudio == "" {
							activeAudio = "Auto Audio"
						}
						if len(activeAudio) > 18 {
							activeAudio = activeAudio[:16] + ".."
						}
						return s.btnAudioPick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = 0
							macro := op.Record(gtx.Ops)
							dims := layout.Inset{Top: 6, Bottom: 6, Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.label(gtx, activeAudio, 11, font.Medium, t.Pal.TextPrimary)
									}),
									layout.Rigid(layout.Spacer{Width: 8}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.vuMeter(gtx, snap.RMS, 56, 7)
									}),
								)
							})
							call := macro.Stop()
							border := t.Pal.Border
							bg := t.Pal.BgSurface
							if s.btnAudioPick.Hovered() {
								border = t.Pal.Cyan
								bg = t.Pal.BgSurfaceAlt
							}
							fillRoundedBox(gtx, dims.Size, 14, bg, border)
							call.Add(gtx.Ops)
							return dims
						})
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					// Hardware telemetry pill (fixed-width digits prevent horizontal jitter)
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gpuKind := snap.Telemetry.GPUKind
						if gpuKind == "" {
							gpuKind = "GPU"
						}
						txt := fmt.Sprintf("CPU %2d%% · RAM %2d%% · %s %2d°C",
							int(math.Round(snap.Telemetry.CPUPct)),
							int(math.Round(snap.Telemetry.RAMPct)),
							gpuKind,
							int(math.Round(snap.Telemetry.GPUTemp)),
						)
						return t.statusPill(gtx, color.NRGBA{}, txt)
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					// Connection & FPS pill
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dotCol := t.Pal.Green
						txt := "30 FPS Live "
						switch {
						case snap.Rescanning:
							dotCol = t.Pal.Amber
							txt = "Scanning USB"
						case !snap.StreamOnline || !snap.Connected:
							dotCol = t.Pal.Rose
							txt = "Reconnecting"
						case snap.Parked:
							dotCol = t.Pal.Cyan
							txt = "Idle Standby"
						}
						return t.statusPill(gtx, dotCol, txt)
					}),
				)
			}),
		)
	})
	})
	return layout.Dimensions{Size: image.Pt(barW, barH)}
}

func (t *Theme) pillBadge(gtx layout.Context, txt string, bg, fg color.NRGBA) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 2, Bottom: 2, Left: 7, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.label(gtx, txt, 10, font.Bold, fg)
	})
	call := macro.Stop()
	fillRoundedBox(gtx, dims.Size, 10, bg, WithAlpha(fg, 0x55))
	call.Add(gtx.Ops)
	return dims
}

func (t *Theme) statusPill(gtx layout.Context, dot color.NRGBA, txt string) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 6, Bottom: 6, Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if dot.A == 0 {
					return layout.Dimensions{}
				}
				sz := gtx.Dp(7)
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					paint.FillShape(gtx.Ops, dot, clip.Ellipse(image.Rect(0, 0, sz, sz)).Op(gtx.Ops))
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.monoLabel(gtx, txt, 10.5, font.Medium, t.Pal.TextPrimary)
			}),
		)
	})
	call := macro.Stop()
	fillRoundedBox(gtx, dims.Size, 14, t.Pal.BgSurface, t.Pal.Border)
	call.Add(gtx.Ops)
	return dims
}

func (s *StudioApp) layoutNavRail(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	railW := gtx.Dp(188)
	gtx.Constraints.Min.X = railW
	gtx.Constraints.Max.X = railW

	items := []struct {
		sec   navSection
		title string
		sub   string
	}{
		{navLighting, "Lighting", "Modes & Palettes"},
		{navPaint, "Per-Key Paint", "Keys & Game Presets"},
		{navMouse, "Mouse RGB", "8-Zone Wave & Colors"},
		{navDynamics, "Dynamics & Sync", "Sliders & Audio"},
		{navProfiles, "Profiles", "Save & Load Setups"},
	}

	for i, it := range items {
		if s.navClicks[i].Clicked(gtx) {
			s.activeNav = it.sec
		}
	}
	if s.btnCycle.Clicked(gtx) {
		go func() {
			// Cycle through modes via daemon /api/cycle
			_ = s.client.postConfigEndpoint("/api/cycle", map[string]any{}, 5*time.Second)
		}()
	}

	macro := op.Record(gtx.Ops)
	railGtx := gtx
	railGtx.Constraints.Min.Y = railGtx.Constraints.Max.Y
	dims := layout.Inset{Top: 14, Bottom: 14, Left: 10, Right: 10}.Layout(railGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var children []layout.FlexChild
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return t.label(gtx, "WORKSPACE", 10, font.Bold, t.Pal.TextMuted)
					})
				}))
				for i, it := range items {
					idx := i
					item := it
					active := s.activeNav == item.sec
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return s.navClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								bg := color.NRGBA{}
								border := color.NRGBA{}
								titleCol := t.Pal.TextSecondary
								if active {
									bg = t.Pal.AccentSoft
									border = WithAlpha(t.Pal.Cyan, 0x90)
									titleCol = t.Pal.TextPrimary
								} else if s.navClicks[idx].Hovered() {
									bg = t.Pal.BgSurface
									titleCol = t.Pal.TextPrimary
								}
								m := op.Record(gtx.Ops)
								d := layout.Inset{Top: 9, Bottom: 9, Left: 11, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !active {
												return layout.Spacer{Width: 3}.Layout(gtx)
											}
											bar := image.Pt(gtx.Dp(3), gtx.Dp(22))
											fillRoundedBox(gtx, bar, 2, t.Pal.Cyan, color.NRGBA{})
											return layout.Dimensions{Size: bar}
										}),
										layout.Rigid(layout.Spacer{Width: 8}.Layout),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return t.label(gtx, item.title, 12.5, font.Bold, titleCol)
												}),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return t.label(gtx, item.sub, 10, font.Normal, t.Pal.TextMuted)
												}),
											)
										}),
									)
								})
								c := m.Stop()
								fillRoundedBox(gtx, d.Size, 8, bg, border)
								c.Add(gtx.Ops)
								return d
							})
						})
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),

			// Footer quick action
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.cardColored(gtx, 10, t.Pal.BgSurface, t.Pal.Border, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return t.label(gtx, "ACTIVE MODE", 9.5, font.Bold, t.Pal.TextMuted)
						}),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return t.label(gtx, strings.ToUpper(activeModeID(snap.Config)), 12, font.Bold, t.Pal.Cyan)
						}),
						layout.Rigid(layout.Spacer{Height: 8}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return t.button(gtx, &s.btnCycle, "Cycle Mode", BtnSecondary, true)
						}),
					)
				})
			}),
		)
	})
	call := macro.Stop()
	paint.FillShape(gtx.Ops, t.Pal.BgRail, clip.Rect{Max: image.Pt(railW, gtx.Constraints.Max.Y)}.Op())
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(railW, dims.Size.Y)}
}

func activeModeID(cfg config.StudioConfig) string {
	if cfg.Mode == "music" && cfg.WaveStyle == "pulse" {
		return "pulse"
	}
	return cfg.Mode
}

func (s *StudioApp) layoutMainWorkspace(gtx layout.Context, snap Snapshot) layout.Dimensions {
	sections := []layout.Widget{}

	// Persistent live keyboard stage on Lighting and Per-Key Paint
	if s.activeNav == navLighting || s.activeNav == navPaint {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return s.layoutKeyboardStage(gtx, snap)
		})
	}

	switch s.activeNav {
	case navLighting:
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return s.layoutLightingView(gtx, snap)
		})
	case navPaint:
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return s.layoutPaintView(gtx, snap)
		})
	case navMouse:
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return s.layoutMouseView(gtx, snap)
		})
	case navDynamics:
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return s.layoutDynamicsView(gtx, snap)
		})
	case navProfiles:
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return s.layoutProfilesView(gtx, snap)
		})
	}

	return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return s.mainList.Layout(gtx, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: 14}.Layout(gtx, sections[i])
		})
	})
}

func (s *StudioApp) layoutKeyboardStage(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	hint := "Live Matrix Mirror — Left-click/drag to paint keys, right-click to erase"
	hintCol := t.Pal.TextMuted
	if s.recordKeys {
		action := "paint"
		if s.eraseMode {
			action = "erase"
		}
		hint = fmt.Sprintf("RECORDING PHYSICAL KEYS — Press any key on your keyboard to %s it", action)
		hintCol = t.Pal.Amber
	}
	return t.card(gtx, 12, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.label(gtx, hint, 11.5, font.Medium, hintCol)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.monoLabel(gtx, fmt.Sprintf("BRIGHTNESS %d%%", int(math.Round(snap.Config.Brightness))), 10.5, font.Bold, t.Pal.TextSecondary)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.kbCanvas.Layout(gtx, t, snap.Keyboard, snap.LEDs, snap.Aura, s.eraseMode, func(led int, erase bool) {
					col := s.brushHex
					if erase {
						col = "erase"
					}
					go func() {
						_ = s.client.Paint([]int{led}, col, false, "")
					}()
				})
			}),
		)
	})
}

// --- VIEW 1: LIGHTING (Modes, Music Wave, Palettes & Color Stops) ---

func (s *StudioApp) layoutLightingView(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	cfg := snap.Config
	curMode := activeModeID(cfg)

	for i, m := range studioModes {
		if s.modeClicks[i].Clicked(gtx) {
			switch m.ID {
			case "music":
				if cfg.WaveStyle == "pulse" {
					s.patchAsync(map[string]any{"mode": "music", "wave_style": "area"})
				} else {
					s.patchAsync(map[string]any{"mode": "music"})
				}
			case "pulse":
				s.patchAsync(map[string]any{"mode": "pulse", "wave_style": "pulse"})
			default:
				s.patchAsync(map[string]any{"mode": m.ID})
			}
		}
	}

	if s.btnWaveArea.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": "music", "wave_style": "area"})
	}
	if s.btnWaveLine.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": "music", "wave_style": "line"})
	}
	if s.btnWaveOsc.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": "music", "wave_style": "osc"})
	}
	if s.btnWavePulse.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": "pulse", "wave_style": "pulse"})
	}
	waveModeTarget := "music"
	if curMode == "pulse" {
		waveModeTarget = "pulse"
	}
	if s.btnWaveColPalette.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": waveModeTarget, "wave_color_mode": "palette"})
	}
	if s.btnWaveColCustom.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": waveModeTarget, "wave_color_mode": "custom"})
	}
	if s.btnWaveLineCol.Clicked(gtx) {
		s.colorPicker.Show("Wave Line Color", cfg.WaveLineHex, false, func(hex string) {
			s.patchAsync(map[string]any{"mode": waveModeTarget, "wave_color_mode": "custom", "wave_line_hex": hex})
		})
	}
	if s.btnWaveBgCol.Clicked(gtx) {
		s.colorPicker.Show("Wave Background Color", cfg.WaveBgHex, true, func(hex string) {
			s.patchAsync(map[string]any{"mode": waveModeTarget, "wave_color_mode": "custom", "wave_bg_hex": hex})
		})
	}
	if s.btnWaveBgOff.Clicked(gtx) {
		s.patchAsync(map[string]any{"mode": waveModeTarget, "wave_color_mode": "custom", "wave_bg_hex": "#000000"})
	}
	if s.btnAudioModal.Clicked(gtx) {
		s.openAudioSelector(snap)
	}
	if s.btnAudioAuto.Clicked(gtx) {
		go func() {
			_ = s.client.PatchConfig(map[string]any{"audio_source": "", "audio_source_name": ""})
			_ = s.client.RefreshState()
		}()
	}
	if s.btnAudioRefresh.Clicked(gtx) {
		go func() { _ = s.client.RefreshAudio() }()
	}

	if len(s.palClicks) != len(snap.Palettes) {
		s.palClicks = make([]widget.Clickable, len(snap.Palettes))
	}
	for i, pal := range snap.Palettes {
		if s.palClicks[i].Clicked(gtx) {
			s.patchAsync(map[string]any{"palette": pal.ID})
		}
	}

	if s.btnColPrimary.Clicked(gtx) {
		s.colorPicker.Show("Low / Base Color", cfg.Primary, false, func(hex string) {
			s.patchAsync(map[string]any{"primary": hex})
		})
	}
	if s.btnColSecondary.Clicked(gtx) {
		s.colorPicker.Show("Mid / Wave Color", cfg.Secondary, false, func(hex string) {
			s.patchAsync(map[string]any{"secondary": hex})
		})
	}
	if s.btnColAccent.Clicked(gtx) {
		s.colorPicker.Show("Peak / Top Color", cfg.Accent, false, func(hex string) {
			s.patchAsync(map[string]any{"accent": hex})
		})
	}
	if s.btnColResting.Clicked(gtx) {
		s.colorPicker.Show("Idle Standby Glow", cfg.RestingHex, true, func(hex string) {
			s.patchAsync(map[string]any{"resting_hex": hex})
		})
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Lighting Engine Modes Card
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.card(gtx, 14, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				rows = append(rows,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Lighting Engine Modes", "10 real-time modes")
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
				)
				for r := 0; r < len(studioModes); r += 2 {
					rowIdx := r
					if r > 0 {
						rows = append(rows, layout.Rigid(layout.Spacer{Height: 8}.Layout))
					}
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return s.layoutModeCard(gtx, rowIdx, curMode)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if rowIdx+1 >= len(studioModes) {
									return layout.Dimensions{}
								}
								return s.layoutModeCard(gtx, rowIdx+1, curMode)
							}),
						)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),

		// Music Wave & Audio Controls Card
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ws := cfg.WaveStyle
			if curMode == "pulse" {
				ws = "pulse"
			}
			wcm := cfg.WaveColorMode
			if wcm == "" {
				wcm = "palette"
			}
			btnStyle := func(active bool) ButtonStyle {
				if active {
					return BtnActive
				}
				return BtnSecondary
			}
			return t.card(gtx, 14, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Music Wave Style & Audio Source", fmt.Sprintf("%s · %s", strings.ToUpper(ws), strings.ToUpper(wcm)))
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					// Wave style row
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWaveArea, "Area Bars", btnStyle(ws == "area"), false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWaveLine, "Spectrum Line", btnStyle(ws == "line"), false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWaveOsc, "Oscilloscope", btnStyle(ws == "osc"), false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWavePulse, "Beat Pulse", btnStyle(ws == "pulse"), false)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					// Color mode + Line/BG pickers
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWaveColPalette, "Palette", btnStyle(wcm == "palette"), true)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWaveColCustom, "Custom Line & BG", btnStyle(wcm == "custom"), true)
							}),
							layout.Rigid(layout.Spacer{Width: 14}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnWaveLineCol, "Line", cfg.WaveLineHex, false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnWaveBgCol, "BG", cfg.WaveBgHex, false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnWaveBgOff, "Off", BtnSecondary, true)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					// Audio source row
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						modeTxt := "AUTO"
						modeCol := t.Pal.Green
						if cfg.AudioSource != "" {
							isApp := strings.HasPrefix(cfg.AudioSource, "app:")
							if snap.Audio.ManualLocked {
								if isApp {
									modeTxt = "APP"
									modeCol = t.Pal.Accent
								} else {
									modeTxt = "MANUAL"
									modeCol = t.Pal.Cyan
								}
							} else {
								if isApp {
									modeTxt = "APP OFFLINE→AUTO"
								} else {
									modeTxt = "OFFLINE→AUTO"
								}
								modeCol = t.Pal.Amber
							}
						}
						activeName := snap.Audio.Active
						if activeName == "" {
							activeName = "Default Output"
						}
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.pillBadge(gtx, modeTxt, WithAlpha(modeCol, 0x26), modeCol)
									}),
									layout.Rigid(layout.Spacer{Width: 8}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.label(gtx, activeName, 12, font.Medium, t.Pal.TextPrimary)
									}),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnAudioModal, "Select App / Output ▾", BtnSecondary, true)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if cfg.AudioSource == "" {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return t.button(gtx, &s.btnAudioAuto, "Auto", BtnSecondary, true)
										})
									}),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										lbl := "Refresh"
										if snap.AudioUpdating {
											lbl = "..."
										}
										return t.button(gtx, &s.btnAudioRefresh, lbl, BtnSecondary, true)
									}),
								)
							}),
						)
					}),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),

		// Curated Palettes & Color Stops Card
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.card(gtx, 14, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				rows = append(rows,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Curated Palettes & Color Stops", "Click any stop to open HSV picker")
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
				)
				for r := 0; r < len(snap.Palettes); r += 3 {
					start := r
					if r > 0 {
						rows = append(rows, layout.Rigid(layout.Spacer{Height: 8}.Layout))
					}
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						var cols []layout.FlexChild
						for c := 0; c < 3; c++ {
							idx := start + c
							if c > 0 {
								cols = append(cols, layout.Rigid(layout.Spacer{Width: 8}.Layout))
							}
							cols = append(cols, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if idx >= len(snap.Palettes) {
									return layout.Dimensions{}
								}
								return s.layoutPaletteCard(gtx, idx, snap.Palettes[idx], cfg.Palette == snap.Palettes[idx].ID)
							}))
						}
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cols...)
					}))
				}

				rows = append(rows,
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnColPrimary, "Low / Base", cfg.Primary, true)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnColSecondary, "Mid / Wave", cfg.Secondary, true)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnColAccent, "Peak / Top", cfg.Accent, true)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnColResting, "Idle Glow", cfg.RestingHex, true)
							}),
						)
					}),
				)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
	)
}

func (s *StudioApp) layoutModeCard(gtx layout.Context, idx int, activeMode string) layout.Dimensions {
	t := s.theme
	m := studioModes[idx]
	active := m.ID == activeMode
	bg := t.Pal.BgSurfaceAlt
	border := t.Pal.Border
	if active {
		bg = t.Pal.AccentSoft
		border = t.Pal.Cyan
	} else if s.modeClicks[idx].Hovered() {
		bg = t.Pal.BgElevated
		border = t.Pal.BorderBright
	}
	return s.modeClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 9, Bottom: 9, Left: 11, Right: 11}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return t.label(gtx, m.Name, 12.5, font.Bold, t.Pal.TextPrimary)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							tagCol := t.Pal.TextMuted
							tagBg := t.Pal.BgInput
							if active {
								tagCol = t.Pal.Cyan
								tagBg = WithAlpha(t.Pal.Cyan, 0x22)
							}
							return t.pillBadge(gtx, m.Tag, tagBg, tagCol)
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: 3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.label(gtx, m.Desc, 10.5, font.Normal, t.Pal.TextSecondary)
				}),
			)
		})
		call := macro.Stop()
		fillRoundedBox(gtx, dims.Size, 8, bg, border)
		call.Add(gtx.Ops)
		return dims
	})
}

func (s *StudioApp) layoutPaletteCard(gtx layout.Context, idx int, p config.PaletteDef, active bool) layout.Dimensions {
	t := s.theme
	bg := t.Pal.BgSurfaceAlt
	border := t.Pal.Border
	if active {
		bg = t.Pal.AccentSoft
		border = t.Pal.Cyan
	} else if s.palClicks[idx].Hovered() {
		bg = t.Pal.BgElevated
		border = t.Pal.BorderBright
	}
	return s.palClicks[idx].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Constraints.Max.X
					h := gtx.Dp(10)
					r := image.Rectangle{Max: image.Pt(w, h)}
					outer := clip.UniformRRect(r, 5).Push(gtx.Ops)
					left := clip.Rect(image.Rect(0, 0, w/2+1, h)).Push(gtx.Ops)
					paint.LinearGradientOp{
						Stop1:  f32.Pt(0, 0),
						Color1: HexToNRGBA(p.Primary),
						Stop2:  f32.Pt(float32(max(1, w/2)), 0),
						Color2: HexToNRGBA(p.Secondary),
					}.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					left.Pop()
					right := clip.Rect(image.Rect(w/2, 0, w, h)).Push(gtx.Ops)
					paint.LinearGradientOp{
						Stop1:  f32.Pt(float32(w/2), 0),
						Color1: HexToNRGBA(p.Secondary),
						Stop2:  f32.Pt(float32(max(1, w)), 0),
						Color2: HexToNRGBA(p.Accent),
					}.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					right.Pop()
					outer.Pop()
					return layout.Dimensions{Size: image.Pt(w, h)}
				}),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return t.label(gtx, p.Name, 11.5, font.Medium, t.Pal.TextPrimary)
				}),
			)
		})
		call := macro.Stop()
		fillRoundedBox(gtx, dims.Size, 8, bg, border)
		call.Add(gtx.Ops)
		return dims
	})
}

// --- VIEW 2: PER-KEY PAINT & GAME PRESETS ---

func (s *StudioApp) layoutPaintView(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	cfg := snap.Config

	if s.btnBrushCol.Clicked(gtx) {
		s.eraseMode = false
		s.colorPicker.Show("Key Brush Color", s.brushHex, false, func(hex string) {
			s.brushHex = hex
		})
	}
	if s.btnRecordKeys.Clicked(gtx) {
		s.recordKeys = !s.recordKeys
	}
	if s.btnEraser.Clicked(gtx) {
		s.eraseMode = !s.eraseMode
	}
	if s.btnCustomBgTgl.Clicked(gtx) {
		s.patchAsync(map[string]any{"custom_use_bg": !cfg.CustomUseBg, "mode": "custom"})
	}
	if s.btnCustomBgCol.Clicked(gtx) {
		s.colorPicker.Show("Game Background Color", cfg.CustomBgHex, true, func(hex string) {
			s.patchAsync(map[string]any{"custom_bg_hex": hex, "custom_use_bg": true, "mode": "custom"})
		})
	}
	if s.btnCustomBgOff.Clicked(gtx) {
		s.patchAsync(map[string]any{"custom_bg_hex": "#000000", "custom_use_bg": true, "mode": "custom"})
	}
	if s.btnFill.Clicked(gtx) {
		go func() { _ = s.client.Paint(nil, "", false, "fill") }()
	}
	if s.btnClear.Clicked(gtx) {
		go func() { _ = s.client.Paint(nil, "", true, "") }()
	}
	if s.btnTplFPS.Clicked(gtx) {
		go func() { _ = s.client.Paint(nil, "", false, "fps") }()
	}
	if s.btnTplBG3.Clicked(gtx) {
		go func() { _ = s.client.Paint(nil, "", false, "bg3") }()
	}
	if s.btnTplCoder.Clicked(gtx) {
		go func() { _ = s.client.Paint(nil, "", false, "coder") }()
	}

	saveGame := func() {
		name := strings.TrimSpace(s.gamePresetEd.Text())
		if name == "" {
			return
		}
		go func() { _ = s.client.GamePresetOp("save", name, "") }()
	}
	if s.btnSaveGame.Clicked(gtx) {
		saveGame()
	}
	for {
		ev, ok := s.gamePresetEd.Update(gtx)
		if !ok {
			break
		}
		if _, isSub := ev.(widget.SubmitEvent); isSub {
			saveGame()
		}
	}

	if len(s.gameLoadClicks) != len(cfg.GamePresets) {
		s.gameLoadClicks = make([]widget.Clickable, len(cfg.GamePresets))
		s.gameDelClicks = make([]widget.Clickable, len(cfg.GamePresets))
	}
	for i, gp := range cfg.GamePresets {
		if s.gameLoadClicks[i].Clicked(gtx) {
			s.gamePresetEd.SetText(gp.Name)
			go func(name, id string) { _ = s.client.GamePresetOp("load", name, id) }(gp.Name, gp.ID)
		}
		if s.gameDelClicks[i].Clicked(gtx) {
			go func(id string) { _ = s.client.GamePresetOp("delete", "", id) }(gp.ID)
		}
	}

	btnSt := func(active bool) ButtonStyle {
		if active {
			return BtnActive
		}
		return BtnSecondary
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// Brush & Paint Tools
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.card(gtx, 14, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Per-Key Paint Tools", "Click or drag on keyboard above")
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnBrushCol, "Brush", s.brushHex, true)
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								lbl := "Record Keys"
								st := BtnSecondary
								if s.recordKeys {
									lbl = "● Recording Keys"
									st = BtnDanger
								}
								return t.button(gtx, &s.btnRecordKeys, lbl, st, false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnEraser, "Eraser", btnSt(s.eraseMode), false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnFill, "Fill All", BtnSecondary, false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnClear, "Clear All", BtnDanger, false)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.label(gtx, "Custom Unpainted Key Backdrop (Game BG)", 12, font.Medium, t.Pal.TextPrimary)
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.pillSwitch(gtx, &s.btnCustomBgTgl, cfg.CustomUseBg)
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.colorSwatch(gtx, &s.btnCustomBgCol, "BG Color", cfg.CustomBgHex, false)
							}),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnCustomBgOff, "Black Out", BtnSecondary, true)
							}),
						)
					}),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),

		// Built-in Templates & Custom Game Presets
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.card(gtx, 14, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				rows = append(rows,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Game Presets & Templates", "Auto-remaps across keyboard models")
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnTplFPS, "FPS WASD", btnSt(cfg.ActiveGamePreset == "tpl:fps"), false)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnTplBG3, "RPG Hotbar", btnSt(cfg.ActiveGamePreset == "tpl:bg3"), false)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnTplCoder, "Coder / Vim", btnSt(cfg.ActiveGamePreset == "tpl:coder"), false)
							}),
							layout.Rigid(layout.Spacer{Width: 16}.Layout),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return t.textInput(gtx, &s.gamePresetEd, "New game preset (e.g. Valorant)...")
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &s.btnSaveGame, "+ Save Game", BtnPrimary, false)
							}),
						)
					}),
				)

				if len(cfg.GamePresets) > 0 {
					rows = append(rows, layout.Rigid(layout.Spacer{Height: 12}.Layout))
					for i, gp := range cfg.GamePresets {
						idx := i
						preset := gp
						active := cfg.ActiveGamePreset == preset.ID
						rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lbl := fmt.Sprintf("%s (%d keys)", preset.Name, len(preset.Keys))
										return t.button(gtx, &s.gameLoadClicks[idx], lbl, btnSt(active), false)
									}),
									layout.Rigid(layout.Spacer{Width: 8}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.gameDelClicks[idx], "Delete", BtnDanger, true)
									}),
								)
							})
						}))
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
	)
}

// --- VIEW 3: MOUSE RGB ---

func (s *StudioApp) layoutMouseView(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	cfg := snap.Config
	m := snap.Mouse

	if s.btnMouseToggle.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_enabled": !cfg.MouseEnabled})
	}
	if s.btnMouseSelect.Clicked(gtx) && len(m.Mice) > 1 {
		opts := make([]selectorOption, 0, len(m.Mice))
		for _, name := range m.Mice {
			opts = append(opts, selectorOption{ID: name, Label: name, Active: name == m.Name})
		}
		s.selector.Show("Select Mouse Device", opts, func(id, _ string) {
			go func() {
				_ = s.client.PatchConfig(map[string]any{"mouse_device": id})
				_ = s.client.RefreshState()
			}()
		})
	}
	if s.btnMouseSpectrum.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_enabled": true, "mouse_style": "spectrum"})
	}
	if s.btnMouseVU.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_enabled": true, "mouse_style": "vu"})
	}
	if s.btnMousePulse.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_enabled": true, "mouse_style": "pulse"})
	}
	if s.btnMouseFollow.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_enabled": true, "mouse_style": "follow"})
	}
	if s.btnMouseHWGrad.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_hw_gradient": !cfg.MouseHWGradient})
	}
	if s.btnMouseSync.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_color_mode": "sync"})
	}
	if s.btnMouseCustom.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_color_mode": "custom"})
	}
	if s.btnCopyKBToMouse.Clicked(gtx) {
		s.patchAsync(map[string]any{
			"mouse_color_mode": "custom",
			"mouse_primary":    cfg.Primary,
			"mouse_secondary":  cfg.Secondary,
			"mouse_accent":     cfg.Accent,
		})
	}
	if s.btnMousePri.Clicked(gtx) {
		s.colorPicker.Show("Mouse Low Color", cfg.MousePrimary, false, func(hex string) {
			s.patchAsync(map[string]any{"mouse_color_mode": "custom", "mouse_primary": hex})
		})
	}
	if s.btnMouseSec.Clicked(gtx) {
		s.colorPicker.Show("Mouse Mid Color", cfg.MouseSecondary, false, func(hex string) {
			s.patchAsync(map[string]any{"mouse_color_mode": "custom", "mouse_secondary": hex})
		})
	}
	if s.btnMouseAcc.Clicked(gtx) {
		s.colorPicker.Show("Mouse Peak Color", cfg.MouseAccent, false, func(hex string) {
			s.patchAsync(map[string]any{"mouse_color_mode": "custom", "mouse_accent": hex})
		})
	}
	if s.btnMouseBg.Clicked(gtx) {
		s.colorPicker.Show("Mouse Backdrop Color", cfg.MouseBgHex, true, func(hex string) {
			s.patchAsync(map[string]any{"mouse_color_mode": "custom", "mouse_bg_hex": hex})
		})
	}
	if s.btnMouseBgOff.Clicked(gtx) {
		s.patchAsync(map[string]any{"mouse_color_mode": "custom", "mouse_bg_hex": "#000000"})
	}
	if s.btnCopyUdev.Clicked(gtx) && m.PermissionHint != "" {
		s.copyToClipboard(gtx, m.PermissionHint)
		s.udevCopiedUntil = time.Now().Add(1500 * time.Millisecond)
	}

	btnSt := func(active bool) ButtonStyle {
		if active {
			return BtnActive
		}
		return BtnSecondary
	}

	badgeTxt := "Preview Ready"
	badgeCol := t.Pal.TextSecondary
	if m.PermissionHint != "" {
		badgeTxt = m.Name + " • udev Needed"
		badgeCol = t.Pal.Amber
	} else if m.Connected {
		tag := "Gradient HID"
		if m.Backend == "openrgb" {
			tag = fmt.Sprintf("%d LEDs", m.NumLEDs)
		}
		badgeTxt = fmt.Sprintf("%s • %s", m.Name, tag)
		badgeCol = t.Pal.Green
	}

	return t.card(gtx, 16, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.label(gtx, "MOUSE RGB ENGINE", 12, font.Bold, t.Pal.TextPrimary)
							}),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.pillBadge(gtx, badgeTxt, WithAlpha(badgeCol, 0x24), badgeCol)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if len(m.Mice) <= 1 {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return t.button(gtx, &s.btnMouseSelect, m.Name+" ▾", BtnSecondary, true)
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.label(gtx, "Mouse Wave", 12, font.Medium, t.Pal.TextSecondary)
							}),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.pillSwitch(gtx, &s.btnMouseToggle, cfg.MouseEnabled)
							}),
						)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					// Left: Live 8-Zone Vector Mouse Canvas
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.cardColored(gtx, 16, t.Pal.BgInput, t.Pal.Border, func(gtx layout.Context) layout.Dimensions {
							return LayoutMouseCanvas(gtx, t, snap.MouseLEDs, cfg.MouseEnabled, 150, 236)
						})
					}),
					layout.Rigid(layout.Spacer{Width: 16}.Layout),
					// Right: Mouse Controls
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						mStyle := cfg.MouseStyle
						mColMode := cfg.MouseColorMode
						if mColMode != "custom" {
							mColMode = "sync"
						}
						var colChildren []layout.FlexChild
						colChildren = append(colChildren,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.sectionHeader(gtx, "Mouse Wave Style", "")
							}),
							layout.Rigid(layout.Spacer{Height: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnMouseSpectrum, "Spectrum", btnSt(cfg.MouseEnabled && mStyle == "spectrum"), false)
									}),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnMouseVU, "VU Fill", btnSt(cfg.MouseEnabled && mStyle == "vu"), false)
									}),
								)
							}),
							layout.Rigid(layout.Spacer{Height: 6}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnMousePulse, "Beat Pulse", btnSt(cfg.MouseEnabled && mStyle == "pulse"), false)
									}),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnMouseFollow, "Mirror KB", btnSt(cfg.MouseEnabled && mStyle == "follow"), false)
									}),
								)
							}),
						)

						if !m.Detected || m.SupportsHWGrad {
							colChildren = append(colChildren,
								layout.Rigid(layout.Spacer{Height: 12}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return t.toggleRow(gtx, &s.btnMouseHWGrad,
										"Hardware Color Gradient",
										"Onboard spatial gradient strip + music beat shift",
										cfg.MouseHWGradient,
									)
								}),
							)
						}

						colChildren = append(colChildren,
							layout.Rigid(layout.Spacer{Height: 14}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.sectionHeader(gtx, "Mouse Color Gradient", "")
							}),
							layout.Rigid(layout.Spacer{Height: 8}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnMouseSync, "Sync KB Colors", btnSt(mColMode == "sync"), true)
									}),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return t.button(gtx, &s.btnMouseCustom, "Custom Mouse", btnSt(mColMode == "custom"), true)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if mColMode != "custom" {
											return layout.Dimensions{}
										}
										return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return t.button(gtx, &s.btnCopyKBToMouse, "Copy From KB", BtnSecondary, true)
										})
									}),
								)
							}),
						)

						if mColMode == "custom" {
							colChildren = append(colChildren,
								layout.Rigid(layout.Spacer{Height: 10}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											return t.colorSwatch(gtx, &s.btnMousePri, "Low", cfg.MousePrimary, true)
										}),
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											return t.colorSwatch(gtx, &s.btnMouseSec, "Mid", cfg.MouseSecondary, true)
										}),
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											return t.colorSwatch(gtx, &s.btnMouseAcc, "Peak", cfg.MouseAccent, true)
										}),
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											return t.colorSwatch(gtx, &s.btnMouseBg, "BG", cfg.MouseBgHex, true)
										}),
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return t.button(gtx, &s.btnMouseBgOff, "Off", BtnSecondary, true)
										}),
									)
								}),
							)
						}

						if m.PermissionHint != "" {
							colChildren = append(colChildren,
								layout.Rigid(layout.Spacer{Height: 12}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return t.cardColored(gtx, 10, WithAlpha(t.Pal.Amber, 0x1A), WithAlpha(t.Pal.Amber, 0x88), func(gtx layout.Context) layout.Dimensions {
										copyLbl := "Copy Command"
										if time.Now().Before(s.udevCopiedUntil) {
											copyLbl = "Copied!"
										}
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return t.label(gtx, "One-time Linux udev rule needed for non-root HID access:", 11, font.Bold, t.Pal.Amber)
											}),
											layout.Rigid(layout.Spacer{Height: 4}.Layout),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
													layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
														return t.monoLabel(gtx, m.PermissionHint, 10, font.Normal, t.Pal.TextPrimary)
													}),
													layout.Rigid(layout.Spacer{Width: 8}.Layout),
													layout.Rigid(func(gtx layout.Context) layout.Dimensions {
														return t.button(gtx, &s.btnCopyUdev, copyLbl, BtnSecondary, true)
													}),
												)
											}),
										)
									})
								}),
							)
						}

						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, colChildren...)
					}),
				)
			}),
		)
	})
}

// --- VIEW 4: DYNAMICS, AUDIO & SYNC ---

func (s *StudioApp) layoutDynamicsView(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	cfg := snap.Config

	if s.btnIdle.Clicked(gtx) {
		s.patchAsync(map[string]any{"idle_standby": !cfg.IdleStandby})
	}
	if s.btnAura.Clicked(gtx) {
		s.patchAsync(map[string]any{"aura_sync": !cfg.AuraSync})
	}

	syncSub := "Sync motherboard, mousepad & ARGB LED strips"
	if len(snap.Keyboard.SyncDevices) > 0 {
		syncSub = fmt.Sprintf("Syncs %d device(s): %s", len(snap.Keyboard.SyncDevices), strings.Join(snap.Keyboard.SyncDevices, ", "))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.card(gtx, 16, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Intensity & Animation Dynamics", "Real-time DSP parameters")
					}),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d, ch, v := s.slBright.Layout(gtx, t, "Master Intensity / Brightness", cfg.Brightness, 0, 100, "%")
						if ch {
							s.patchSliderDebounced("brightness", math.Round(v))
						}
						return d
					}),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d, ch, v := s.slSpeed.Layout(gtx, t, "Animation & Decay Speed", cfg.Speed, 15, 240, "%")
						if ch {
							s.patchSliderDebounced("speed", math.Round(v))
						}
						return d
					}),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d, ch, v := s.slSens.Layout(gtx, t, "Audio Beat Sensitivity (FFT Gain)", cfg.Sensitivity, 25, 300, "%")
						if ch {
							s.patchSliderDebounced("sensitivity", math.Round(v))
						}
						return d
					}),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d, ch, v := s.slBgDim.Layout(gtx, t, "Dark-Room Key Backdrop", cfg.BgDim, 0, 60, "%")
						if ch {
							s.patchSliderDebounced("bg_dim", math.Round(v))
						}
						return d
					}),
				)
			})
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return t.card(gtx, 16, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.sectionHeader(gtx, "Standby & Peripheral Sync", "")
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.toggleRow(gtx, &s.btnIdle,
							"Silence Standby Glow",
							"Zero USB traffic when desktop audio is silent; glows in Idle Glow color",
							cfg.IdleStandby,
						)
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.toggleRow(gtx, &s.btnAura,
							"Peripheral RGB Sync",
							syncSub,
							cfg.AuraSync,
						)
					}),
				)
			})
		}),
	)
}

// --- VIEW 5: CUSTOM PROFILES ---

func (s *StudioApp) layoutProfilesView(gtx layout.Context, snap Snapshot) layout.Dimensions {
	t := s.theme
	cfg := snap.Config

	saveProfile := func() {
		name := strings.TrimSpace(s.profileEd.Text())
		if name == "" {
			return
		}
		s.profileEd.SetText("")
		go func() { _ = s.client.PresetOp("save", name) }()
	}
	if s.btnSaveProfile.Clicked(gtx) {
		saveProfile()
	}
	for {
		ev, ok := s.profileEd.Update(gtx)
		if !ok {
			break
		}
		if _, isSub := ev.(widget.SubmitEvent); isSub {
			saveProfile()
		}
	}

	if len(s.profileLoadClicks) != len(cfg.Presets) {
		s.profileLoadClicks = make([]widget.Clickable, len(cfg.Presets))
		s.profileDelClicks = make([]widget.Clickable, len(cfg.Presets))
	}
	for i, p := range cfg.Presets {
		if s.profileLoadClicks[i].Clicked(gtx) {
			go func(name string) { _ = s.client.PresetOp("load", name) }(p.Name)
		}
		if s.profileDelClicks[i].Clicked(gtx) {
			go func(name string) { _ = s.client.PresetOp("delete", name) }(p.Name)
		}
	}

	return t.card(gtx, 16, func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		rows = append(rows,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.sectionHeader(gtx, "Saved Studio Profiles", "~/.config/keywave-studio/config.json")
			}),
			layout.Rigid(layout.Spacer{Height: 12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return t.textInput(gtx, &s.profileEd, "Profile name (e.g. Late Night, Studio Focus)...")
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return t.button(gtx, &s.btnSaveProfile, "+ Save Profile", BtnPrimary, false)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
		)

		if len(cfg.Presets) == 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return t.label(gtx, "No saved profiles yet. Save your current lighting, mouse, and dynamics setup above.", 12, font.Normal, t.Pal.TextMuted)
			}))
		} else {
			for i, p := range cfg.Presets {
				idx := i
				pr := p
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return t.cardColored(gtx, 10, t.Pal.BgSurfaceAlt, t.Pal.Border, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											// 3 color dots
											return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
												layout.Rigid(colorDot(HexToNRGBA(pr.Primary))),
												layout.Rigid(layout.Spacer{Width: 3}.Layout),
												layout.Rigid(colorDot(HexToNRGBA(pr.Secondary))),
												layout.Rigid(layout.Spacer{Width: 3}.Layout),
												layout.Rigid(colorDot(HexToNRGBA(pr.Accent))),
											)
										}),
										layout.Rigid(layout.Spacer{Width: 10}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return t.label(gtx, pr.Name, 13, font.Bold, t.Pal.TextPrimary)
												}),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													sub := fmt.Sprintf("Mode: %s · Brightness: %d%% · Speed: %d%%",
														pr.Mode, int(math.Round(pr.Brightness)), int(math.Round(pr.Speed)))
													return t.label(gtx, sub, 10.5, font.Normal, t.Pal.TextMuted)
												}),
											)
										}),
									)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return t.button(gtx, &s.profileLoadClicks[idx], "Load", BtnActive, true)
										}),
										layout.Rigid(layout.Spacer{Width: 6}.Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return t.button(gtx, &s.profileDelClicks[idx], "Delete", BtnDanger, true)
										}),
									)
								}),
							)
						})
					})
				}))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func colorDot(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Dp(10)
		paint.FillShape(gtx.Ops, c, clip.Ellipse(image.Rect(0, 0, sz, sz)).Op(gtx.Ops))
		return layout.Dimensions{Size: image.Pt(sz, sz)}
	}
}

func (s *StudioApp) openAudioSelector(snap Snapshot) {
	opts := []selectorOption{
		{
			ID:       "",
			Label:    "Auto (Follow Active Audio)",
			Sublabel: "Currently capturing: " + snap.Audio.Active,
			Active:   snap.Config.AudioSource == "",
		},
	}
	// List running audio programs first so users can easily follow a specific app's rhythm
	for _, dev := range snap.Audio.Devices {
		if dev.Kind != "app" {
			continue
		}
		id := dev.ID
		if id == "" {
			id = dev.Name
		}
		nm := dev.Name
		if nm == "" {
			nm = id
		}
		sub := "Program · Follow this app's rhythm"
		if dev.Detail != "" && !strings.EqualFold(dev.Detail, nm) {
			sub = "Program · " + dev.Detail
		}
		isSel := snap.Config.AudioSource != "" && (snap.Config.AudioSource == id || strings.EqualFold(snap.Config.AudioSource, nm))
		opts = append(opts, selectorOption{
			ID:       id,
			Label:    nm,
			Sublabel: sub,
			Active:   isSel,
		})
	}
	// Then list system audio output devices
	for _, dev := range snap.Audio.Devices {
		if dev.Kind == "app" {
			continue
		}
		id := dev.ID
		if id == "" {
			id = dev.Name
		}
		nm := dev.Name
		if nm == "" {
			nm = id
		}
		sub := "Audio output monitor"
		if dev.IsDefault {
			sub = "System default output"
		}
		isSel := snap.Config.AudioSource != "" && (snap.Config.AudioSource == id || strings.EqualFold(snap.Config.AudioSource, nm))
		opts = append(opts, selectorOption{
			ID:       id,
			Label:    nm,
			Sublabel: sub,
			Active:   isSel,
		})
	}
	s.selector.Show("Select Program or Audio Output", opts, func(id, label string) {
		name := ""
		if id != "" {
			name = label
		}
		go func() {
			_ = s.client.PatchConfig(map[string]any{
				"audio_source":      id,
				"audio_source_name": name,
			})
			time.Sleep(120 * time.Millisecond)
			_ = s.client.RefreshState()
		}()
	})
}
