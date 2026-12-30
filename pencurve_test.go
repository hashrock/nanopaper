package main

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
	"nanopaper/modules/pencil"
)

// TestPenCurve: every curve that can be made passes through its points,
// never falls and stays between them; the linear one changes nothing, and
// the standard is a little softer.
func TestPenCurve(t *testing.T) {
	for i := range 101 {
		p := float32(i) / 100
		if y := curveLinear.at(p); abs32(y-p) > 1e-5 {
			t.Fatalf("the linear curve makes %v of %v", y, p)
		}
	}
	check := func(c penCurve) {
		t.Helper()
		if !c.valid() {
			t.Fatalf("%v is not valid", c)
		}
		for _, p := range c {
			if y := c.at(p.X); abs32(y-p.Y) > 1e-4 {
				t.Fatalf("%v: %v at %v", c, y, p)
			}
		}
		last := c[0].Y
		for i := range 201 {
			y := c.at(float32(i) / 200)
			if y < last-1e-5 || y > c[2].Y+1e-5 {
				t.Fatalf("%v: %v after %v at %v", c, y, last, float32(i)/200)
			}
			last = y
		}
	}
	for _, c := range []penCurve{curveSoft, curveStandard, curveLinear, curveHard} {
		check(c)
		for i := range c {
			for x := float32(-0.2); x < 1.3; x += 0.1 {
				for y := float32(-0.2); y < 1.3; y += 0.1 {
					m := c.moved(i, x, y)
					check(m)
					check(m.moved((i+1)%3, y, x))
				}
			}
		}
	}
	if soft, std, hard := curveSoft.at(0.4), curveStandard.at(0.4), curveHard.at(0.4); !(soft > std+0.05 && std > 0.45 && hard < 0.35) {
		t.Errorf("at 0.4 the soft is %v, the standard %v, the hard %v", soft, std, hard)
	}
}

// curveApp is the app with the curve's dialog open.
func curveApp(t *testing.T, a *app) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.layout, 900, 700)
	a.settingsOpen.Set(true)
	tt.Frame()
	if err := tt.Click(locales.AdjustPenCurve()); err != nil {
		t.Fatal(err)
	}
	for range 40 {
		tt.Frame()
	}
	if a.settingsOpen.Peek() || !a.curve.open.Peek() {
		t.Fatal("the button does not open the curve")
	}
	return tt
}

