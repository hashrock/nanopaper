package main

import (
	"encoding/json"
	"math"

	"github.com/egoist/mygo/ui"
)

// A finger has no pressure to tell, so its strokes make one up: from how
// fast it goes (slow is wide and dark, fast thin and light), rising as the
// stroke starts and falling as the finger flicks off. It is kept in the
// samples as a pen's is, so the drawing, its file and the versions before
// know nothing of it. The idea is perfect-freehand's; there the speed is
// how far apart the samples are, here it is told by their times, so that
// the line does not depend on how often the screen samples.
//
// Both tapers are times, not lengths: a flick, going further in the same
// time, tapers long, a slow line hardly at all, and one that stops before
// the finger lifts ends blunt.
//
// A finger's shake is smoothed out as it draws (smooth.go), by as much as is
// set, and trails behind by as much. As the finger lifts the whole stroke is
// known: it is drawn anew along where the finger went, evened with what came
// after each sample as well as before (settle), which trails behind nothing.
//
// Last, the bumps in its edges are smoothed out (smoothEdges), over further
// the wider it is, and over less where it bends, as small letters do.
//
// How much of each is set, on paper to try it on (fingerpad.go).

const (
	fingerRest  = 0.7  // the pressure standing still
	fingerFast  = 0.2  // the least, however fast
	fingerSpeed = 800  // DIPs a second at which it is 1/e of the way from it
	fingerSpan  = 0.04 // seconds the speed is measured over
	fingerEase  = 0.03 // seconds the speed takes to follow
	fingerIn    = 0.06 // seconds the start takes to come to its pressure
	fingerOut   = 0.08 // seconds the end takes to leave it
	fingerStill = 1    // DIPs a finger strays standing still
	fingerCrawl = 50   // DIPs a second, the slowest the line trails a finger at
	fingerDot   = 4    // DIPs: a stroke that went no further is a dot
	steadyPress = 0.5  // the pressure of a dot, and of what has none

	// Every line starts slow: taken as it is, that would make each one's
	// head fat. The speed is taken to be fingerHead at first and comes to
	// what it is slowly, over fingerHeadFor seconds.
	fingerHead     = 500
	fingerHeadEase = 0.12
	fingerHeadFor  = 0.15

	settleTime   = 0.028 // seconds about a sample it is evened over
	settleLength = 15    // and DIPs, however fast, further from 100% on
	settleTrim   = 3     // DIPs at each end the finger lands and leaves in
	edgeReach    = 14    // DIPs a line's edges are smoothed over, however thin
	edgeWide     = 0.75  // and of its size, more
	edgeTurn     = 45    // degrees: over as far as a line turns by that it bends
	edgeBend     = 0.45  // of that far its edges are smoothed over there
	edgeSlope    = 0.12  // DIPs that changes by, for each along the line
	cornerReach  = 6     // DIPs to each side a corner is told by
	cornerTurn   = 75    // degrees it turns, at least
)

// fingerFeel is how a finger's lines come out, in percent of the standard:
// all 0 leaves them as the finger goes, even and blunt.
type fingerFeel struct {
	In     float64 `json:"in"`     // how long the start tapers
	Out    float64 `json:"out"`    // how long the end does
	Vary   float64 `json:"vary"`   // how much the speed changes them
	Steady float64 `json:"steady"` // how much the hand's shake is taken out
	Smooth float64 `json:"smooth"` // how much its edges are smoothed
}

const feelMost = 200

var feelStandard = fingerFeel{100, 100, 100, 100, 100}

// UnmarshalJSON leaves what is not told, as by a version before it was, at
// the standard.
func (f *fingerFeel) UnmarshalJSON(b []byte) error {
	type plain fingerFeel
	p := plain(feelStandard)
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*f = fingerFeel(p)
	return nil
}

func (f fingerFeel) valid() bool {
	for _, v := range []float64{f.In, f.Out, f.Vary, f.Steady, f.Smooth} {
		if !(v >= 0 && v <= feelMost) {
			return false
		}
	}
	return true
}

