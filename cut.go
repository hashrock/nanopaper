package main

import (
	"math"
	"slices"
)

// Erasing part of a stroke: the eraser takes the stretch of the line under
// it, and what is left of the stroke is strokes of their own, its pieces.
//
// A piece is not a line drawn anew through fewer samples, which would bend
// it near its ends: it keeps the samples its curve needs, a few past its
// ends, and Cut, the stretch of that curve it is. So it is drawn just as it
// was in the whole. It keeps its place among the strokes too (place).

// Cut is a stretch of a stroke's curve, in samples: 1.5 is halfway from the
// second to the third. The zero Cut is the whole stroke.
type Cut struct{ From, To float32 }

// whole reports whether c is all of a stroke.
func (c Cut) whole() bool { return c.To == 0 }

// validFor reports whether c is a stretch of a stroke of n samples.
func (c Cut) validFor(n int) bool {
	return n >= 2 && c.From >= 0 && c.From < c.To && c.To <= float32(n-1)
}

// eachSeg calls f with each segment a stroke of two samples or more is built
// of, in order: the interval of samples it is in, the interval's subdivision
// it is of, from t0 to t1 of the interval, and the part of it, from k0 to k1
// of 1, that the stroke's Cut leaves.
func (s *Stroke) eachSeg(f func(i int, t0, t1, k0, k1 float32)) {
	from, to := float32(0), float32(len(s.Pts)-1)
	if !s.Cut.whole() {
		from, to = s.Cut.From, s.Cut.To
	}
	for i := int(from); i < len(s.Pts)-1 && float32(i) < to; i++ {
		n := s.subdivisions(s.Pts[i], s.Pts[i+1])
		// Within the interval, where a float32 is finest.
		u0, u1 := (from-float32(i))*float32(n), (to-float32(i))*float32(n)
		for j := range n {
			k0, k1 := max(u0-float32(j), 0), min(u1-float32(j), 1)
			if k0 < k1 {
				f(i, float32(j)/float32(n), float32(j+1)/float32(n), k0, k1)
			}
		}
	}
}

// curveAt is the stroke's curve at t of the interval from sample i.
func (s *Stroke) curveAt(i int, t float32) Point {
	at := func(i int) Point { return s.Pts[min(max(i, 0), len(s.Pts)-1)] }
	if t == 0 {
		return at(i)
	}
	return catmull(at(i-1), at(i), at(i+1), at(i+2), t)
}

func lerpPoint(a, b Point, t float32) Point {
	return Point{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t, a.Pressure + (b.Pressure-a.Pressure)*t}
}

// buildCut is build for a piece: the segments of the whole, those at its
// ends cut short.
func (s *Stroke) buildCut() {
	s.segs, s.lods, s.bounds = s.segs[:0], [lodLevels][]float32{}, emptyRect()
	s.eachSeg(func(i int, t0, t1, k0, k1 float32) {
		p, q := s.curveAt(i, t0), s.curveAt(i, t1)
		a, b := lerpPoint(p, q, k0), lerpPoint(p, q, k1)
		pa, pb := pressureCurve(a.Pressure), pressureCurve(b.Pressure)
		ra, rb := s.radiusAt(pa), s.radiusAt(pb)
		s.segs = append(s.segs, a.X, a.Y, b.X, b.Y, ra, rb, pa, pb)
		s.bounds.addCircle(a.X, a.Y, ra)
		s.bounds.addCircle(b.X, b.Y, rb)
	})
}

// shownPts is the samples of the part of the stroke there is: for a piece,
// its ends and the samples between.
func (s *Stroke) shownPts() []Point {
	if s.Cut.whole() {
		return s.Pts
	}
	at := func(u float32) Point { i := int(u); return s.curveAt(i, u-float32(i)) }
	out := []Point{at(s.Cut.From)}
	for i := int(s.Cut.From) + 1; float32(i) < s.Cut.To; i++ {
		out = append(out, s.Pts[i])
	}
	return append(out, at(s.Cut.To))
}

// piece is the stretch c of the stroke, built.
func (s *Stroke) piece(c Cut) *Stroke {
	// The curve between two samples bends with one more to each side.
	lo := max(int(c.From)-1, 0)
	hi := min(int(math.Ceil(float64(c.To)))+1, len(s.Pts)-1)
	t := &Stroke{Brush: s.Brush, Size: s.Size, Color: s.Color, Flow: s.Flow, Fade: s.Fade, Layer: s.Layer,
		Pts: s.Pts[lo : hi+1 : hi+1], Cut: Cut{c.From - float32(lo), c.To - float32(lo)}, home: s.home, place: s.place}
	if t.place == 0 {
		t.place = s.idx + 1
	}
	t.build()
	return t
}

