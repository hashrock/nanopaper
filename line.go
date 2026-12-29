package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Lines over the canvas, dashed: the selection's box, the lasso, the shape
// being filled.
//
// Not paths: MyGo draws a path's mask on the CPU, as large as the path's
// box, and anew each frame the path changes, as these do while they are
// drawn or the view zooms; and lays it, on a turned view, with the whole
// of its shader over all of the box (specs/routes.qnt).

// dashes is how a line is dashed: lengths on and off, in DIPs, the round
// ends not counted, as Path.Dash has them; off 0 draws it whole.
type dashes struct{ on, off float32 }

// drawLine draws the line through pts, closed or not, w DIPs wide, where it
// is in r.
func drawLine(p *ui.Painter, r ui.Rect, pts []ui.Point, closed bool, w float32, ds dashes, c s.Color) {
	pad := w/2 + 1
	var rects []ui.Rect
	var data []float32
	pieces(pts, closed, ds, ui.Rect{X: r.X - pad, Y: r.Y - pad, W: r.W + 2*pad, H: r.H + 2*pad}, func(a, b ui.Point) {
		q := ui.Rect{X: min(a.X, b.X) - pad, Y: min(a.Y, b.Y) - pad}
		q.W, q.H = max(a.X, b.X)+pad-q.X, max(a.Y, b.Y)+pad-q.Y
		rects = append(rects, q)
		data = append(data, a.X-q.X, a.Y-q.Y, b.X-q.X, b.Y-q.Y)
	})
	vals := lineShader.NewValues().Color(lineInk, c).Float(lineRadius, w/2).Float(lineUnitPx, p.Scale())
	for i := 0; i < len(rects); i += shader.MaxInstances {
		j := min(i+shader.MaxInstances, len(rects))
		lineShader.DrawInstances(p, shader.Instances{Rects: rects[i:j], Data: data[4*i : 4*j], Stride: 4}, shader.Options{Values: vals})
	}
}

var (
	lineInk    = lineShader.Uniform("Ink")
	lineRadius = lineShader.Uniform("Radius")
	lineUnitPx = lineShader.Uniform("UnitPx")
)

// pieces calls fn with the straight pieces that the line through pts draws
// in, those that can show in r. A dash is one, across the gentle turns of a
// line drawn by hand: pieces of a dash would show darker where they meet,
// the ink being translucent. At a corner it is two.
func pieces(pts []ui.Point, closed bool, ds dashes, r ui.Rect, fn func(a, b ui.Point)) {
	n := len(pts)
	if n < 2 {
		return
	}
	if !closed {
		n--
	}
	draw := func(a, b ui.Point) {
		if max(a.X, b.X) >= r.X && min(a.X, b.X) <= r.X+r.W && max(a.Y, b.Y) >= r.Y && min(a.Y, b.Y) <= r.Y+r.H {
			fn(a, b)
		}
	}
	period := float64(ds.on + ds.off)
	var phase float64 // how far into a dash and its gap
	var from ui.Point // where the dash under way began, if on
	on := false
	var px, py float32 // the way the segment before went
	for i := range n {
		a, b := pts[i], pts[(i+1)%len(pts)]
		dx, dy := b.X-a.X, b.Y-a.Y
		l := math.Hypot(float64(dx), float64(dy))
		if l == 0 {
			continue
		}
		if ds.off <= 0 {
			draw(a, b)
			continue
		}
		dx, dy = dx/float32(l), dy/float32(l)
		if on && dx*px+dy*py < 0.7 {
			draw(from, a)
			from = a
		}
		px, py = dx, dy
		at := func(t float64) ui.Point { return ui.Point{X: a.X + dx*float32(t), Y: a.Y + dy*float32(t)} }
		t := 0.0
		lo, hi := within(a, dx, dy, float32(l), r)
		for t < l {
			if on {
				if end := t + float64(ds.on) - phase; end <= l {
					draw(from, at(end))
					on, t, phase = false, end, float64(ds.on)
				} else {
					phase += l - t
					t = l
				}
				continue
			}
			if phase >= float64(ds.on) { // in a gap
				t += period - phase
				phase = 0
				if t >= l {
					// Into the gap still at the segment's end.
					phase = period - (t - l)
					break
				}
			}
			// A dash begins at t. Far zoomed in, most are out of r: on to
			// the last that begins before what shows, or after it to the end.
			if to := float64(lo) - period; to > t {
				t += math.Floor((to-t)/period) * period
			} else if t > float64(hi) {
				if k := math.Floor((l - t) / period); k > 1 {
					t += (k - 1) * period
				}
			}
			from, on = at(t), true
		}
	}
	if on {
		draw(from, pts[n%len(pts)])
	}
}

// within is the part of the segment from a along (dx, dy), l long, whose
// box about r it crosses: from lo to hi, none if lo > hi.
func within(a ui.Point, dx, dy, l float32, r ui.Rect) (lo, hi float32) {
	lo, hi = 0, l
	for _, q := range [2][4]float32{{a.X, dx, r.X, r.X + r.W}, {a.Y, dy, r.Y, r.Y + r.H}} {
		at, d, from, to := q[0], q[1], q[2], q[3]
		if d == 0 {
			if at < from || at > to {
				return l, 0
			}
			continue
		}
		t0, t1 := (from-at)/d, (to-at)/d
		lo, hi = max(lo, min(t0, t1)), min(hi, max(t0, t1))
	}
	if lo > hi {
		return l, 0
	}
	return lo, hi
}