// pressure is the one made up at speed, in DIPs a second.
func (f fingerFeel) pressure(speed float64) float64 {
	p := fingerFast + (fingerRest-fingerFast)*math.Exp(-speed/fingerSpeed)
	return min(max(steadyPress+(p-steadyPress)*f.Vary/100, 0.05), 1)
}

// fingerLine is the pressure made up for the stroke a finger draws.
type fingerLine struct {
	on   bool
	feel fingerFeel
	// trail is where the finger was over the last fingerSpan.
	trail []fingerAt
	speed float64 // DIPs a second, eased
	// still is where it last stood, moved when it last went from there,
	// began when it first did, while going.
	still        ui.Point
	moved, began float64
	going        bool
	// times are when each sample of the stroke was taken.
	times []float64
	// path is where the finger went, in world units, and when.
	path      []Point
	pathTimes []float64
}

type fingerAt struct {
	ui.Point
	t   float64
	far float64 // how far the finger had gone
}

// start starts a stroke at pt, at t seconds, and returns its pressure.
func (f *fingerLine) start(feel fingerFeel, pt ui.Point, t float64) float32 {
	*f = fingerLine{on: true, feel: feel, speed: fingerHead, trail: append(f.trail[:0], fingerAt{pt, t, 0}), still: pt, moved: t, times: append(f.times[:0], t), path: f.path[:0], pathTimes: f.pathTimes[:0]}
	return f.press(t)
}

// press is the pressure at t seconds.
func (f *fingerLine) press(t float64) float32 {
	p := f.feel.pressure(f.speed)
	if in := fingerIn * f.feel.In / 100; in > 0 {
		if !f.going {
			return 0
		}
		p *= taper((t - f.began) / in)
	}
	return float32(p)
}

// smoother is the filter of a stroke that starts at pt, at t seconds.
func (f fingerFeel) smoother(pt ui.Point, t float64) smoother {
	sm := smoother{steady: f.Steady / 100, raw: f.Steady == 0}
	sm.reset(pt, t)
	return sm
}

// next is the pressure at at, where the line is as the finger is at pt at t
// seconds: the line trails behind, and at is where the finger was at the
// time it returns too.
func (f *fingerLine) next(pt, at ui.Point, t float64) (pressure float32, was float64) {
	last := f.trail[len(f.trail)-1]
	t = max(t, last.t)
	f.trail = append(f.trail, fingerAt{pt, t, last.far + dist(last.Point, pt)})
	// Keep one sample from before the span, to measure all of it.
	for len(f.trail) > 2 && f.trail[1].t <= t-fingerSpan {
		f.trail = f.trail[1:]
	}
	if dist(f.still, pt) > fingerStill {
		f.still, f.moved = pt, t
		if !f.going {
			f.going, f.began = true, t
		}
	}
	if f.going {
		from, to := f.trail[0], f.trail[len(f.trail)-1]
		v := (to.far - from.far) / max(to.t-from.t, smoothMinDT)
		ease := fingerEase + (fingerHeadEase-fingerEase)*max(0, 1-(t-f.began)/fingerHeadFor)
		f.speed += (1 - math.Exp(-(t-last.t)/ease)) * (v - f.speed)
	}
	was = max(t-dist(pt, at)/max(f.speed, fingerCrawl), f.times[len(f.times)-1])
	return f.press(was), was
}

// sampled notes the time of the samples st got since.
func (f *fingerLine) sampled(st *Stroke, t float64) {
	for len(f.times) < len(st.Pts) {
		f.times = append(f.times, t)
	}
}

// finish tapers the end of st, let go at t seconds in a view at zoom, and
// evens it.
func (f *fingerLine) finish(st *Stroke, t float64, zoom float32) {
	f.on = false
	if !f.going || f.trail[len(f.trail)-1].far < fingerDot {
		for i := range st.Pts {
			st.Pts[i].Pressure = steadyPress
		}
		return
	}
	// The last sample is where the finger already was when it last moved.
	f.sampled(st, f.moved)
	if f.feel.Steady > 0 {
		f.retrace(st, zoom)
	}
	if f.feel.Smooth > 0 {
		smoothEdges(st, f.feel.edgeSpan(st.Size, zoom), cornerReach/zoom)
	}
	if out := min(fingerOut*f.feel.Out/100, (t-f.times[0])/2); out > 0 {
		for i := len(st.Pts) - 1; i >= 0 && t-f.times[i] < out; i-- {
			st.Pts[i].Pressure *= float32(taper((t - f.times[i]) / out))
		}
	}
}

