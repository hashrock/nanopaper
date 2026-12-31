package main

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Turning the selection: a round handle stands off the middle of one side
// of its box, and dragging it turns the strokes about the box's middle, to
// a right angle within snapAngle of one, as the view does.

// selTurn is a turn of the selection under way.
type selTurn struct {
	on   bool
	by   float32 // so far, clockwise
	from float32 // the angle from the middle to where the pointer took hold
	side int     // the side of the box the handle is off (turnSides)
}

const (
	// turnStem is how far off the box the handle is, in DIPs, turnSize how
	// wide it is, and turnReach how far from it a press takes it.
	turnStem  = 28
	turnSize  = 14
	turnReach = 16
)

// turnSides are the sides the handle can be off, as the way out of the box,
// the first one preferred.
var turnSides = [4]ui.Point{{Y: -1}, {Y: 1}, {X: 1}, {X: -1}}

// middle is the middle of the selection's box, in world units.
func (sel *selection) middle() Point {
	b := sel.bounds
	return Point{X: (b.X0 + b.X1) / 2, Y: (b.Y0 + b.Y1) / 2}
}

// rotated is q turned by t about c.
func rotated(q, c ui.Point, t float32) ui.Point {
	if t == 0 {
		return q
	}
	sin, cos := sincos(t)
	x, y := q.X-c.X, q.Y-c.Y
	return ui.Point{X: c.X + x*cos - y*sin, Y: c.Y + x*sin + y*cos}
}

// selCorners are the corners of the selection's box in order around it, in
// the canvas's (unturned) DIPs, as it shows now.
func (a *app) selCorners() [4]ui.Point {
	x0, y0, x1, y1 := a.selBox()
	c := [4]ui.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	mid := ui.Point{X: (x0 + x1) / 2, Y: (y0 + y1) / 2}
	for i := range c {
		c[i] = rotated(c[i], mid, a.sel.turn.by)
	}
	return c
}

// turnStemAt is the handle off a side of the selection's box, and where its
// stem leaves the box.
func (a *app) turnStemAt(side int) (from, at ui.Point) {
	x0, y0, x1, y1 := a.selBox()
	mid := ui.Point{X: (x0 + x1) / 2, Y: (y0 + y1) / 2}
	d := turnSides[side]
	from = ui.Point{X: mid.X + d.X*(x1-x0)/2, Y: mid.Y + d.Y*(y1-y0)/2}
	at = ui.Point{X: from.X + d.X*turnStem, Y: from.Y + d.Y*turnStem}
	t := a.sel.turn.by
	return rotated(from, mid, t), rotated(at, mid, t)
}

// turnSide is the side the handle is off: the first where it is on the
// canvas and under no panel, or while turning, the one it was off.
func (a *app) turnSide() int {
	if a.sel.turn.on {
		return a.sel.turn.side
	}
	b := a.canvas.Bounds()
	for i := range turnSides {
		_, q := a.turnStemAt(i)
		q = a.turn(q.X+a.turnOff.X, q.Y+a.turnOff.Y)
		const m = turnSize
		if q.X >= m && q.Y >= m && q.X <= b.W-m && q.Y <= b.H-m && a.canvasTakes(q.X+b.X, q.Y+b.Y) {
			return i
		}
	}
	return 0
}

// selTurnBegin takes the handle, if pt is on it.
func (a *app) selTurnBegin(pt ui.Point) bool {
	if !a.sel.any() {
		return false
	}
	side := a.turnSide()
	_, at := a.turnStemAt(side)
	if sq(pt.X-at.X)+sq(pt.Y-at.Y) > sq(turnReach) {
		return false
	}
	a.startTransform(pt)
	a.sel.turn = selTurn{on: true, side: side, from: a.angleFromMiddle(pt)}
	return true
}

// selTurnMove turns them to where the pointer went on to, at pt.
func (a *app) selTurnMove(pt ui.Point) {
	a.sel.turn.by = snapTurn(a.angleFromMiddle(pt) - a.sel.turn.from)
}

// angleFromMiddle is the angle of pt from the middle of the selection.
func (a *app) angleFromMiddle(pt ui.Point) float32 {
	m := a.sel.middle()
	x, y := a.view.ToWorld(pt.X, pt.Y)
	return float32(math.Atan2(float64(y-m.Y), float64(x-m.X)))
}

// turned returns a copy of the stroke turned by t about c.
func (s *Stroke) turned(t float32, c Point) *Stroke {
	r := s.transformed(1, 0, 0)
	for i, p := range r.Pts {
		q := rotated(ui.Point{X: p.X, Y: p.Y}, ui.Point{X: c.X, Y: c.Y}, t)
		r.Pts[i].X, r.Pts[i].Y = q.X, q.Y
	}
	return r
}

// paintSelTurned paints body, the strokes selected, through the painter
// turned as they are, with what the canvas r shows of them so.
func (a *app) paintSelTurned(p *ui.Painter, r ui.Rect, body func(clip Rect)) {
	t := a.sel.turn.by
	if t == 0 {
		body(Rect{r.X, r.Y, r.X + r.W, r.Y + r.H})
		return
	}
	m := a.sel.middle()
	c := ui.Point{X: r.X + m.X*a.view.Zoom + a.view.TX, Y: r.Y + m.Y*a.view.Zoom + a.view.TY}
	clip := emptyRect()
	for _, q := range [4]ui.Point{{X: r.X, Y: r.Y}, {X: r.X + r.W, Y: r.Y}, {X: r.X, Y: r.Y + r.H}, {X: r.X + r.W, Y: r.Y + r.H}} {
		q = rotated(q, c, -t)
		clip.addCircle(q.X, q.Y, 0)
	}
	p.Transform(ui.Rotation(t*180/math.Pi).Around(c.X, c.Y), func() { body(clip) })
}

// paintTurnHandle draws the handle, and while turning, how far; r is the
// canvas.
func (a *app) paintTurnHandle(p *ui.Painter, r ui.Rect) {
	from, at := a.turnStemAt(a.turnSide())
	from.X, from.Y, at.X, at.Y = from.X+r.X, from.Y+r.Y, at.X+r.X, at.Y+r.Y
	drawLine(p, r, []ui.Point{from, at}, false, 1, dashes{}, selColor)
	h := ui.Rect{X: at.X - turnSize/2, Y: at.Y - turnSize/2, W: turnSize, H: turnSize}
	p.Fill(h, selColor, turnSize/2)
	p.Fill(ui.Rect{X: h.X + 1.5, Y: h.Y + 1.5, W: h.W - 3, H: h.H - 3}, handleColor, turnSize/2-1.5)
	if !a.sel.turn.on {
		return
	}
	// Upright, however the view is turned, and past the handle.
	l := p.ShapeText(fmt.Sprintf("%.0f°", a.sel.turn.by*180/math.Pi), turnLabel, 0)
	d := ui.Point{X: at.X - from.X, Y: at.Y - from.Y}
	k := float32(turnSize/2+24) / turnStem
	c := ui.Point{X: at.X + d.X*k, Y: at.Y + d.Y*k}
	p.Transform(ui.Rotation(-a.angle*180/math.Pi).Around(c.X, c.Y), func() {
		w, h := l.Width+12, l.Height+6
		p.Fill(ui.Rect{X: c.X - w/2, Y: c.Y - h/2, W: w, H: h}, selColor, 5)
		p.Text(l, c.X-l.Width/2, c.Y-l.Height/2, s.RGB(255, 255, 255))
	})
}

var turnLabel = s.Of(s.FontSize(12))
