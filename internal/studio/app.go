package studio

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

type navSection int

const (
	navLighting navSection = iota
	navPaint
	navMouse
	navDynamics
	navProfiles
)

type modeDef struct {
	ID   string
	Tag  string
	Name string
	Desc string
}

var studioModes = []modeDef{
	{ID: "music", Tag: "FFT", Name: "Music Wave", Desc: "Area Bars, Spectrum Line, or Oscilloscope"},
	{ID: "pulse", Tag: "BASS", Name: "Beat Pulse", Desc: "Radial audio shockwave from center keys"},
	{ID: "ambilight", Tag: "SCRN", Name: "Screen Ambilight", Desc: "Live on-screen colors mapped to key rows"},
	{ID: "aurora", Tag: "WAVE", Name: "Aurora Plasma", Desc: "Fluid multi-octave Borealis color fields"},
	{ID: "ember", Tag: "HEAT", Name: "Campfire Embers", Desc: "Rising thermal embers & golden sparks"},
	{ID: "matrix", Tag: "RAIN", Name: "Cyber Rain", Desc: "Cascading digital droplets & glowing trails"},
	{ID: "telemetry", Tag: "HUD", Name: "Telemetry HUD", Desc: "Live CPU bar, RAM bar & GPU thermal glow"},
	{ID: "gradient", Tag: "FLOW", Name: "Wave Gradient", Desc: "Smooth 3-stop flowing diagonal sweep"},
	{ID: "static", Tag: "GLOW", Name: "Solid Glow", Desc: "Clean uniform illumination in Peak color"},
	{ID: "custom", Tag: "KEYS", Name: "Per-Key Paint", Desc: "Hand-painted keycaps, key capture & games"},
}

type selectorOption struct {
	ID       string
	Label    string
	Sublabel string
	Active   bool
}

type selectorModal struct {
	Open     bool
	Title    string
	Options  []selectorOption
	OnSelect func(id, label string)

	backdrop widget.Clickable
	btnClose widget.Clickable
	list     widget.List
	clicks   []widget.Clickable
}

func (m *selectorModal) Show(title string, opts []selectorOption, onSelect func(id, label string)) {
	m.Open = true
	m.Title = title
	m.Options = opts
	m.OnSelect = onSelect
	m.list.Axis = layout.Vertical
	m.clicks = make([]widget.Clickable, len(opts))
}

// StudioApp holds all interactive state for the pure-Go Gio desktop studio.
type StudioApp struct {
	win    *app.Window
	theme  *Theme
	client *Client

	activeNav navSection
	navClicks [5]widget.Clickable

	// Persistent stage & header
	kbCanvas     *KeyboardCanvas
	btnRescan    widget.Clickable
	btnKBSelect  widget.Clickable
	btnAudioPick widget.Clickable
	btnCycle     widget.Clickable

	// Scroll containers per view
	mainList widget.List

	// Lighting view controls
	modeClicks        [10]widget.Clickable
	palClicks         []widget.Clickable
	btnWaveArea       widget.Clickable
	btnWaveLine       widget.Clickable
	btnWaveOsc        widget.Clickable
	btnWavePulse      widget.Clickable
	btnWaveColPalette widget.Clickable
	btnWaveColCustom  widget.Clickable
	btnWaveLineCol    widget.Clickable
	btnWaveBgCol      widget.Clickable
	btnWaveBgOff      widget.Clickable
	btnColPrimary     widget.Clickable
	btnColSecondary   widget.Clickable
	btnColAccent      widget.Clickable
	btnColResting     widget.Clickable
	btnAudioAuto      widget.Clickable
	btnAudioRefresh   widget.Clickable
	btnAudioModal     widget.Clickable

	// Per-Key Paint controls
	brushHex        string
	recordKeys      bool
	eraseMode       bool
	btnBrushCol     widget.Clickable
	btnRecordKeys   widget.Clickable
	btnEraser       widget.Clickable
	btnCustomBgTgl  widget.Clickable
	btnCustomBgCol  widget.Clickable
	btnCustomBgOff  widget.Clickable
	btnFill         widget.Clickable
	btnClear        widget.Clickable
	btnTplFPS       widget.Clickable
	btnTplBG3       widget.Clickable
	btnTplCoder     widget.Clickable
	gamePresetEd    widget.Editor
	btnSaveGame     widget.Clickable
	gameLoadClicks  []widget.Clickable
	gameDelClicks   []widget.Clickable

	// Mouse RGB controls
	btnMouseToggle   widget.Clickable
	btnMouseSelect   widget.Clickable
	btnMouseSpectrum widget.Clickable
	btnMouseVU       widget.Clickable
	btnMousePulse    widget.Clickable
	btnMouseFollow   widget.Clickable
	btnMouseHWGrad   widget.Clickable
	btnMouseSync     widget.Clickable
	btnMouseCustom   widget.Clickable
	btnCopyKBToMouse widget.Clickable
	btnMousePri      widget.Clickable
	btnMouseSec      widget.Clickable
	btnMouseAcc      widget.Clickable
	btnMouseBg       widget.Clickable
	btnMouseBgOff    widget.Clickable
	btnCopyUdev      widget.Clickable
	udevCopiedUntil  time.Time

	// Dynamics & Sync controls
	slBright StudioSlider
	slSpeed  StudioSlider
	slSens   StudioSlider
	slBgDim  StudioSlider
	btnIdle  widget.Clickable
	btnAura  widget.Clickable

	// Profiles controls
	profileEd         widget.Editor
	btnSaveProfile    widget.Clickable
	profileLoadClicks []widget.Clickable
	profileDelClicks  []widget.Clickable

	// Modals
	colorPicker ColorPickerState
	selector    selectorModal

	// Debounced slider patching
	slideMu    sync.Mutex
	slideTimer *time.Timer
	slidePatch map[string]any

	// Key recording target tag
	keyTag int
}