// erase takes from the stroke what a circle at (x, y) of radius rad touches.
// It returns the pieces left, none shorter than least, and where it took
// any; ok is false if it touches none of it, or the stroke is a fill, which
// has no line to cut.
func (s *Stroke) erase(x, y, rad, least float32) (left []*Stroke, where Rect, ok bool) {
	where = emptyRect()
	if s.Brush == BrushFill || !s.bounds.Intersects(Rect{x - rad, y - rad, x + rad, y + rad}) {
		return nil, where, false
	}
	s.ensure()
	if len(s.Pts) < 2 {
		return nil, s.bounds, s.hit(x, y, rad)
	}
	// Along the line: what is kept, and how long that is.
	var kept []Cut
	var long []float32
	keep := func(u0, u1, l float32, joined bool) {
		if u1 <= u0 {
			return
		}
		if n := len(kept) - 1; joined && n >= 0 {
			kept[n].To = u1
			long[n] += l
			return
		}
		kept, long = append(kept, Cut{u0, u1}), append(long, l)
	}
	n, joined := 0, false
	s.eachSeg(func(i int, t0, t1, k0, k1 float32) {
		g := s.segs[n : n+8]
		n += 8
		// Where in samples f of this segment, as cut, is.
		at := func(f float32) float32 { return float32(i) + t0 + (t1-t0)*(k0+(k1-k0)*f) }
		l := float32(math.Hypot(float64(g[2]-g[0]), float64(g[3]-g[1])))
		f0, f1, hit := underCircle(g, x, y, rad)
		if !hit {
			keep(at(0), at(1), l, joined)
			joined = true
			return
		}
		ok = true
		where.addCircle(g[0], g[1], g[4])
		where.addCircle(g[2], g[3], g[5])
		if f0 > 0 {
			keep(at(0), at(f0), l*f0, joined)
		}
		if joined = f1 < 1; joined {
			keep(at(f1), at(1), l*(1-f1), false)
		}
	})
	if !ok {
		return nil, where, false
	}
	for i, c := range kept {
		c.To = min(c.To, float32(len(s.Pts)-1))
		if long[i] >= least && c.validFor(len(s.Pts)) {
			left = append(left, s.piece(c))
		}
	}
	return left, where, true
}

// underCircle returns the part of the segment g, from f0 to f1 of 1, whose
// round of ink touches the circle at (x, y) of radius rad.
func underCircle(g []float32, x, y, rad float32) (f0, f1 float32, hit bool) {
	ax, ay := float64(g[0]-x), float64(g[1]-y)
	dx, dy := float64(g[2]-g[0]), float64(g[3]-g[1])
	r, dr := float64(rad+g[4]), float64(g[5]-g[4])
	// |a + f·d| ≤ r + f·dr, squared.
	a := dx*dx + dy*dy - dr*dr
	if a <= 1e-12 {
		// It widens faster than it goes on: as wide all along.
		r, dr = float64(rad+max(g[4], g[5])), 0
		a = dx*dx + dy*dy
	}
	b, c := ax*dx+ay*dy-r*dr, ax*ax+ay*ay-r*r
	if a <= 1e-12 {
		return 0, 1, c <= 0
	}
	disc := b*b - a*c
	if disc < 0 {
		return 0, 0, false
	}
	q := math.Sqrt(disc)
	lo, hi := max((-b-q)/a, 0), min((-b+q)/a, 1)
	return float32(lo), float32(hi), lo < hi
}

// --- Erasing with it ---------------------------------------------------------

// erasePartsAt takes from the strokes what the eraser at (x, y), of radius
// rad, touches. While it erases, a stroke holds the pieces left of it, drawn
// in its stead (ordered); finishParts makes them strokes.
func (a *app) erasePartsAt(x, y, rad float32) {
	px := 1 / a.view.Zoom
	for i, st := range a.doc.Strokes {
		if st.deleted || !st.bounds.Intersects(Rect{x - rad, y - rad, x + rad, y + rad}) || !a.onActive(st) {
			continue
		}
		was := st.pieces
		if !st.cutting {
			was = []*Stroke{st}
		}
		var now []*Stroke
		took := false
		for _, pc := range was {
			left, where, ok := pc.erase(x, y, rad, px/2)
			if !ok {
				now = append(now, pc)
				continue
			}
			took = true
			now = append(now, left...)
			a.doc.touchRect(Rect{where.X0 - 2*px, where.Y0 - 2*px, where.X1 + 2*px, where.Y1 + 2*px})
		}
		if !took {
			continue
		}
		if !st.cutting {
			st.cutting = true
			a.erasing = append(a.erasing, i)
		}
		st.pieces = now
	}
}

// finishParts makes the pieces left of the strokes erased from strokes in
// their stead, as one undoable change, or if canceled brings the strokes
// back whole.
func (a *app) finishParts(canceled bool) {
	var old []int
	var pieces []*Stroke
	for _, i := range a.erasing {
		st := a.doc.Strokes[i]
		if !canceled && !st.deleted {
			old = append(old, i)
			pieces = append(pieces, st.pieces...)
		}
		st.cutting, st.pieces = false, nil
		a.doc.touch(st)
	}
	if len(old) > 0 {
		a.doc.Replace(old, pieces)
	}
}

// placed is a stroke and its place among the others.
type placed struct {
	st *Stroke
	at int
}

// placeOf is the place of the stroke at i of all: its own, or that of the
// stroke it was cut from.
func placeOf(st *Stroke, i int) placed {
	if st.place > 0 {
		return placed{st, st.place - 1}
	}
	return placed{st, i}
}

// inPlace puts strokes, in the order they were made, in their places.
func inPlace(ps []placed) {
	less := func(a, b placed) int { return a.at - b.at }
	if !slices.IsSortedFunc(ps, less) {
		slices.SortStableFunc(ps, less)
	}
}
