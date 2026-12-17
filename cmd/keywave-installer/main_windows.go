//go:build windows

package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"os"
	"sync"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type setupUI struct {
	win *app.Window
	mat *material.Theme

	existingOpenRGB string
	optOpenRGB      bool
	optAutostart    bool
	optDesktop      bool
	optLaunch       bool

	chkOpenRGB   widget.Clickable
	chkAutostart widget.Clickable
	chkDesktop   widget.Clickable
	chkLaunch    widget.Clickable
	btnInstall   widget.Clickable
	btnClose     widget.Clickable
	logList      widget.List

	mu       sync.Mutex
	running  bool
	done     bool
	errMsg   string
	progress float32
	logs     []string
}

func main() {
	uninstallFlag := flag.Bool("uninstall", false, "Uninstall KeyWave Studio")
	silentFlag := flag.Bool("silent", false, "Run unattended installation")
	flag.Parse()

	if *uninstallFlag {
		_ = UninstallAll(func(string) {})
		return
	}

	if *silentFlag {
		opts := InstallOptions{
			InstallOpenRGB:  true,
			EnableAutostart: true,
			DesktopShortcut: true,
			LaunchAfter:     true,
		}
		if err := InstallAll(opts, func(string) {}, func(float32) {}); err != nil {
			fmt.Fprintf(os.Stderr, "install error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("KeyWave Studio Setup"),
			app.Size(unit.Dp(560), unit.Dp(520)),
			app.MinSize(unit.Dp(500), unit.Dp(460)),
		)
		ui := newSetupUI(w)
		_ = ui.run()
		os.Exit(0)
	}()
	app.Main()
}

func newSetupUI(w *app.Window) *setupUI {
	mat := material.NewTheme()
	mat.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	ui := &setupUI{
		win:             w,
		mat:             mat,
		existingOpenRGB: FindOpenRGB(),
		optOpenRGB:      true,
		optAutostart:    true,
		optDesktop:      true,
		optLaunch:       true,
	}
	ui.logList.Axis = layout.Vertical
	ui.logList.ScrollToEnd = true
	return ui
}

func (u *setupUI) addLog(line string) {
	u.mu.Lock()
	u.logs = append(u.logs, line)
	u.mu.Unlock()
	u.win.Invalidate()
}

func (u *setupUI) setProgress(p float32) {
	u.mu.Lock()
	u.progress = p
	u.mu.Unlock()
	u.win.Invalidate()
}

func (u *setupUI) startInstall() {
	u.mu.Lock()
	if u.running {
		u.mu.Unlock()
		return
	}
	u.running = true
	u.done = false
	u.errMsg = ""
	u.progress = 0.04
	u.logs = []string{"Starting KeyWave Studio installation..."}
	opts := InstallOptions{
		InstallOpenRGB:  u.optOpenRGB,
		EnableAutostart: u.optAutostart,
		DesktopShortcut: u.optDesktop,
		LaunchAfter:     u.optLaunch,
	}
	u.mu.Unlock()
	u.win.Invalidate()

	go func() {
		err := InstallAll(opts, u.addLog, u.setProgress)
		u.mu.Lock()
		u.running = false
		u.done = true
		if err != nil {
			u.errMsg = err.Error()
			u.logs = append(u.logs, "ERROR: "+err.Error())
		}
		u.mu.Unlock()
		u.win.Invalidate()
	}()
}

func (u *setupUI) run() error {
	var ops op.Ops
	for {
		switch e := u.win.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			u.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (u *setupUI) layout(gtx layout.Context) layout.Dimensions {
	bg := color.NRGBA{R: 0x0B, G: 0x0D, B: 0x14, A: 0xFF}
	surface := color.NRGBA{R: 0x14, G: 0x19, B: 0x26, A: 0xFF}
	border := color.NRGBA{R: 0x24, G: 0x2B, B: 0x40, A: 0xFF}
	accent := color.NRGBA{R: 0x7C, G: 0x3A, B: 0xED, A: 0xFF}
	cyan := color.NRGBA{R: 0x38, G: 0xBD, B: 0xF8, A: 0xFF}
	green := color.NRGBA{R: 0x10, G: 0xB9, B: 0x81, A: 0xFF}
	rose := color.NRGBA{R: 0xF4, G: 0x3F, B: 0x5E, A: 0xFF}
	txtPri := color.NRGBA{R: 0xF1, G: 0xF5, B: 0xF9, A: 0xFF}
	txtSec := color.NRGBA{R: 0x94, G: 0xA3, B: 0xB8, A: 0xFF}

	paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())

	u.mu.Lock()
	running := u.running
	done := u.done
	errMsg := u.errMsg
	prog := u.progress
	logs := append([]string(nil), u.logs...)
	u.mu.Unlock()

	if !running && !done {
		if u.chkOpenRGB.Clicked(gtx) {
			u.optOpenRGB = !u.optOpenRGB
		}
		if u.chkAutostart.Clicked(gtx) {
			u.optAutostart = !u.optAutostart
		}
		if u.chkDesktop.Clicked(gtx) {
			u.optDesktop = !u.optDesktop
		}
		if u.chkLaunch.Clicked(gtx) {
			u.optLaunch = !u.optLaunch
		}
		if u.btnInstall.Clicked(gtx) {
			u.startInstall()
		}
	}
	if u.btnClose.Clicked(gtx) {
		os.Exit(0)
	}

	lbl := func(gtx layout.Context, s string, sp unit.Sp, w font.Weight, c color.NRGBA) layout.Dimensions {
		l := material.Label(u.mat, sp, s)
		l.Color = c
		l.Font.Weight = w
		return l.Layout(gtx)
	}

	drawBox := func(gtx layout.Context, sz image.Point, rad int, fill, stroke color.NRGBA) {
		rr := clip.UniformRRect(image.Rectangle{Max: sz}, rad)
		if fill.A > 0 {
			paint.FillShape(gtx.Ops, fill, rr.Op(gtx.Ops))
		}
		if stroke.A > 0 {
			paint.FillShape(gtx.Ops, stroke, clip.Stroke{Path: rr.Path(gtx.Ops), Width: 1}.Op())
		}
	}

	checkRow := func(gtx layout.Context, clk *widget.Clickable, title, sub string, checked bool) layout.Dimensions {
		return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(18)
						fill := color.NRGBA{R: 0x0D, G: 0x10, B: 0x19, A: 0xFF}
						brd := border
						if checked {
							fill = accent
							brd = cyan
						}
						drawBox(gtx, image.Pt(sz, sz), 5, fill, brd)
						if checked {
							cGtx := gtx
							cGtx.Constraints = layout.Exact(image.Pt(sz, sz))
							layout.Center.Layout(cGtx, func(gtx layout.Context) layout.Dimensions {
								return lbl(gtx, "✓", 11, font.Bold, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
							})
						}
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return lbl(gtx, title, 12.5, font.Medium, txtPri)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return lbl(gtx, sub, 10.5, font.Normal, txtSec)
							}),
						)
					}),
				)
			})
		})
	}

	return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// Header
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(40)
						stack := clip.UniformRRect(image.Rectangle{Max: image.Pt(sz, sz)}, gtx.Dp(10)).Push(gtx.Ops)
						paint.LinearGradientOp{
							Stop1:  f32.Pt(0, 0),
							Color1: accent,
							Stop2:  f32.Pt(float32(sz), float32(sz)),
							Color2: cyan,
						}.Add(gtx.Ops)
						paint.PaintOp{}.Add(gtx.Ops)
						stack.Pop()
						cGtx := gtx
						cGtx.Constraints = layout.Exact(image.Pt(sz, sz))
						layout.Center.Layout(cGtx, func(gtx layout.Context) layout.Dimensions {
							return lbl(gtx, "KW", 14, font.Bold, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
						})
						return layout.Dimensions{Size: image.Pt(sz, sz)}
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return lbl(gtx, "KeyWave Studio Setup", 17, font.Bold, txtPri)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return lbl(gtx, "Pure-Go RGB Studio & OpenRGB SDK Server Installer", 11.5, font.Normal, txtSec)
							}),
						)
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),

			// Options card
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				orgbSub := "Downloads & installs official OpenRGB 64-bit Server (winget / ZIP)"
				if u.existingOpenRGB != "" {
					orgbSub = "Already installed at " + u.existingOpenRGB
				}
				macro := op.Record(gtx.Ops)
				dims := layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return checkRow(gtx, &u.chkOpenRGB, "Install OpenRGB SDK Server", orgbSub, u.optOpenRGB)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return checkRow(gtx, &u.chkAutostart, "Start on Windows Login", "Runs OpenRGB Server & KeyWave Daemon silently in background", u.optAutostart)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return checkRow(gtx, &u.chkDesktop, "Create Desktop Shortcut", "Adds KeyWave Studio to Desktop & Start Menu", u.optDesktop)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return checkRow(gtx, &u.chkLaunch, "Launch KeyWave Studio when finished", "Starts OpenRGB Server and opens the Studio window", u.optLaunch)
						}),
					)
				})
				call := macro.Stop()
				drawBox(gtx, dims.Size, gtx.Dp(10), surface, border)
				call.Add(gtx.Ops)
				return dims
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),

			// Progress bar
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := gtx.Constraints.Max.X
				h := gtx.Dp(8)
				drawBox(gtx, image.Pt(w, h), 4, surface, border)
				fw := int(float32(w) * prog)
				if fw > 0 {
					st := clip.UniformRRect(image.Rect(0, 0, fw, h), 4).Push(gtx.Ops)
					c2 := cyan
					if errMsg != "" {
						c2 = rose
					} else if done {
						c2 = green
					}
					paint.LinearGradientOp{
						Stop1:  f32.Pt(0, 0),
						Color1: accent,
						Stop2:  f32.Pt(float32(max(1, fw)), 0),
						Color2: c2,
					}.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					st.Pop()
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),

			// Log output box
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				macro := op.Record(gtx.Ops)
				dims := layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if len(logs) == 0 {
						return lbl(gtx, "Install folder: "+keywaveInstallDir(), 11, font.Normal, txtSec)
					}
					return u.logList.Layout(gtx, len(logs), func(gtx layout.Context, i int) layout.Dimensions {
						col := txtSec
						if i == len(logs)-1 {
							col = txtPri
						}
						return layout.Inset{Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := material.Label(u.mat, 10.5, logs[i])
							l.Color = col
							l.Font.Typeface = "Go Mono"
							return l.Layout(gtx)
						})
					})
				})
				call := macro.Stop()
				drawBox(gtx, gtx.Constraints.Max, gtx.Dp(8), color.NRGBA{R: 0x09, G: 0x0B, B: 0x12, A: 0xFF}, border)
				call.Add(gtx.Ops)
				return dims
			}),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),

			// Bottom action bar
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						status := "Ready to install"
						col := txtSec
						if running {
							status = "Installing..."
							col = cyan
						} else if errMsg != "" {
							status = "Installation failed"
							col = rose
						} else if done {
							status = "Installed successfully!"
							col = green
						}
						return lbl(gtx, status, 12, font.Bold, col)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if done {
							return u.btnClose.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								m := op.Record(gtx.Ops)
								d := layout.Inset{Top: 9, Bottom: 9, Left: 22, Right: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return lbl(gtx, "Finish", 12.5, font.Bold, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
								})
								c := m.Stop()
								drawBox(gtx, d.Size, 8, green, cyan)
								c.Add(gtx.Ops)
								return d
							})
						}
						btnText := "Install Now"
						btnBg := accent
						if running {
							btnText = "Installing..."
							btnBg = surface
						}
						return u.btnInstall.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							m := op.Record(gtx.Ops)
							d := layout.Inset{Top: 9, Bottom: 9, Left: 22, Right: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return lbl(gtx, btnText, 12.5, font.Bold, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
							})
							c := m.Stop()
							drawBox(gtx, d.Size, 8, btnBg, cyan)
							c.Add(gtx.Ops)
							return d
						})
					}),
				)
			}),
		)
	})
}
