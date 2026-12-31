package main

import (
	"fmt"
	"math"
	"nanopaper/locales"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The mixer makes any color: a square of its saturation, across, and its
// brightness, up, a slider of its hue, and its code. (MyGo's ColorPicker has
// an opacity and swatches too, which the popover has already.)

// hsv is a color's hue, of 360, and its saturation and brightness, of 1.
type hsv struct{ H, S, V float64 }

func hsvOf(c [3]uint8) hsv {
	r, g, b := float64(c[0])/255, float64(c[1])/255, float64(c[2])/255
	hi, lo := max(r, g, b), min(r, g, b)
	x, d := hsv{V: hi}, hi-lo
	if d == 0 {
		return x
	}
	x.S = d / hi
	switch hi {
	case r:
		x.H = 60 * (g - b) / d
	case g:
		x.H = 60 * ((b-r)/d + 2)
	default:
		x.H = 60 * ((r-g)/d + 4)
	}
	if x.H < 0 {
		x.H += 360
	}
	return x
}

func (x hsv) rgb() [3]uint8 {
	at := func(n float64) uint8 {
		k := math.Mod(n+x.H/60, 6)
		return uint8(math.Round(255 * (x.V - x.V*x.S*max(0, min(k, 4-k, 1)))))
	}
	return [3]uint8{at(5), at(3), at(1)}
}

// codeOf is the color c in hex, and parseCode back: six digits, with a # or
// not.
func codeOf(c [3]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

func parseCode(t string) (c [3]uint8, ok bool) {
	t = strings.TrimPrefix(strings.TrimSpace(t), "#")
	v, err := strconv.ParseUint(t, 16, 32)
	if len(t) != 6 || err != nil {
		return c, false
	}
	return [3]uint8{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

const (
	squareHeight = 120
	hueHeight    = 28
	mixKnob      = 18
)

// mixer shows the color drawn with, and draws with what is made of it.
func (a *app) mixer() {
	// x is kept beside the color, which has no hue where it is gray.
	x := ui.NewSignal(hsvOf(a.colorShownNow()))
	set := func(v hsv) {
		v.H, v.S, v.V = max(0, min(v.H, 360)), max(0, min(v.S, 1)), max(0, min(v.V, 1))
		x.Set(v)
		a.showOwn(v.rgb())
	}
	ui.Watch(a.colorShown, func(c, _ [3]uint8) {
		if c != x.Peek().rgb() {
			x.Set(hsvOf(c)) // chosen elsewhere
		}
	})
	// drag has el take what goes down on it, at its width and height of 1.
	drag := func(el *ui.Element, to func(fx, fy float64)) func(ui.PointerEvent) {
		held := false
		return func(ev ui.PointerEvent) {
			b := el.Bounds()
			switch {
			case ev.Kind == ui.PointerPress && ev.Button == 0:
				held = true
			case !held || b.W <= 0 || b.H <= 0:
				return
			}
			if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove {
				to(float64(ev.X/b.W), float64(ev.Y/b.H))
				return
			}
			held = false
			a.colorPicked()
		}
	}
	// keys has the arrows move it.
	keys := func(by func(v *hsv, dx, dy float64)) func(ui.KeyEvent) bool {
		return func(ev ui.KeyEvent) bool {
			d := map[ui.Key][2]float64{ui.KeyLeft: {-1, 0}, ui.KeyRight: {1, 0}, ui.KeyUp: {0, 1}, ui.KeyDown: {0, -1}}[ev.Key]
			if ev.Mods != 0 || d == [2]float64{} {
				return false
			}
			v := x.Peek()
			by(&v, d[0], d[1])
			set(v)
			a.colorPicked()
			return true
		}
	}
	knob := func(p *ui.Painter, cx, cy float32, c [3]uint8) {
		k := ui.Rect{X: cx - mixKnob/2, Y: cy - mixKnob/2, W: mixKnob, H: mixKnob}
		p.Shadow(k, mixKnob/2, 0, 1, 3, 0, s.RGBA(0, 0, 0, 0.35))
		p.Fill(k, s.RGB(255, 255, 255), mixKnob/2)
		p.Fill(ui.Rect{X: k.X + 2.5, Y: k.Y + 2.5, W: k.W - 5, H: k.H - 5}, opaque(c), mixKnob/2)
	}

	ui.Column().Style(s.Gap(8)).Children(func() {
		var square, hue ui.Element
		square = ui.Box().Style(s.Width(s.Fill), s.Height(squareHeight), s.Radius(8), s.Cursor(s.CursorCrosshair)).
			Focusable().Role(ui.RoleSlider).Label(locales.ColorShade()).DragAxis(s.Horizontal, s.Vertical).
			Value(func() string {
				v := x.Get()
				return locales.ColorShadeValue(int(math.Round(v.S*100)), int(math.Round(v.V*100)))
			}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				v := x.Peek()
				full := hsv{v.H, 1, 1}.rgb()
				p.FillGradient(r, ui.LinearGradient{From: s.RGB(255, 255, 255), To: opaque(full), Angle: 90}, 8)
				p.FillGradient(r, ui.LinearGradient{From: s.RGBA(0, 0, 0, 0), To: s.RGB(0, 0, 0), Angle: 180}, 8)
				knob(p, r.X+r.W*float32(v.S), r.Y+r.H*float32(1-v.V), v.rgb())
			}).
			OnPointer(drag(&square, func(fx, fy float64) { set(hsv{x.Peek().H, fx, 1 - fy}) })).
			OnKey(keys(func(v *hsv, dx, dy float64) { v.S += dx / 100; v.V += dy / 100 }))
		hue = ui.Box().Style(s.Width(s.Fill), s.Height(hueHeight)).
			Focusable().Role(ui.RoleSlider).Label(locales.ColorHue()).DragAxis(s.Horizontal).
			Range(0, 360, func() float64 { return math.Round(x.Get().H) }).
			Draw(func(p *ui.Painter, r ui.Rect) {
				bar := ui.Rect{X: r.X, Y: r.Y + r.H/2 - 6, W: r.W, H: 12}
				p.Clip(bar, 6, func() {
					w := bar.W / 6
					for i := range 6 {
						p.FillGradient(ui.Rect{X: bar.X + w*float32(i), Y: bar.Y, W: w + 0.5, H: bar.H}, ui.LinearGradient{
							From: opaque(hsv{float64(i) * 60, 1, 1}.rgb()), To: opaque(hsv{float64(i+1) * 60, 1, 1}.rgb()), Angle: 90}, 0)
					}
				})
				h := x.Peek().H
				knob(p, r.X+r.W*float32(h/360), r.Y+r.H/2, hsv{h, 1, 1}.rgb())
			}).
			OnPointer(drag(&hue, func(fx, _ float64) { v := x.Peek(); v.H = fx * 360; set(v) })).
			OnKey(keys(func(v *hsv, dx, dy float64) { v.H += 3 * (dx + dy) }))
		ui.Effect(func() {
			x.Get()
			square.Repaint()
			hue.Repaint()
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(locales.ColorCode()).Style(s.TextColor(inkSoft), s.FontSize(13))
			code := ui.NewSignal(codeOf(a.colorShownNow()))
			ui.Watch(a.colorShown, func(c, _ [3]uint8) {
				if t, ok := parseCode(code.Peek()); !ok || t != c {
					code.Set(codeOf(c)) // not as it was typed
				}
			})
			ui.Watch(code.Get, func(t, _ string) {
				if c, ok := parseCode(t); ok && c != a.colorShownNow() {
					a.pickOwn(c)
				}
			})
			ui.TextInput(code).Label(locales.ColorCode()).Style(s.Grow(1), s.Height(32), s.FontSize(13), tnum).
				OnFocus(func(in bool) {
					if !in {
						code.Set(codeOf(a.colorShownNow()))
					}
				})
		})
	})
}

// colorShownNow is colorShown, once.
func (a *app) colorShownNow() [3]uint8 { return ui.Untrack(a.colorShown) }
