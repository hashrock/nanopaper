package main

import (
	"math"
	"nanopaper/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The settings of a finger's lines (finger.go), with paper to try them on.
// What was tried is kept as the finger went, and is drawn anew as they
// change.

type fingerPad struct {
	// feel are the settings, in percent.
	in, out, vary, steady *ui.Signal[float64]

	el    ui.Element
	tried []fingerTry
	// trying: the last of them is being drawn.
	trying bool
	hasInk *ui.Signal[bool]
}

type fingerTry struct {
	at []fingerAt
	up float64 // when the finger lifted, 0 while it is down
}

func newFingerPad() fingerPad {
	f := feelStandard
	return fingerPad{in: ui.NewSignal(f.In), out: ui.NewSignal(f.Out), vary: ui.NewSignal(f.Vary), steady: ui.NewSignal(f.Steady), hasInk: ui.NewSignal(false)}
}

// feelNow is the feel a finger draws with.
func (a *app) feelNow() fingerFeel {
	p := &a.fingerPad
	return fingerFeel{In: p.in.Peek(), Out: p.out.Peek(), Vary: p.vary.Peek(), Steady: p.steady.Peek()}
}

func (a *app) setFeel(f fingerFeel) {
	p := &a.fingerPad
	p.in.Set(f.In)
	p.out.Set(f.Out)
	p.vary.Set(f.Vary)
	p.steady.Set(f.Steady)
	a.repaintFingerPad()
}

func (a *app) repaintFingerPad() {
	if a.fingerPad.el.Valid() {
		a.fingerPad.el.Repaint()
	}
}

func (a *app) clearFingerPad() {
	p := &a.fingerPad
	p.tried, p.trying = nil, false
	p.hasInk.Set(false)
	a.repaintFingerPad()
}

// fingerSettings is the settings' tab of a finger's lines.
func (a *app) fingerSettings() {
	p := &a.fingerPad
	save := func() {
		if a.dataDir != "" {
			saveSettings(a.dataDir, a.settingsNow())
		}
	}
	ui.Column().Style(s.Gap(14)).Children(func() {
		ui.Box().Style(s.Position(s.Relative)).Children(func() {
			p.el = ui.Box().Style(s.Width(s.Fill), s.Height(190), s.Radius(10), s.Background(paperColor),
				s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.1)), s.Cursor(s.CursorCrosshair)).
				Label(locales.TryFinger()).Draw(a.paintFingerPad).OnPointer(a.fingerPadPointer).
				DragAxis() // a line drawn on it scrolls nothing
			ui.Text(locales.TryFinger()).Hidden(func() bool { return p.hasInk.Get() }).
				Style(s.Position(s.Absolute), s.Left(12), s.Top(8), s.FontSize(12), s.TextColor(inkSoft)).PassThrough(true)
			iconButton(iconTrash, locales.ClearPad()).Style(s.Position(s.Absolute), s.Right(2), s.Bottom(2)).
				Hidden(func() bool { return !p.hasInk.Get() }).OnClick(a.clearFingerPad)
		})
		for _, r := range []struct {
			value *ui.Signal[float64]
			name  string
			most  float64
		}{
			{p.in, locales.TaperIn(), feelMost}, {p.out, locales.TaperOut(), feelMost}, {p.vary, locales.SpeedVary(), feelMost},
			{p.steady, locales.Steady(), steadyMost},
		} {
			a.percentSlider(r.value, r.name, r.name, 116, 0, r.most, a.repaintFingerPad, save).
				Style(s.Width(s.Fill))
		}
		ui.Row().Children(func() {
			ui.Button(locales.BackToStandard()).
				Disabled(func() bool {
					return fingerFeel{p.in.Get(), p.out.Get(), p.vary.Get(), p.steady.Get()} == feelStandard
				}).
				OnClick(func() { a.setFeel(feelStandard); save() })
		})
	})
}