// TestCurveDrag: a point dragged on the graph is the curve's, stays between
// its neighbours, and is saved and loaded; a broken one is not.
func TestCurveDrag(t *testing.T) {
	a := newApp()
	a.dataDir = t.TempDir()
	tt := curveApp(t, a)
	g := a.curve.graph.Bounds()
	drag(tt, plotAt(g, curveStandard[1]), plotAt(g, curvePt{0.4, 0.6}), plotAt(g, curvePt{0.3, 0.7}))
	c := a.curve.draft.Peek()
	if abs32(c[1].X-0.3) > 0.01 || abs32(c[1].Y-0.7) > 0.01 || c[0] != curveStandard[0] || c[2] != curveStandard[2] {
		t.Fatalf("dragged to (0.3, 0.7): %v", c)
	}
	if a.penCurve.Peek() != curveStandard || loadSettings(a.dataDir).PenCurve != nil {
		t.Fatal("the curve changes before it is applied")
	}
	apply := func(button string) {
		t.Helper()
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
		for range 40 {
			tt.Frame()
		}
		if a.curve.open.Peek() {
			t.Fatalf("%s does not close the dialog", button)
		}
		a.openCurve()
		for range 40 {
			tt.Frame()
		}
	}
	apply(locales.Apply())
	if a.penCurve.Peek() != c || a.curve.draft.Peek() != c {
		t.Fatalf("applied %v, opened again with %v, want %v", a.penCurve.Peek(), a.curve.draft.Peek(), c)
	}
	if st := loadSettings(a.dataDir); st.PenCurve == nil || *st.PenCurve != c {
		t.Fatalf("saved %v, want %v", st.PenCurve, c)
	}
	b := newApp()
	b.applySettings(loadSettings(a.dataDir))
	if b.penCurve.Peek() != c {
		t.Errorf("loaded %v, want %v", b.penCurve.Peek(), c)
	}

	// The end cannot pass the middle, nor go under it.
	drag(tt, plotAt(g, curvePt{1, 1}), plotAt(g, curvePt{0.5, 0.5}), plotAt(g, curvePt{0, 0}))
	if e := a.curve.draft.Peek(); !e.valid() || abs32(e[2].X-e[1].X-curveGap) > 0.01 || e[2].Y != e[1].Y {
		t.Errorf("the end dragged past the middle: %v", e)
	}
	// The arrows move the point last taken.
	before := a.curve.draft.Peek()
	tt.Key(0, ui.KeyRight)
	if e := a.curve.draft.Peek(); abs32(e[2].X-before[2].X-0.02) > 1e-4 {
		t.Errorf("the right arrow: %v from %v", e, before)
	}

	// A finger drags it too.
	a.setDraft(curveLinear)
	tt.FingerDown(plotAt(g, curvePt{0.5, 0.5}))
	tt.FingerMove(plotAt(g, curvePt{0.5, 0.6}))
	tt.FingerMove(plotAt(g, curvePt{0.5, 0.8}))
	tt.FingerUp(plotAt(g, curvePt{0.5, 0.8}))
	tt.Frame()
	if e := a.curve.draft.Peek(); abs32(e[1].Y-0.8) > 0.01 {
		t.Errorf("a finger drags the middle to 0.8: %v", e)
	}

	if err := tt.Click(locales.CurveStandard()); err != nil {
		t.Fatal(err)
	}
	// Canceled, it stays as applied.
	apply(locales.Cancel())
	if a.penCurve.Peek() != c || a.curve.draft.Peek() != c {
		t.Fatalf("canceled: %v, opened again with %v, want %v", a.penCurve.Peek(), a.curve.draft.Peek(), c)
	}
	if err := tt.Click(locales.CurveStandard()); err != nil {
		t.Fatal(err)
	}
	apply(locales.Apply())
	if a.penCurve.Peek() != curveStandard || loadSettings(a.dataDir).PenCurve != nil {
		t.Error("the standard does not put the curve back")
	}

	// The linear one is a choice, saved as such.
	a.setDraft(curveLinear)
	apply(locales.Apply())
	if st := loadSettings(a.dataDir); st.PenCurve == nil || *st.PenCurve != curveLinear {
		t.Errorf("the linear curve saved as %v", st.PenCurve)
	}

	a.applySettings(settings{PenCurve: &penCurve{{0.9, 0}, {0.1, 5}, {0, 0}}})
	if a.penCurve.Peek() != curveStandard {
		t.Error("a broken curve is taken")
	}
}

// TestCurveShapesPen: the pencil's strokes and a tablet's hold the pressure
// the curve makes, a mouse's its own, and those drawn stay as they are.
func TestCurveShapesPen(t *testing.T) {
	last := func(a *app) float32 { return a.doc.Strokes[len(a.doc.Strokes)-1].Pts[0].Pressure }
	p, q := ui.Point{X: 400, Y: 300}, ui.Point{X: 500, Y: 340}

	a, tt := padApp(t)
	pen(a, tt, p, q)
	if v := last(a); abs32(v-curveStandard.at(0.3)) > 1e-4 {
		t.Fatalf("the standard curve: %v", v)
	}
	a.penCurve.Set(curveLinear)
	pen(a, tt, p, q)
	if v := last(a); v != 0.3 {
		t.Fatalf("the linear curve: %v", v)
	}
	a.penCurve.Set(curveSoft)
	pen(a, tt, p, q)
	if v := last(a); abs32(v-0.6) > 1e-4 {
		t.Errorf("the pencil at 0.3: %v, want 0.6", v)
	}
	if v := a.doc.Strokes[1].Pts[0].Pressure; v != 0.3 {
		t.Errorf("the stroke before is now %v", v)
	}

	m := newApp() // a Mac
	m.penCurve.Set(curveSoft)
	tt = ui.NewTester(m.layout, 900, 600)
	tt.Frame()
	drag(tt, p, q)
	if v := last(m); v != 0.5 {
		t.Errorf("a mouse: %v", v)
	}
	tt.UsePointer(ui.PointerPen, 0.3)
	drag(tt, p, q)
	if v := last(m); abs32(v-0.6) > 1e-4 {
		t.Errorf("a tablet at 0.3: %v, want 0.6", v)
	}
}

