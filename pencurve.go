package main

import (
	"math"
	"nanopaper/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pen's pressure curve: how hard the pen presses, along x, to how hard
// the stroke takes it to press, along y. It shapes the samples as they come
// from a pen, before they are the drawing's, so a drawing made keeps its
// looks as the curve changes, and its file is as before. A mouse and a
// finger press evenly and go round it.

// curvePt is a point of the curve, from 0 to 1 each way.
type curvePt struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// penCurve is the start, the middle and the end of the curve. Before the
// start it is as at the start, and after the end as at the end.
type penCurve [3]curvePt

// curveGap is the least there is between two points along x.
const curveGap = 0.05

var (
	curveSoft = penCurve{{0, 0}, {0.3, 0.6}, {0.85, 1}}
	// curveStandard is the one with no setting, a little soft and never
	// quite as faint as the pencil goes; curveLinear
	// leaves the pressure as it is.
	curveStandard = penCurve{{0, 0.08}, {0.45, 0.55}, {1, 1}}
	curveLinear   = penCurve{{0, 0}, {0.5, 0.5}, {1, 1}}
	curveHard     = penCurve{{0.05, 0}, {0.65, 0.35}, {1, 1}}
)

// valid reports whether c rises from left to right, as those moved do; one
// of a settings file might not.
func (c penCurve) valid() bool {
	for i, p := range c {
		if !(p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1) {
			return false
		}
		if i > 0 && !(p.X-c[i-1].X >= curveGap-1e-4 && p.Y >= c[i-1].Y) {
			return false
		}
	}
	return true
}

// moved is c with its point i as near (x, y) as the points beside it let it.
func (c penCurve) moved(i int, x, y float32) penCurve {
	lo, hi := curvePt{0, 0}, curvePt{1, 1}
	if i > 0 {
		lo = curvePt{c[i-1].X + curveGap, c[i-1].Y}
	} else {
		hi.X = c[1].X - curveGap
	}
	if i < len(c)-1 {
		hi = curvePt{c[i+1].X - curveGap, c[i+1].Y}
	}
	c[i] = curvePt{min(max(x, lo.X), hi.X), min(max(y, lo.Y), hi.Y)}
	return c
}

// at is what the curve makes of the pressure p: a cubic through the points
// that never falls (Fritsch and Carlson's slopes), straight if they are.
func (c penCurve) at(p float32) float32 {
	if !(p > c[0].X) {
		return c[0].Y
	}
	if p >= c[2].X {
		return c[2].Y
	}
	h0, h1 := c[1].X-c[0].X, c[2].X-c[1].X
	d0, d1 := (c[1].Y-c[0].Y)/h0, (c[2].Y-c[1].Y)/h1
	// The slope at the middle, and at the ends, that keep the cubic between
	// its ends' heights.
	var m [3]float32
	if d0 > 0 && d1 > 0 {
		w0, w1 := 2*h1+h0, h1+2*h0
		m[1] = (w0 + w1) / (w0/d0 + w1/d1)
	}
	m[0] = min(max((3*d0-m[1])/2, 0), 3*d0)
	m[2] = min(max((3*d1-m[1])/2, 0), 3*d1)
	i, h := 0, h0
	if p > c[1].X {
		i, h = 1, h1
	}
	t := (p - c[i].X) / h
	t2, t3 := t*t, t*t*t
	y := (2*t3-3*t2+1)*c[i].Y + (t3-2*t2+t)*h*m[i] + (3*t2-2*t3)*c[i+1].Y + (t3-t2)*h*m[i+1]
	return min(max(y, c[i].Y), c[i+1].Y)
}

// --- The dialog -----------------------------------------------------------

// curveEdit is what the curve's dialog holds beside the curve.
type curveEdit struct {
	open *ui.Signal[bool]
	// draft is the curve as the dialog shows it, the app's once applied.
	draft *ui.Signal[penCurve]
	// sel is the point chosen, which the arrow keys move; -1 for none.
	sel *ui.Signal[int]
	// grab is from the pointer to the point dragged.
	dragging bool
	grab     curvePt

	graph, pad ui.Element
	// tried are the strokes tried on the pad, in its DIPs, with the pressure
	// as the pen told it: they show the curve as it is moved. steady are
	// those of a mouse or a finger, which it does not shape.
	tried  []padStroke
	trying bool
	hasInk *ui.Signal[bool]
	// raw is the pressure of the pen on the pad, -1 for none.
	raw float32
}

type padStroke struct {
	pts    []Point
	steady bool
}

func newCurveEdit() curveEdit {
	return curveEdit{open: ui.NewSignal(false), draft: ui.NewSignal(curveStandard), sel: ui.NewSignal(-1), hasInk: ui.NewSignal(false), raw: -1}
}

// openCurve opens the dialog, with nothing tried yet.
func (a *app) openCurve() {
	a.settingsOpen.Set(false)
	e := &a.curve
	e.draft.Set(a.penCurve.Peek())
	e.sel.Set(-1)
	e.dragging = false
	a.clearPad()
	e.open.Set(true)
}

func (a *app) clearPad() {
	e := &a.curve
	e.tried, e.trying, e.raw = nil, false, -1
	e.hasInk.Set(false)
	a.repaintCurve()
}

func (a *app) repaintCurve() {
	for _, el := range []ui.Element{a.curve.graph, a.curve.pad} {
		if el.Valid() {
			el.Repaint()
		}
	}
}

// setDraft shows c in the dialog.
func (a *app) setDraft(c penCurve) {
	a.curve.draft.Set(c)
	a.repaintCurve()
}

// applyCurve draws with the curve the dialog shows, keeps it and closes it.
// Closed any other way, the dialog leaves the curve as it was.
func (a *app) applyCurve() {
	a.penCurve.Set(a.curve.draft.Peek())
	if a.dataDir != "" {
		saveSettings(a.dataDir, a.settingsNow())
	}
	a.curve.open.Set(false)
}

const (
	graphSize    = 232
	graphPad     = 14 // round the plot, that a point at its edge is whole
	presetHeight = 36
	curveColGap  = 12
	// grabNear is how near a point a press takes it: a finger's reach.
	grabNear = 30
)

// curveDialog is the curve to drag, those ready made, and paper to try it on.
func (a *app) curveDialog() {
	e := &a.curve
	a.dialog(e.open, func(panel ui.Element) {
		panel.Label(locales.PenCurve()).Style(s.Width(s.Percent(92)), s.MaxWidth(560), s.MaxHeight(s.Percent(94)),
			s.Padding(20), s.Gap(16), s.Radius(14))
		ui.Text(locales.PenCurve()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.TextColor(ink))
		ui.ScrollView().Style(s.Shrink(1)).Children(func() {
			ui.Box().Style(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(16)).Children(func() {
				e.graph = ui.Box().Style(s.Width(graphSize), s.Height(graphSize), s.Radius(10), s.Cursor(s.CursorPointer)).
					Focusable().Label(locales.PenCurve()).Value(a.curveValue).
					Draw(a.paintCurve).OnPointer(a.curvePointer).OnKey(a.curveKey)
				// The curves ready made, and paper as far down as the graph.
				ui.Column().Style(s.Gap(curveColGap), s.Grow(1), s.Width(220)).Children(func() {
					ui.Row().Style(s.Gap(6)).Children(func() {
						for _, c := range []struct {
							curve penCurve
							name  string
						}{{curveSoft, locales.CurveSoft()}, {curveStandard, locales.CurveStandard()}, {curveLinear, locales.CurveLinear()}, {curveHard, locales.CurveHard()}} {
							ui.Button(c.name).Style(s.Grow(1), s.Padding(0, 6), s.FontSize(13), s.Height(presetHeight),
								s.Checked(s.Background(s.RGB(228, 228, 226)), s.TextColor(ink))).
								Checked(func() bool { return e.draft.Get() == c.curve }).
								OnClick(func() { e.sel.Set(-1); a.setDraft(c.curve) })
						}
					})
					ui.Box().Style(s.Position(s.Relative)).Children(func() {
						e.pad = ui.Box().Style(s.Width(s.Fill), s.Height(graphSize-presetHeight-curveColGap), s.Radius(10), s.Background(paperColor),
							s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.1)), s.Cursor(s.CursorCrosshair)).
							Label(locales.TryPen()).Draw(a.paintPad).OnPointer(a.padPointer)
						iconButton(iconTrash, locales.ClearPad()).Style(s.Position(s.Absolute), s.Right(2), s.Bottom(2)).
							Hidden(func() bool { return !e.hasInk.Get() }).OnClick(a.clearPad)
					})
				})
			})
		})
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(locales.Cancel()).OnClick(func() { e.open.Set(false) })
			ui.PrimaryButton(locales.Apply()).OnClick(a.applyCurve)
		})
	})
}