// fingerPadPointer draws on the pad, whatever it is with, as a finger does.
func (a *app) fingerPadPointer(ev ui.PointerEvent) {
	p := &a.fingerPad
	t := ev.Time / 1000
	if t <= 0 {
		t = a.now()
	}
	at := fingerAt{Point: ui.Point{X: ev.X, Y: ev.Y}, t: t}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if len(p.tried) >= padMost {
			p.tried = p.tried[1:]
		}
		p.trying = true
		p.tried = append(p.tried, fingerTry{at: []fingerAt{at}})
		p.hasInk.Set(true)
	case ui.PointerMove:
		if !p.trying || a.letGoAway(ev) {
			return
		}
		tr := &p.tried[len(p.tried)-1]
		tr.at = append(tr.at, at)
	case ui.PointerRelease, ui.PointerCancel:
		if !p.trying {
			return
		}
		p.trying = false
		tr := &p.tried[len(p.tried)-1]
		tr.up = tr.at[len(tr.at)-1].t
		if ev.Kind == ui.PointerRelease {
			tr.up = max(tr.up, t)
		}
	}
	a.repaintFingerPad()
}

// padMost is how many strokes the pad keeps.
const padMost = 40

// paintFingerPad paints what was tried with the pen or the pencil chosen;
// before that, faintly, a wave, a shaky line and a few flicks.
func (a *app) paintFingerPad(p *ui.Painter, r ui.Rect) {
	tried, faint := a.fingerPad.tried, false
	if len(tried) == 0 {
		tried, faint = fingerSample(r.W, r.H), true
	}
	feel := a.feelNow()
	t := target{zoom: 1, ox: r.X, oy: r.Y, unitPx: p.Scale(), clip: Rect{r.X, r.Y, r.X + r.W, r.Y + r.H}}
	var b batch
	p.Clip(r, 10, func() {
		for _, tr := range tried {
			st := a.newStroke()
			st.Fade = 0
			if faint {
				st.Size = 4
				st.Color = [3]float32{0.6, 0.6, 0.62}
			}
			feel.trace(st, tr.at, tr.up)
			st.build()
			b.addStroke(st, t)
		}
		b.flush(p, t)
	})
}

// fingerSample is what the pad shows with nothing tried: a wave, a line of a
// hand that shakes, and flicks, on a pad of w × h.
func fingerSample(w, h float32) []fingerTry {
	const hz = 120
	draw := func(secs float64, at func(u float64) (x, y float64)) fingerTry {
		var tr fingerTry
		n := int(secs * hz)
		for i := 0; i <= n; i++ {
			u := float64(i) / float64(n)
			x, y := at(u)
			tr.at = append(tr.at, fingerAt{Point: ui.Point{X: float32(x), Y: float32(y)}, t: 1 + u*secs})
		}
		tr.up = 1 + secs
		return tr
	}
	fw, fh := float64(w), float64(h)
	out := []fingerTry{draw(1.3, func(u float64) (float64, float64) {
		// Slower at the turns of the wave, as a hand is.
		v := u - math.Sin(u*8*math.Pi)/(16*math.Pi)
		return 24 + (fw*0.62-24)*v, fh*0.45 - fh*0.2*math.Sin(v*4*math.Pi)
	}), draw(1.6, func(u float64) (float64, float64) {
		t := u * 1.6 * 2 * math.Pi
		return 24 + (fw*0.62-24)*u, fh*0.83 + 1.6*math.Sin(t*5) + 1.1*math.Sin(t*8.3+1)
	})}
	apart := min(16, (fw*0.3-42)/4) // closer on an iPhone's narrow pad
	for i := range 5 {
		x := fw*0.7 + float64(i)*apart
		out = append(out, draw(0.17, func(u float64) (float64, float64) {
			return x + 26*u, fh*0.8 - fh*0.5*u - 5*math.Sin(u*math.Pi)
		}))
	}
	return out
}