// retrace draws st anew along where the finger went, evened, with the
// pressures it had. The filter it was drawn with trailed behind, which cut
// its bends short.
func (f *fingerLine) retrace(st *Stroke, zoom float32) {
	last := st.Pts[len(st.Pts)-1]
	f.went(last.X, last.Y, f.moved)
	k := f.feel.Steady / 100
	path, times := trimEnds(f.path, f.pathTimes, settleTrim/zoom)
	settle(path, times, settleTime*math.Pow(k, 1.5), max(1, k), zoom)
	was, wasAt := append([]Point(nil), st.Pts...), append([]float64(nil), f.times...)
	st.Pts, f.times = st.Pts[:0], f.times[:0]
	i := 0
	for n, p := range path {
		t := times[n]
		for i < len(was)-1 && wasAt[i+1] <= t {
			i++
		}
		pr := was[i].Pressure
		if i < len(was)-1 && t > wasAt[i] {
			pr += (was[i+1].Pressure - pr) * float32((t-wasAt[i])/(wasAt[i+1]-wasAt[i]))
		}
		if n == 0 {
			st.Pts = append(st.Pts, Point{p.X, p.Y, pr})
		} else {
			st.addSample(p.X, p.Y, pr, zoom)
		}
		f.sampled(st, t)
	}
}

// went notes that the finger was at (x, y), in world units, at t seconds.
func (f *fingerLine) went(x, y float32, t float64) {
	if n := len(f.pathTimes); n > 0 {
		t = max(t, f.pathTimes[n-1])
	}
	f.path, f.pathTimes = append(f.path, Point{X: x, Y: y}), append(f.pathTimes, t)
}

// trimEnds takes out the samples within d of the first and of the last,
// where a finger landing and leaving rolls about, but not those two; and
// none of a stroke hardly longer.
func trimEnds(pts []Point, times []float64, d float32) ([]Point, []float64) {
	n := len(pts)
	i, j := 1, n-2
	for i < n && gap(pts[0], pts[i]) < d {
		i++
	}
	for j >= 0 && gap(pts[n-1], pts[j]) < d {
		j--
	}
	if i > j || gap(pts[i], pts[j]) < 2*d {
		return pts, times
	}
	keep := func(k int) bool { return k == 0 || k == n-1 || k >= i && k <= j }
	m := 0
	for k := range n {
		if keep(k) {
			pts[m], times[m] = pts[k], times[k]
			m++
		}
	}
	return pts[:m], times[:m]
}

func gap(a, b Point) float32 {
	return float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
}