// OpenNativeWindow launches the pure-Go GPU-accelerated KeyWave Studio desktop window.
func OpenNativeWindow(baseURL string) {
	go func() {
		w := new(app.Window)
		opts := []app.Option{
			app.Title("KeyWave Studio"),
			app.Size(unit.Dp(1200), unit.Dp(800)),
			app.MinSize(unit.Dp(920), unit.Dp(640)),
		}
		if isWaylandTilingWM() {
			// Tiling Wayland compositors (Hyprland, Sway, etc.) manage window frames natively;
			// disabling Gio's fallback CSD prevents top-bar flicker and pointer offset bugs.
			opts = append(opts, app.Decorated(false))
		}
		w.Option(opts...)
		s := newStudioApp(w, baseURL)
		if err := s.run(); err != nil {
			fmt.Fprintf(os.Stderr, "keywave-studio window error: %v\n", err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func isWaylandTilingWM() bool {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		return false
	}
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" || os.Getenv("SWAYSOCK") != "" || os.Getenv("NIRI_SOCKET") != "" {
		return true
	}
	desk := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
	return strings.Contains(desk, "hyprland") || strings.Contains(desk, "sway") || strings.Contains(desk, "river") || strings.Contains(desk, "niri")
}

func newStudioApp(w *app.Window, baseURL string) *StudioApp {
	s := &StudioApp{
		win:        w,
		theme:      NewTheme(),
		kbCanvas:   NewKeyboardCanvas(),
		brushHex:   "#F5A93B",
		slidePatch: map[string]any{},
	}
	s.mainList.Axis = layout.Vertical
	s.client = NewClient(baseURL, func() {
		w.Invalidate()
	})
	return s
}

func (s *StudioApp) run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() { _ = s.client.RefreshState() }()
	s.client.StartStream(ctx)

	var ops op.Ops
	for {
		switch e := s.win.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			s.layoutFrame(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (s *StudioApp) patchAsync(patch map[string]any) {
	go func() {
		_ = s.client.PatchConfig(patch)
	}()
}

func (s *StudioApp) patchSliderDebounced(field string, val float64) {
	s.slideMu.Lock()
	s.slidePatch[field] = val
	if s.slideTimer != nil {
		s.slideTimer.Stop()
	}
	s.slideTimer = time.AfterFunc(30*time.Millisecond, func() {
		s.slideMu.Lock()
		p := s.slidePatch
		s.slidePatch = map[string]any{}
		s.slideMu.Unlock()
		if len(p) > 0 {
			_ = s.client.PatchConfig(p)
		}
	})
	s.slideMu.Unlock()
}

func (s *StudioApp) copyToClipboard(gtx layout.Context, txt string) {
	gtx.Execute(clipboard.WriteCmd{
		Type: "application/text",
		Data: io.NopCloser(strings.NewReader(txt)),
	})
}

func (s *StudioApp) handlePhysicalKeyRecording(gtx layout.Context, snap Snapshot) {
	if !s.recordKeys || s.colorPicker.Open || s.selector.Open {
		return
	}
	if gtx.Focused(&s.gamePresetEd) || gtx.Focused(&s.profileEd) {
		return
	}
	event.Op(gtx.Ops, &s.keyTag)
	for {
		ev, ok := gtx.Event(key.Filter{})
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		leds := ResolveKeyNameToLEDs(ke.Name, snap.Keyboard)
		if len(leds) > 0 {
			s.kbCanvas.FlashLEDs(leds)
			col := s.brushHex
			if s.eraseMode {
				col = "erase"
			}
			go func(ids []int, c string) {
				_ = s.client.Paint(ids, c, false, "")
			}(leds, col)
		}
	}
}

func (s *StudioApp) layoutFrame(gtx layout.Context) layout.Dimensions {
	snap := s.client.Snapshot()

	// Fill window background
	paint.FillShape(gtx.Ops, s.theme.Pal.BgCanvas, clip.Rect{Max: gtx.Constraints.Max}.Op())

	// Capture physical keys if Record Keys mode is active
	s.handlePhysicalKeyRecording(gtx, snap)

	// Main application shell + modal overlays (only stack modals when open)
	layers := []layout.StackChild{
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(gtx.Constraints.Max)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return s.layoutTopBar(gtx, snap)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					// 1dp hairline divider under header
					size := image.Pt(gtx.Constraints.Max.X, 1)
					paint.FillShape(gtx.Ops, s.theme.Pal.Border, clip.Rect{Max: size}.Op())
					return layout.Dimensions{Size: size}
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return s.layoutNavRail(gtx, snap)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							size := image.Pt(1, gtx.Constraints.Max.Y)
							paint.FillShape(gtx.Ops, s.theme.Pal.Border, clip.Rect{Max: size}.Op())
							return layout.Dimensions{Size: size}
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return s.layoutMainWorkspace(gtx, snap)
						}),
					)
				}),
			)
		}),
	}
	if s.selector.Open {
		layers = append(layers, layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return s.layoutSelectorModal(gtx)
		}))
	}
	if s.colorPicker.Open {
		layers = append(layers, layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return s.colorPicker.Layout(gtx, s.theme)
		}))
	}
	return layout.Stack{}.Layout(gtx, layers...)
}