// curveValue says the point chosen, for a screen reader.
func (a *app) curveValue() string {
	c, i := a.curve.draft.Get(), a.curve.sel.Get()
	if i < 0 {
		return ""
	}
	pct := func(v float32) int { return int(math.Round(float64(v) * 100)) }
	return locales.CurvePoint(i+1, pct(c[i].X), pct(c[i].Y))
}

// plotAt is where the pressures p are on the graph r, and plotOf back.
func plotAt(r ui.Rect, p curvePt) ui.Point {
	return ui.Point{X: r.X + graphPad + p.X*(r.W-2*graphPad), Y: r.Y + r.H - graphPad - p.Y*(r.H-2*graphPad)}
}

func plotOf(r ui.Rect, x, y float32) curvePt {
	return curvePt{(x - graphPad) / (r.W - 2*graphPad), (r.H - graphPad - y) / (r.H - 2*graphPad)}
}

// curvePointer drags the point pressed on, from where it was pressed; a
// press on none brings the middle one there.
func (a *app) curvePointer(ev ui.PointerEvent) {
	e := &a.curve
	r := ui.Rect{W: graphSize, H: graphSize}
	at := plotOf(r, ev.X, ev.Y)
	c := a.curve.draft.Peek()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		near, i := float32(grabNear), -1
		for k, p := range c {
			q := plotAt(r, p)
			if d := float32(math.Hypot(float64(q.X-ev.X), float64(q.Y-ev.Y))); d < near {
				near, i = d, k
			}
		}
		e.dragging, e.grab = true, curvePt{}
		if i < 0 {
			i = 1
			a.setDraft(c.moved(i, at.X, at.Y))
		} else {
			e.grab = curvePt{c[i].X - at.X, c[i].Y - at.Y}
		}
		e.sel.Set(i)
		e.graph.Repaint()
	case ui.PointerMove:
		if e.dragging && !a.letGoAway(ev) {
			a.setDraft(c.moved(e.sel.Peek(), at.X+e.grab.X, at.Y+e.grab.Y))
		}
	case ui.PointerRelease, ui.PointerCancel:
		e.dragging = false
	}
}

