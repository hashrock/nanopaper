package main

import (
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
// As the finger lifts the whole stroke is known, and is evened with what
// came after each sample as well as before (settle), which no filter can as
// it is drawn without trailing behind.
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
	fingerDot   = 4    // DIPs: a stroke that went no further is a dot
	steadyPress = 0.5  // the pressure of a dot, and of what has none

	// Every line starts slow: taken as it is, that would make each one's
	// head fat. The speed is taken to be fingerHead at first and comes to
	// what it is slowly, over fingerHeadFor seconds.
	fingerHead     = 500
	fingerHeadEase = 0.12
	fingerHeadFor  = 0.15

	settleTime   = 0.025 // seconds about a sample it is evened over
	settleLength = 15    // and DIPs, however fast
	settleTrim   = 3     // DIPs at each end the finger lands and leaves in
	cornerReach  = 6     // DIPs to each side a corner is told by
	cornerTurn   = 75    // degrees it turns, at least
)

// fingerFeel is how a finger's lines come out, in percent of the standard:
// all 0 leaves them as the finger draws, even and blunt.
type fingerFeel struct {
	In     float64 `json:"in"`     // how long the start tapers
	Out    float64 `json:"out"`    // how long the end does
	Vary   float64 `json:"vary"`   // how much the speed changes them
	Steady float64 `json:"steady"` // how much they are evened once drawn
}

const feelMost = 200

var feelStandard = fingerFeel{100, 100, 100, 100}

func (f fingerFeel) valid() bool {
	for _, v := range []float64{f.In, f.Out, f.Vary, f.Steady} {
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
}

type fingerAt struct {
	ui.Point
	t   float64
	far float64 // how far the finger had gone
}

// start starts a stroke at pt, at t seconds, and returns its pressure.
func (f *fingerLine) start(feel fingerFeel, pt ui.Point, t float64) float32 {
	*f = fingerLine{on: true, feel: feel, speed: fingerHead, trail: append(f.trail[:0], fingerAt{pt, t, 0}), still: pt, moved: t, times: append(f.times[:0], t)}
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

// next is the pressure at pt, where the finger is at t seconds.
func (f *fingerLine) next(pt ui.Point, t float64) float32 {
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
	return f.press(t)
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
	if out := min(fingerOut*f.feel.Out/100, (t-f.times[0])/2); out > 0 {
		for i := len(st.Pts) - 1; i >= 0 && t-f.times[i] < out; i-- {
			st.Pts[i].Pressure *= float32(taper((t - f.times[i]) / out))
		}
	}
	if f.feel.Steady > 0 {
		st.Pts, f.times = trimEnds(st.Pts, f.times, settleTrim/zoom)
		settle(st.Pts, f.times, settleTime*f.feel.Steady/100, zoom)
	}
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
// and in place. The ends and the corners stay, and nothing is evened across
// a corner. A mean alone would shrink a small loop; what it took away is
// evened and put back, which gives back its bends but not the tremor.
func settle(pts []Point, times []float64, span float64, zoom float32) {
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
				a := math.Hypot((times[i]-times[i-k])/span, (far[i]-far[i-k])/settleLength)
				b := math.Hypot((times[i+k]-times[i])/span, (far[i+k]-far[i])/settleLength)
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
	for _, to := range append(corners(pts, zoom), n-1) {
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

// corners are the samples where the line turns sharply.
func corners(pts []Point, zoom float32) []int {
	reach := cornerReach / zoom
	var at []int
	best, last := 0.0, -1
	for i := 1; i < len(pts)-1; i++ {
		a, b := i-1, i+1
		for a > 0 && gap(pts[a], pts[i]) < reach {
			a--
		}
		for b < len(pts)-1 && gap(pts[b], pts[i]) < reach {
			b++
		}
		ux, uy := float64(pts[i].X-pts[a].X), float64(pts[i].Y-pts[a].Y)
		vx, vy := float64(pts[b].X-pts[i].X), float64(pts[b].Y-pts[i].Y)
		turn := math.Abs(math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)) * 180 / math.Pi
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
	var sm smoother
	var l fingerLine
	st.Pts = []Point{{at[0].X, at[0].Y, l.start(f, at[0].Point, at[0].t)}}
	sm.reset(at[0].Point, at[0].t)
	for _, p := range at[1:] {
		pr, q := l.next(p.Point, p.t), sm.next(p.Point, p.t)
		st.addSample(q.X, q.Y, pr, 1)
		l.sampled(st, p.t)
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
		a.cur.Pts[0].Pressure = a.finger.start(a.feelNow(), pt, a.now())
		a.cur.grow()
	}
}

// fingerMove goes on with it to pt.
func (a *app) fingerMove(pt ui.Point) {
	if a.cur == nil || !a.finger.on {
		a.move(pt, steadyPress)
		return
	}
	a.move(pt, a.finger.next(pt, a.now()))
	a.finger.sampled(a.cur, a.now())
}
