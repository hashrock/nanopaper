package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// fingerStroke draws with a finger on a, from (100, 300) to the right: at
// speed(t) DIPs a second for secs, sampled hz times a second, then held
// still for hold before it lifts. It returns the stroke.
func fingerStroke(a *app, hz, secs, hold float64, speed func(t float64) float64) *Stroke {
	b := a.canvas.Bounds()
	ev := func(k ui.PointerEventKind, x, t float64) {
		a.pointer(ui.PointerEvent{Kind: k, X: float32(x) - b.X, Y: 300 - b.Y, Pointer: ui.PointerTouch, Time: 1000 * (50 + t)})
	}
	x, t := 100.0, 0.0
	ev(ui.PointerPress, x, t)
	const dt = 1.0 / 960
	for i := 1; float64(i)*dt <= secs; i++ {
		t = float64(i) * dt
		x += speed(t) * dt
		if i%int(960/hz) == 0 {
			ev(ui.PointerMove, x, t)
		}
	}
	ev(ui.PointerRelease, x, t+hold)
	return a.doc.Strokes[len(a.doc.Strokes)-1]
}

func steadySpeed(v float64) func(float64) float64 { return func(float64) float64 { return v } }

// pressAt is the pressure of st at x.
func pressAt(st *Stroke, x float32) float32 {
	for i := 1; i < len(st.Pts); i++ {
		if p, q := st.Pts[i-1], st.Pts[i]; q.X >= x {
			return p.Pressure + (q.Pressure-p.Pressure)*(x-p.X)/(q.X-p.X)
		}
	}
	return st.Pts[len(st.Pts)-1].Pressure
}

func fingerApp() *app {
	a := newApp()
	a.touchscreen = true
	ui.NewTester(a.layout, 1200, 600).Frame()
	return a
}

// TestFingerSpeed: a slow line is heavier than a fast one, and either is as
// heavy however often the screen samples.
func TestFingerSpeed(t *testing.T) {
	a := fingerApp()
	mid := func(hz, v float64) float32 {
		return pressAt(fingerStroke(a, hz, 600/v, 0, steadySpeed(v)), 400)
	}
	slow, fast := mid(120, 150), mid(120, 1500)
	t.Logf("slow %.2f, fast %.2f", slow, fast)
	if slow < fast+0.2 {
		t.Errorf("slow %.2f, fast %.2f", slow, fast)
	}
	for _, v := range []float64{150, 600, 1500} {
		p60, p120, p240 := mid(60, v), mid(120, v), mid(240, v)
		if d := max(p60, p120, p240) - min(p60, p120, p240); d > 0.04 {
			t.Errorf("at %v DIP/s: %.2f at 60 Hz, %.2f at 120, %.2f at 240", v, p60, p120, p240)
		}
	}
}

// TestFingerTaper: a flick is thin at both ends; one that stops before the
// finger lifts is not at its end; a tap is a dot as before.
func TestFingerTaper(t *testing.T) {
	a := fingerApp()
	flick := fingerStroke(a, 120, 0.4, 0, steadySpeed(900))
	mid := pressAt(flick, 280)
	first, last := flick.Pts[0].Pressure, flick.Pts[len(flick.Pts)-1].Pressure
	if first > mid/4 || last > mid/4 {
		t.Errorf("a flick is %.2f, %.2f, %.2f along", first, mid, last)
	}
	for i := 1; i < len(flick.Pts); i++ {
		if d := math.Abs(float64(flick.Pts[i].Pressure - flick.Pts[i-1].Pressure)); d > 0.2 {
			t.Errorf("the pressure jumps by %.2f at sample %d", d, i)
		}
	}
	stopped := fingerStroke(a, 120, 0.4, 0.3, steadySpeed(900))
	if p := stopped.Pts[len(stopped.Pts)-1].Pressure; p < mid*0.8 {
		t.Errorf("stopped before lifting it ends at %.2f, %.2f before", p, mid)
	}
	for _, secs := range []float64{0, 0.1} { // still, and trembling
		tap := fingerStroke(a, 120, secs, 0.05, steadySpeed(5))
		for _, p := range tap.Pts {
			if p.Pressure != steadyPress {
				t.Errorf("a tap has pressure %.2f", p.Pressure)
			}
		}
	}
}

// TestFingerEven: off in the settings, which are saved, a finger's lines
// are even as before; and a mouse's always are.
func TestFingerEven(t *testing.T) {
	even := func(st *Stroke) bool {
		for _, p := range st.Pts {
			if p.Pressure != steadyPress {
				return false
			}
		}
		return true
	}
	a := newApp()
	a.touchscreen = true
	a.dataDir = t.TempDir()
	tt := ui.NewTester(a.layout, 1200, 900)
	tt.Frame()
	if even(fingerStroke(a, 120, 0.4, 0, steadySpeed(900))) {
		t.Error("even with no settings")
	}
	a.begin(ui.Point{X: 100, Y: 100}, 0.5)
	a.move(ui.Point{X: 200, Y: 100}, 0.5)
	a.end(ui.Point{X: 300, Y: 100}, false)
	if !even(a.doc.Strokes[len(a.doc.Strokes)-1]) {
		t.Error("the mouse's stroke after a finger's is not even")
	}
	a.settingsOpen.Set(true)
	tt.Frame()
	tt.Click(locales.FingerVary())
	tt.Frame()
	a.settingsOpen.Set(false)
	tt.Frame()
	if !even(fingerStroke(a, 120, 0.4, 0, steadySpeed(900))) {
		t.Error("not even with it off")
	}
	b := newApp()
	b.applySettings(loadSettings(a.dataDir))
	if b.fingerVary.Peek() {
		t.Error("off is not saved")
	}
}