// settle evens the samples pts taken at times: each comes to the mean of
// those about it, weighed by how near they are in time, over span seconds,
// and in place, over wide times settleLength. The ends and the corners stay, and nothing is evened across
// a corner. A mean alone would shrink a small loop; what it took away is
// evened and put back, which gives back its bends but not the tremor.
func settle(pts []Point, times []float64, span, wide float64, zoom float32) {
	type vec struct{ x, y float64 }
	n := len(pts)
	src, far := make([]vec, n), make([]float64, n)
	for i, p := range pts {
		src[i] = vec{float64(p.X), float64(p.Y)}
		if i > 0 {
			far[i] = far[i-1] + float64(gap(pts[i-1], p)*zoom)
		}
	}
	// even is the mean about each of vs, between from and to, which stay.
	even := func(vs, out []vec, from, to int) {
		for i := from; i <= to; i++ {
			sum, w := vs[i], 1.0
			// As many to each side, so that none is pulled to one.
			for k := 1; i-k >= from && i+k <= to; k++ {
				a := math.Hypot((times[i]-times[i-k])/span, (far[i]-far[i-k])/(settleLength*wide))
				b := math.Hypot((times[i+k]-times[i])/span, (far[i+k]-far[i])/(settleLength*wide))
				if min(a, b) > 3 {
					break
				}
				g := math.Exp(-(a*a + b*b) / 4)
				sum.x += g * (vs[i-k].x + vs[i+k].x)
				sum.y += g * (vs[i-k].y + vs[i+k].y)
				w += 2 * g
			}
			out[i] = vec{sum.x / w, sum.y / w}
		}
	}
	once, rest, back := make([]vec, n), make([]vec, n), make([]vec, n)
	from := 0
	for _, to := range append(corners(pts, cornerReach*float32(wide)/zoom), n-1) {
		even(src, once, from, to)
		for i := from; i <= to; i++ {
			rest[i] = vec{src[i].x - once[i].x, src[i].y - once[i].y}
		}
		even(rest, back, from, to)
		for i := from + 1; i < to; i++ {
			pts[i].X, pts[i].Y = float32(once[i].x+back[i].x), float32(once[i].y+back[i].y)
		}
		from = to
	}
}

// edgeSpan is how far the edges of a stroke of size are smoothed over, in
// world units.
func (f fingerFeel) edgeSpan(size, zoom float32) float32 {
	return (edgeReach/zoom + edgeWide*size) * float32(f.Smooth/100)
}

// smoothEdges evens where st goes and how wide it is along its length, over
// span: what is much smaller than that goes from its edges. The ends and the
// corners stay, told by reach to each side, and what a bend loses
// comes back, as in settle. Where it bends within span, as a small letter
// does, it is less, for the bend is meant.
func smoothEdges(st *Stroke, span, reach float32) {
	n := len(st.Pts)
	far := make([]float64, n)
	for i := 1; i < n; i++ {
		far[i] = far[i-1] + float64(gap(st.Pts[i-1], st.Pts[i]))
	}
	spans := make([]float64, n)
	for i := range spans {
		// As far as it goes nearly straight, looking further and further.
		r := reach
		for r*edgeBend < span && turnAt(st.Pts, i, r) < edgeTurn {
			r *= 1.25
		}
		spans[i] = float64(min(r*edgeBend, span))
	}
	// Changing little by little along the line, or it would jump.
	for i := 1; i < n; i++ {
		spans[i] = min(spans[i], spans[i-1]+(far[i]-far[i-1])*edgeSlope)
	}
	for i := n - 2; i >= 0; i-- {
		spans[i] = min(spans[i], spans[i+1]+(far[i+1]-far[i])*edgeSlope)
	}
	type vec [3]float64
	even := func(vs, out []vec, from, to int) {
		for i := from; i <= to; i++ {
			// Less towards the ends, which stay.
			s := min(spans[i], (far[i]-far[from])/3, (far[to]-far[i])/3)
			if s <= 0 {
				out[i] = vs[i]
				continue
			}
			var sum vec
			var w float64
			add := func(j int) bool {
				d := (far[j] - far[i]) / s
				if math.Abs(d) > 3 {
					return false
				}
				// By the length it stands for, however close the samples.
				g := math.Exp(-d*d/2) * (far[min(j+1, to)] - far[max(j-1, from)])
				for c := range sum {
					sum[c] += g * vs[j][c]
				}
				w += g
				return true
			}
			for j := i; j >= from && add(j); j-- {
			}
			for j := i + 1; j <= to && add(j); j++ {
			}
			if w <= 0 {
				out[i] = vs[i]
				continue
			}
			for c := range sum {
				out[i][c] = sum[c] / w
			}
		}
	}
	src, once, rest, back := make([]vec, n), make([]vec, n), make([]vec, n), make([]vec, n)
	for i, p := range st.Pts {
		src[i] = vec{float64(p.X), float64(p.Y), float64(p.Pressure)}
	}
	from := 0
	for _, to := range append(corners(st.Pts, reach), n-1) {
		even(src, once, from, to)
		for i := from; i <= to; i++ {
			for c := range rest[i] {
				rest[i][c] = src[i][c] - once[i][c]
			}
		}
		even(rest, back, from, to)
		for i := from + 1; i < to; i++ {
			st.Pts[i] = Point{float32(once[i][0] + back[i][0]), float32(once[i][1] + back[i][1]),
				float32(min(max(once[i][2]+back[i][2], 0), 1))}
		}
		from = to
	}
}