func (s *StudioApp) layoutSelectorModal(gtx layout.Context) layout.Dimensions {
	m := &s.selector
	if !m.Open {
		return layout.Dimensions{}
	}
	if m.btnClose.Clicked(gtx) || m.backdrop.Clicked(gtx) {
		m.Open = false
		return layout.Dimensions{}
	}
	for i := range m.Options {
		if i < len(m.clicks) && m.clicks[i].Clicked(gtx) {
			opt := m.Options[i]
			m.Open = false
			if m.OnSelect != nil {
				m.OnSelect(opt.ID, opt.Label)
			}
			return layout.Dimensions{}
		}
	}

	t := s.theme
	return layout.Stack{Alignment: layout.Center}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return m.backdrop.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				paint.FillShape(gtx.Ops, color.NRGBA{R: 0x05, G: 0x07, B: 0x0D, A: 0xC8}, clip.Rect{Max: gtx.Constraints.Max}.Op())
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(40), gtx.Dp(440))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y-gtx.Dp(80), gtx.Dp(420))
			return t.cardColored(gtx, 16, t.Pal.BgSurface, t.Pal.BorderBright, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.label(gtx, m.Title, 14, font.Bold, t.Pal.TextPrimary)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return t.button(gtx, &m.btnClose, "Close", BtnSecondary, true)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return m.list.Layout(gtx, len(m.Options), func(gtx layout.Context, i int) layout.Dimensions {
							opt := m.Options[i]
							return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								bg := t.Pal.BgSurfaceAlt
								border := t.Pal.Border
								if opt.Active {
									bg = t.Pal.AccentSoft
									border = t.Pal.Cyan
								} else if m.clicks[i].Hovered() {
									bg = t.Pal.BgElevated
									border = t.Pal.BorderBright
								}
								return m.clicks[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									macro := op.Record(gtx.Ops)
									dims := layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return t.label(gtx, opt.Label, 12.5, font.Medium, t.Pal.TextPrimary)
											}),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												if opt.Sublabel == "" {
													return layout.Dimensions{}
												}
												return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
													return t.label(gtx, opt.Sublabel, 10.5, font.Normal, t.Pal.TextMuted)
												})
											}),
										)
									})
									call := macro.Stop()
									fillRoundedBox(gtx, dims.Size, 8, bg, border)
									call.Add(gtx.Ops)
									return dims
								})
							})
						})
					}),
				)
			})
		}),
	)
}