// curveKey moves the point chosen with the arrows; Space chooses the next.
func (a *app) curveKey(ev ui.KeyEvent) bool {
	e := &a.curve
	i := e.sel.Peek()
	if ev.Key == ui.KeySpace {
		e.sel.Set((i + 1) % len(curveStandard))
		e.graph.Repaint()
		return true
	}
	var dx, dy float32
	switch ev.Key {
	case ui.KeyLeft:
		dx = -0.02
	case ui.KeyRight:
		dx = 0.02
	case ui.KeyDown:
		dy = -0.02
	case ui.KeyUp:
		dy = 0.02
	default:
		return false
	}
	if i < 0 {
		i = 1
		e.sel.Set(i)
	}
	c := a.curve.draft.Peek()
	a.setDraft(c.moved(i, c[i].X+dx, c[i].Y+dy))
	return true
}

func (a *app) paintCurve(p *ui.Painter, r ui.Rect) {
	p.Fill(r, s.RGB(247, 247, 245), 10)
	c := a.curve.draft.Peek()
	line := s.RGBA(0, 0, 0, 0.07)
	for i := range 5 {
		f := float32(i) / 4
		v0, v1 := plotAt(r, curvePt{f, 0}), plotAt(r, curvePt{f, 1})
		h0, h1 := plotAt(r, curvePt{0, f}), plotAt(r, curvePt{1, f})
		p.Line(v0.X, v0.Y, v1.X, v1.Y, 1, line)
		p.Line(h0.X, h0.Y, h1.X, h1.Y, 1, line)
	}
	from, to := plotAt(r, curvePt{0, 0}), plotAt(r, curvePt{1, 1})
	p.Line(from.X, from.Y, to.X, to.Y, 1, s.RGBA(0, 0, 0, 0.14))

	const steps = 64
	pts := make([][2]float32, 0, steps+3)
	add := func(x float32) {
		q := plotAt(r, curvePt{x, c.at(x)})
		pts = append(pts, [2]float32{q.X, q.Y})
	}
	add(0)
	for i := range steps + 1 {
		add(c[0].X + (c[2].X-c[0].X)*float32(i)/steps)
	}
	add(1)
	p.StrokePolyline(pts, 2.5, ink)

	dot := func(q ui.Point, rad float32, col s.Color) {
		p.Fill(ui.Rect{X: q.X - rad, Y: q.Y - rad, W: 2 * rad, H: 2 * rad}, col, rad)
	}
	for i, pt := range c {
		q := plotAt(r, pt)
		dot(q, 9, ink)
		if i != a.curve.sel.Peek() {
			dot(q, 7, s.RGB(255, 255, 255))
		}
	}
	// Where the pen on the pad is now.
	if v := a.curve.raw; v >= 0 {
		dot(plotAt(r, curvePt{v, c.at(v)}), 5, s.RGB(214, 58, 48))
	}
}