// corners are the samples where the line turns sharply, told by reach to
// each side.
func corners(pts []Point, reach float32) []int {
	var at []int
	best, last := 0.0, -1
	for i := 1; i < len(pts)-1; i++ {
		turn := turnAt(pts, i, reach)
		if turn < cornerTurn {
			continue
		}
		if last >= 0 && gap(pts[last], pts[i]) < reach {
			// The same corner: where it turns most.
			if turn > best {
				at[len(at)-1], best, last = i, turn, i
			}
			continue
		}
		at, best, last = append(at, i), turn, i
	}
	return at
}

// turnAt is how many degrees the line turns at i, from reach before it to
// reach after.
func turnAt(pts []Point, i int, reach float32) float64 {
	if i == 0 || i == len(pts)-1 {
		return 0
	}
	a, b := i-1, i+1
	for a > 0 && gap(pts[a], pts[i]) < reach {
		a--
	}
	for b < len(pts)-1 && gap(pts[b], pts[i]) < reach {
		b++
	}
	ux, uy := float64(pts[i].X-pts[a].X), float64(pts[i].Y-pts[a].Y)
	vx, vy := float64(pts[b].X-pts[i].X), float64(pts[b].Y-pts[i].Y)
	return math.Abs(math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)) * 180 / math.Pi
}

// taper goes from 0 at 0 to 1 at 1, smoothly.
func taper(x float64) float64 {
	x = min(max(x, 0), 1)
	return x * x * (3 - 2*x)
}

func dist(a, b ui.Point) float64 {
	return math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
}

// trace makes st of where a finger was, as if it drew it at a zoom of 1:
// lifted at up seconds, or still down while that is 0.
func (f fingerFeel) trace(st *Stroke, at []fingerAt, up float64) {
	var l fingerLine
	st.Pts = []Point{{at[0].X, at[0].Y, l.start(f, at[0].Point, at[0].t)}}
	sm := f.smoother(at[0].Point, at[0].t)
	l.went(at[0].X, at[0].Y, at[0].t)
	for _, p := range at[1:] {
		q := sm.next(p.Point, p.t)
		pr, was := l.next(p.Point, q, p.t)
		st.addSample(q.X, q.Y, pr, 1)
		l.sampled(st, was)
		l.went(p.X, p.Y, p.t)
	}
	if up > 0 {
		if n := len(st.Pts); n > 1 {
			q := at[len(at)-1]
			st.addSample(q.X, q.Y, st.Pts[n-1].Pressure, 1)
		}
		l.finish(st, up, 1)
	}
}

// fingerBegin starts what a finger draws at pt.
func (a *app) fingerBegin(pt ui.Point) {
	a.begin(pt, steadyPress)
	if a.cur != nil {
		feel := a.feelNow()
		a.smooth = feel.smoother(pt, a.now())
		a.cur.Pts[0].Pressure = a.finger.start(feel, pt, a.now())
		a.finger.went(a.cur.Pts[0].X, a.cur.Pts[0].Y, a.now())
		a.cur.grow()
	}
}

// fingerMove goes on with it to pt.
func (a *app) fingerMove(pt ui.Point) {
	if a.cur == nil || !a.finger.on {
		a.move(pt, steadyPress)
		return
	}
	at := a.smooth.next(pt, a.now())
	pr, was := a.finger.next(pt, at, a.now())
	a.addSample(at, pr)
	a.finger.sampled(a.cur, was)
	x, y := a.view.ToWorld(pt.X, pt.Y)
	a.finger.went(x, y, a.now())
	a.canvas.Repaint()
}
