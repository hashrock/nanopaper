package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

// The view turns, as a sheet of paper turned on the desk: two fingers turn
// it on iPad, a trackpad's rotate on the Mac.
//
// a.view is the view of the drawing unturned: world (x, y) is at
// (x·Zoom + TX, y·Zoom + TY) in it. The canvas shows that turned by
// a.angle, clockwise, about the canvas's corner: input turns back into it
// first (unturn), and paint draws it through the painter turned. So all
// but the edges keep to the view as it was: strokes, the eraser, the
// selection, pages.

// snapAngle is how close to a right angle a turn snaps to it.
const snapAngle = 4 * math.Pi / 180

// unturn returns the canvas point (x, y), in DIPs, in the unturned view.
func (a *app) unturn(x, y float32) ui.Point {
	if a.angle == 0 {
		return ui.Point{X: x, Y: y}
	}
	s, c := sincos(-a.angle)
	return ui.Point{X: x*c - y*s, Y: x*s + y*c}
}

// turn returns the unturned view's point (x, y) on the canvas.
func (a *app) turn(x, y float32) ui.Point {
	if a.angle == 0 {
		return ui.Point{X: x, Y: y}
	}
	s, c := sincos(a.angle)
	return ui.Point{X: x*c - y*s, Y: x*s + y*c}
}

func sincos(t float32) (float32, float32) {
	s, c := math.Sincos(float64(t))
	return float32(s), float32(c)
}

// toWorld returns the world point at (x, y) on the canvas.
func (a *app) toWorld(x, y float32) (float32, float32) {
	u := a.unturn(x, y)
	return a.view.ToWorld(u.X, u.Y)
}

// placeWorld sets the view so that the world point (wx, wy) shows at
// (x, y) on the canvas, at zoom z and angle t.
func (a *app) placeWorld(wx, wy, x, y, z, t float32) {
	a.angle = t
	u := a.unturn(x, y)
	a.view = View{Zoom: z, TX: u.X - wx*z, TY: u.Y - wy*z}
}

// snapTurn is t, put on a right angle within snapAngle of one, and
// between -π and π.
func snapTurn(t float32) float32 {
	t = float32(math.Remainder(float64(t), 2*math.Pi))
	q := float32(math.Round(float64(t) / (math.Pi / 2)))
	if abs32(t-q*math.Pi/2) < snapAngle {
		t = q * math.Pi / 2
	}
	if t == 0 {
		return 0 // not -0
	}
	return t
}

// turnAt turns the view by dt about (x, y) on the canvas.
func (a *app) turnAt(x, y, dt float32) {
	wx, wy := a.toWorld(x, y)
	a.turnTo = snapTurn(a.turnTo + dt)
	a.placeWorld(wx, wy, x, y, a.view.Zoom, a.turnTo)
	a.showZoom()
	a.canvas.Repaint()
}

// unturnView turns the view back upright about the canvas's middle.
func (a *app) unturnView() {
	b := a.canvas.Bounds()
	wx, wy := a.toWorld(b.W/2, b.H/2)
	a.turnTo = 0
	a.placeWorld(wx, wy, b.W/2, b.H/2, a.view.Zoom, 0)
	a.showZoom()
	a.canvas.Repaint()
}

// showZoom shows the zoom, and the angle when turned.
func (a *app) showZoom() {
	t := fmt.Sprintf("%.0f%%", a.view.Zoom*100)
	if a.angle != 0 {
		t += fmt.Sprintf(" %.0f°", a.angle*180/math.Pi)
	}
	a.zoomText.Set(t)
}

// paintTurned paints the world's layers (body) through the painter turned
// by a.angle about r's corner: in the unturned view, over the part of it
// the canvas shows.
func (a *app) paintTurned(p *ui.Painter, r ui.Rect, body func(r ui.Rect)) {
	if a.angle == 0 {
		body(r)
		return
	}
	// The canvas's corners in the unturned view, and the box about them.
	x0, y0, x1, y1 := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, c := range [4]ui.Point{{}, {X: r.W}, {Y: r.H}, {X: r.W, Y: r.H}} {
		u := a.unturn(c.X, c.Y)
		x0, y0, x1, y1 = min(x0, u.X), min(y0, u.Y), max(x1, u.X), max(y1, u.Y)
	}
	// The box is the rectangle painted; the view is moved to its corner,
	// so that what is at (x, y) in the unturned view paints at the box's
	// corner plus it, as on an upright canvas.
	sc := p.Scale()
	x0, y0 = float32(math.Floor(float64(x0*sc)))/sc, float32(math.Floor(float64(y0*sc)))/sc
	box := ui.Rect{X: r.X + x0, Y: r.Y + y0, W: x1 - x0, H: y1 - y0}
	saved := a.view
	a.view.TX -= x0
	a.view.TY -= y0
	a.turnOff = ui.Point{X: x0, Y: y0}
	defer func() { a.view, a.turnOff = saved, ui.Point{} }()
	// Painted so, (x, y) lands at r's corner plus it; turned about that
	// corner, at r's corner plus it turned.
	p.Transform(ui.Rotation(a.angle*180/math.Pi).Around(r.X, r.Y), func() { body(box) })
}
