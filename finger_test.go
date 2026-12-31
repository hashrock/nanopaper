package main

import (
	"math"
	"os"
	"path/filepath"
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

// TestFingerEven: all at 0 in the settings, a finger's lines are even as
// the mouse's are, after a finger's too; the settings are kept.
func TestFingerEven(t *testing.T) {
	even := func(st *Stroke) bool {
		for _, p := range st.Pts {
			if p.Pressure != steadyPress {
				return false
			}
		}
		return true
	}
	a := fingerApp()
	a.dataDir = t.TempDir()
	if even(fingerStroke(a, 120, 0.4, 0, steadySpeed(900))) {
		t.Error("even with no settings")
	}
	a.begin(ui.Point{X: 100, Y: 100}, 0.5)
	a.move(ui.Point{X: 200, Y: 100}, 0.5)
	a.end(ui.Point{X: 300, Y: 100}, false)
	if !even(a.doc.Strokes[len(a.doc.Strokes)-1]) {
		t.Error("the mouse's stroke after a finger's is not even")
	}
	a.setFeel(fingerFeel{})
	if !even(fingerStroke(a, 120, 0.4, 0, steadySpeed(900))) {
		t.Error("not even with all at 0")
	}
	want := fingerFeel{In: 0, Out: 150, Vary: 40, Steady: 200, Smooth: 30}
	a.setFeel(want)
	if err := saveSettings(a.dataDir, a.settingsNow()); err != nil {
		t.Fatal(err)
	}
	b := newApp()
	b.applySettings(loadSettings(a.dataDir))
	if b.feelNow() != want {
		t.Errorf("kept as %v, not %v", b.feelNow(), want)
	}
	// Kept by a version before there was one of them: that is the standard.
	old := []byte(`{"finger": {"in": 37, "out": 56, "vary": 87, "steady": 200}}`)
	if err := os.WriteFile(filepath.Join(a.dataDir, settingsName), old, 0o644); err != nil {
		t.Fatal(err)
	}
	b.applySettings(loadSettings(a.dataDir))
	if f := (fingerFeel{37, 56, 87, 200, 100}); b.feelNow() != f {
		t.Errorf("kept before as %v, not %v", b.feelNow(), f)
	}
	b.applySettings(settings{Finger: &fingerFeel{In: 1e9}})
	if b.feelNow() != feelStandard {
		t.Errorf("a setting out of range is taken: %v", b.feelNow())
	}
}

// TestFingerFeel: each setting changes what it says, more the higher it is.
func TestFingerFeel(t *testing.T) {
	a := fingerApp()
	draw := func(f fingerFeel, v float64) *Stroke {
		a.setFeel(f)
		return fingerStroke(a, 120, 600/v, 0, steadySpeed(v))
	}
	// How far from an end it comes to nine tenths of its middle.
	taperOf := func(st *Stroke, from, step float32) float32 {
		mid := pressAt(st, 400)
		for d := float32(0); d < 300; d += 2 {
			if pressAt(st, from+step*d) >= 0.9*mid {
				return d
			}
		}
		return 300
	}
	var in, out [3]float32
	for i, p := range []float64{0, 100, 200} {
		in[i] = taperOf(draw(fingerFeel{In: p}, 900), 100, 1)
		out[i] = taperOf(draw(fingerFeel{Out: p}, 900), 700, -1)
	}
	t.Logf("tapers in %v, out %v DIP", in, out)
	for _, l := range [][3]float32{in, out} {
		if l[0] > 2 || l[1] < 20 || l[2] < l[1]*1.5 {
			t.Errorf("tapers of %v DIP at 0, 100 and 200%%", l)
		}
	}
	diff := func(p float64) float32 {
		return pressAt(draw(fingerFeel{Vary: p}, 150), 400) - pressAt(draw(fingerFeel{Vary: p}, 1500), 400)
	}
	if d0, d1, d2 := diff(0), diff(100), diff(200); d0 != 0 || d1 < 0.2 || d2 < d1*1.5 {
		t.Errorf("slow and fast are %.2f, %.2f, %.2f apart at 0, 100 and 200%%", d0, d1, d2)
	}
}

// traced is what a finger going along at(t), DIPs, for secs leaves.
func traced(f fingerFeel, secs float64, at func(t float64) (x, y float64)) *Stroke {
	var ps []fingerAt
	for i := 0; i <= int(secs*120); i++ {
		t := float64(i) / 120
		x, y := at(t)
		ps = append(ps, fingerAt{Point: ui.Point{X: float32(x), Y: float32(y)}, t: 1 + t})
	}
	st := &Stroke{Size: 3}
	f.trace(st, ps, 1+secs)
	return st
}

// TestSettle: once drawn, a trembling line is much evener, while a small
// loop keeps its size and a corner its point, and the ends stay.
func TestSettle(t *testing.T) {
	wobble := func(steady, v float64) float64 {
		st := traced(fingerFeel{Steady: steady}, 400/v, func(t float64) (float64, float64) {
			return v * t, 0.6 * math.Sin(2*math.Pi*9*t)
		})
		sum, n := 0.0, 0
		for _, p := range st.Pts {
			if p.X > 40 && p.X < 360 {
				sum += float64(p.Y * p.Y)
				n++
			}
		}
		return math.Sqrt(sum / float64(n))
	}
	for _, v := range []float64{100, 200} {
		w0, w1, w2 := wobble(0, v), wobble(100, v), wobble(200, v)
		t.Logf("%v DIP/s: wobble %.2f, evened %.2f, at most %.2f", v, w0, w1, w2)
		if w1 > w0*0.8 || w2 > w1*0.6 {
			t.Errorf("%v DIP/s: wobble %.2f, evened %.2f, at most %.2f", v, w0, w1, w2)
		}
	}

	loop := func(steady float64) float64 {
		st := traced(fingerFeel{Steady: steady}, 1, func(t float64) (float64, float64) {
			return 10 * math.Cos(4*math.Pi*t), 10 * math.Sin(4*math.Pi*t)
		})
		sum, n := 0.0, 0
		for _, p := range st.Pts[len(st.Pts)/4 : 3*len(st.Pts)/4] {
			sum += math.Hypot(float64(p.X), float64(p.Y))
			n++
		}
		return sum / float64(n)
	}
	l0, l1, l2 := loop(0), loop(100), loop(200)
	t.Logf("a loop of 10: %.2f, evened %.2f, at most %.2f", l0, l1, l2)
	if l1 < l0*0.97 || l2 < l0*0.8 {
		t.Errorf("a loop of 10: %.2f, evened %.2f, at most %.2f", l0, l1, l2)
	}

	// A V, its point at (60, 80), slowing at it as a hand does.
	tip := func(steady float64) float64 {
		st := traced(fingerFeel{Steady: steady}, 0.6, func(t float64) (float64, float64) {
			u := t / 0.3
			if u <= 1 {
				u = math.Sin(u * math.Pi / 2)
			} else {
				u = 2 - math.Sin((2-u)*math.Pi/2)
			}
			return 60 * u, 80 - 80*math.Abs(u-1)
		})
		y := 0.0
		for _, p := range st.Pts {
			y = max(y, float64(p.Y))
		}
		return y
	}
	if y0, y2 := tip(0), tip(200); y2 < y0-1.5 {
		t.Errorf("a corner at %.1f goes back to %.1f", y0, y2)
	}

	st := traced(feelStandard, 0.5, func(t float64) (float64, float64) { return 400 * t, 30 * math.Sin(6*t) })
	if p, q := st.Pts[0], st.Pts[len(st.Pts)-1]; p.X != 0 || p.Y != 0 || math.Abs(float64(q.X-200)) > 0.4 {
		t.Errorf("the ends moved: %v, %v", p, q)
	}
}

// TestSmoothEdges: a line loses the bumps of its way and its width, thin or
// thick, more the higher it is set; a corner, a loop and the ends stay.
func TestSmoothEdges(t *testing.T) {
	line := func(size float32, smooth float64) (way, width float64) {
		st := &Stroke{Size: size}
		for i := range 101 {
			x := float64(i) * 3
			st.Pts = append(st.Pts, Point{float32(x), float32(math.Sin(x * 2 * math.Pi / 50)), 0.5 + 0.1*float32(math.Sin(x*2*math.Pi/50))})
		}
		if smooth > 0 {
			smoothEdges(st, fingerFeel{Smooth: smooth}.edgeSpan(size, 1), cornerReach)
		}
		for _, p := range st.Pts[20:81] {
			way, width = max(way, math.Abs(float64(p.Y))), max(width, math.Abs(float64(p.Pressure)-0.5))
		}
		if a, b := st.Pts[0], st.Pts[100]; a.X != 0 || b.X != 300 {
			t.Errorf("the ends moved to %v and %v", a, b)
		}
		return way, width
	}
	for _, c := range []struct {
		size         float32
		smooth, most float64 // how much of the bumps is left at most
	}{{3, 100, 0.4}, {16, 100, 0.2}, {3, 200, 0.2}} {
		way0, width0 := line(c.size, 0)
		way, width := line(c.size, c.smooth)
		t.Logf("size %v at %v%%: %.2f of the way's bumps left, %.2f of the width's", c.size, c.smooth, way/way0, width/width0)
		for _, left := range []float64{way / way0, width / width0} {
			if left > c.most {
				t.Errorf("size %v at %v%%: %.2f of the bumps left", c.size, c.smooth, left)
			}
		}
	}

	corner := &Stroke{Size: 12}
	for i := range 41 {
		x := float32(i) * 4
		corner.Pts = append(corner.Pts, Point{x, 100 - abs32(x-80)*1.25, 0.5})
	}
	smoothEdges(corner, fingerFeel{Smooth: 200}.edgeSpan(12, 1), cornerReach)
	if y := corner.Pts[20].Y; y < 99 {
		t.Errorf("a corner at 100 goes back to %.1f", y)
	}
	loop := &Stroke{Size: 6}
	for i := range 121 {
		a := float64(i) / 60 * 2 * math.Pi
		loop.Pts = append(loop.Pts, Point{12 * float32(math.Cos(a)), 12 * float32(math.Sin(a)), 0.5})
	}
	smoothEdges(loop, fingerFeel{Smooth: 200}.edgeSpan(6, 1), cornerReach)
	if r := math.Hypot(float64(loop.Pts[60].X), float64(loop.Pts[60].Y)); r < 11.5 {
		t.Errorf("a loop of 12 shrinks to %.1f", r)
	}
}

// TestFingerSteady: the more a finger is steadied, the less its shake shows
// already as it draws, and at 0 the line goes where the finger does; lifted,
// it ends where the finger was, with no gap.
func TestFingerSteady(t *testing.T) {
	a := fingerApp()
	b := a.canvas.Bounds()
	draw := func(steady float64) (live float64, st *Stroke) {
		a.setFeel(fingerFeel{In: 100, Out: 100, Vary: 100, Steady: steady})
		ev := func(k ui.PointerEventKind, x, y, t float64) {
			a.pointer(ui.PointerEvent{Kind: k, X: float32(x) - b.X, Y: float32(y) - b.Y, Pointer: ui.PointerTouch, Time: 1000 * (50 + t)})
		}
		ev(ui.PointerPress, 100, 300, 0)
		x, y, at := 0.0, 0.0, 0.0
		for i := 1; i <= 240; i++ {
			at = float64(i) / 120
			x, y = 100+300*at, 300+1.5*math.Sin(2*math.Pi*6*at)
			ev(ui.PointerMove, x, y, at)
		}
		_, mid := a.view.ToWorld(0, 300-b.Y)
		sum := 0.0
		for _, p := range a.cur.Pts {
			sum += float64((p.Y - mid) * (p.Y - mid))
		}
		live = math.Sqrt(sum / float64(len(a.cur.Pts)))
		ev(ui.PointerRelease, x, y, at)
		st = a.doc.Strokes[len(a.doc.Strokes)-1]
		wx, wy := a.view.ToWorld(float32(x)-b.X, float32(y)-b.Y)
		if d := gap(st.Pts[len(st.Pts)-1], Point{X: wx, Y: wy}); d > 0.4 {
			t.Errorf("at %v%% it ends %.1f off the finger", steady, d)
		}
		for i := 1; i < len(st.Pts); i++ {
			if d := gap(st.Pts[i-1], st.Pts[i]); d > 8 {
				t.Errorf("at %v%% a gap of %.1f at sample %d of %d", steady, d, i, len(st.Pts))
			}
		}
		return live, st
	}
	l0, _ := draw(0)
	l1, _ := draw(100)
	l2, _ := draw(200)
	t.Logf("shaking by %.2f, %.2f, %.2f as it draws", l0, l1, l2)
	if l0 < 1 || l1 > l0*0.97 || l2 > l1*0.7 {
		t.Errorf("shaking by %.2f, %.2f, %.2f as it draws at 0, 100 and 200%%", l0, l1, l2)
	}
}

// TestFingerPad: the settings' tab has a pad which draws as the canvas does
// and nothing on the canvas, shows anew what was tried as a setting changes,
// and clears.
func TestFingerPad(t *testing.T) {
	a := newApp()
	a.touchscreen = true
	a.dataDir = t.TempDir()
	tt := ui.NewTester(a.layout, 900, 700)
	a.settingsOpen.Set(true)
	tt.Frame()
	if _, ok := tt.Find(locales.TryFinger()); ok {
		t.Error("the pad shows under the other tab")
	}
	tt.Click(locales.Fingers())
	tt.Frame()
	r := a.fingerPad.el.Bounds()
	if r.W < 100 {
		t.Fatalf("the pad is %v", r)
	}
	from := ui.Point{X: r.X + 40, Y: r.Y + 60}
	tt.FingerDown(from)
	for i := 1; i <= 20; i++ {
		tt.FingerMove(ui.Point{X: from.X + float32(i)*8, Y: from.Y + float32(i)*3})
		tt.Frame()
	}
	tt.FingerUp(ui.Point{X: from.X + 160, Y: from.Y + 60})
	tt.Frame()
	if n := len(a.fingerPad.tried); n != 1 {
		t.Fatalf("%d strokes on the pad", n)
	}
	if tr := a.fingerPad.tried[0]; len(tr.at) < 15 || tr.up == 0 {
		t.Errorf("%d samples, lifted at %v", len(tr.at), tr.up)
	}
	if len(a.doc.Strokes) != 0 || a.cur != nil {
		t.Error("the pad draws on the canvas")
	}
	before := tt.Image()
	a.fingerPad.vary.Set(0)
	a.repaintFingerPad()
	tt.Frame()
	after, changed := tt.Image(), 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if before.At(x, y) != after.At(x, y) {
				changed++
			}
		}
	}
	if changed == 0 {
		t.Error("what was tried stays as it was")
	}
	tt.Click(locales.BackToStandard())
	tt.Frame()
	if a.feelNow() != feelStandard {
		t.Error("not back to the standard")
	}
	tt.Click(locales.ClearPad())
	tt.Frame()
	if len(a.fingerPad.tried) != 0 {
		t.Error("the pad is not cleared")
	}
}