// padPointer draws on the pad. On an iPad the pressure is what the module
// told last (pencilSamples), just before MyGo tells where the pencil is.
func (a *app) padPointer(ev ui.PointerEvent) {
	e := &a.curve
	pen := ev.Pointer == ui.PointerPen || a.tracker != nil && ev.Pointer != ui.PointerTouch
	pr := float32(0.5)
	switch {
	case pen && a.tracker != nil:
		pr = a.penRaw
	case pen:
		pr = ev.Pressure
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		e.trying = true
		e.tried = append(e.tried, padStroke{pts: []Point{{ev.X, ev.Y, pr}}, steady: !pen})
		e.hasInk.Set(true)
	case ui.PointerMove:
		if !e.trying || a.letGoAway(ev) {
			return
		}
		st := &e.tried[len(e.tried)-1]
		if last := &st.pts[len(st.pts)-1]; abs32(last.X-ev.X)+abs32(last.Y-ev.Y) < 0.5 {
			last.Pressure = max(last.Pressure, pr)
		} else {
			st.pts = append(st.pts, Point{ev.X, ev.Y, pr})
		}
	case ui.PointerRelease, ui.PointerCancel:
		e.trying = false
	}
	e.raw = -1
	if e.trying && pen {
		e.raw = pr
	}
	a.repaintCurve()
}

// paintPad paints what was tried with the pen or the pencil chosen; before
// that, faintly, a stroke pressed harder and harder, then let go.
func (a *app) paintPad(p *ui.Painter, r ui.Rect) {
	c := a.curve.draft.Peek()
	strokes, faint := a.curve.tried, false
	if len(strokes) == 0 {
		const n = 40
		pts := make([]Point, n+1)
		for i := range pts {
			t := float32(i) / n
			pts[i] = Point{18 + (r.W-36)*t, r.H/2 - 14*float32(math.Sin(float64(t)*2*math.Pi)), 1 - abs32(2*t-1)}
		}
		strokes, faint = []padStroke{{pts: pts}}, true
	}
	t := target{zoom: 1, ox: r.X, oy: r.Y, unitPx: p.Scale(), clip: Rect{r.X, r.Y, r.X + r.W, r.Y + r.H}}
	var b batch
	p.Clip(r, 10, func() {
		for _, ps := range strokes {
			st := a.newStroke()
			st.Fade = 0 // the pressure is what is tried
			if faint {
				st.Size = 6
				st.Color = [3]float32{0.6, 0.6, 0.62}
			}
			st.Pts = make([]Point, len(ps.pts))
			for i, pt := range ps.pts {
				if !ps.steady {
					pt.Pressure = c.at(pt.Pressure)
				}
				st.Pts[i] = pt
			}
			st.build()
			b.addStroke(st, t)
		}
		b.flush(p, t)
	})
}