// TestCurvePad: the pencil tries the curve on the pad, with the pressure it
// has, and nothing on the canvas.
func TestCurvePad(t *testing.T) {
	a := newApp()
	a.tracker, a.touchscreen = iPadTracker{}, true
	tt := curveApp(t, a)
	r := a.curve.pad.Bounds()
	at := func(f float32) ui.Point { return ui.Point{X: r.X + r.W*f, Y: r.Y + r.H/2} }
	a.pencilSamples([]pencil.Sample{{X: float64(at(0.2).X), Y: float64(at(0.2).Y), Pressure: 0.7, Phase: pencil.Began}})
	tt.Press(at(0.2), 0)
	tt.Frame()
	if a.curve.raw != 0.7 {
		t.Errorf("the pen's pressure shows as %v", a.curve.raw)
	}
	a.pencilSamples([]pencil.Sample{{X: float64(at(0.8).X), Y: float64(at(0.8).Y), Pressure: 0.2, Phase: pencil.Moved}})
	tt.MoveTo(at(0.8))
	a.pencilSamples([]pencil.Sample{{X: float64(at(0.8).X), Y: float64(at(0.8).Y), Phase: pencil.Ended}})
	tt.Release(at(0.8))
	tt.Frame()
	if len(a.curve.tried) != 1 || a.curve.tried[0].steady || len(a.curve.tried[0].pts) != 2 || a.curve.tried[0].pts[1].Pressure != 0.2 {
		t.Fatalf("tried %+v", a.curve.tried)
	}
	if a.curve.raw != -1 || len(a.doc.Strokes) != 0 {
		t.Errorf("after: pressure %v, %d strokes on the canvas", a.curve.raw, len(a.doc.Strokes))
	}
	if err := tt.Click(locales.ClearPad()); err != nil {
		t.Fatal(err)
	}
	if len(a.curve.tried) != 0 {
		t.Error("the pad is not cleared")
	}
}

// TestCurveShot writes pictures of the dialog to $CURVE_SHOT.
func TestCurveShot(t *testing.T) {
	dir := os.Getenv("CURVE_SHOT")
	if dir == "" {
		t.Skip("CURVE_SHOT is not set")
	}
	for _, sh := range []struct {
		name string
		w, h float32
		tag  string
	}{{"ja", 900, 700, "ja"}, {"en", 900, 700, "en"}, {"small", 480, 360, "ja"}} {
		a := newApp()
		a.penCurve.Set(curveStandard)
		tt := ui.NewTester(a.layout, sh.w, sh.h)
		tt.SetLocale(sh.tag)
		tt.SetScale(2)
		a.openCurve()
		for range 40 {
			tt.Frame()
		}
		if sh.name == "ja" { // a point taken, and strokes tried
			a.curve.sel.Set(1)
			for k := range 2 {
				var ps padStroke
				for i := range 30 {
					ps.pts = append(ps.pts, Point{30 + float32(i)*7, 45 + float32(k)*45 - float32(i%15), float32(i) / 29})
				}
				a.curve.tried = append(a.curve.tried, ps)
			}
			a.curve.hasInk.Set(true)
			a.repaintCurve()
			tt.Frame()
			tt.Frame()
		}
		f, err := os.Create(dir + "/" + sh.name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
}
