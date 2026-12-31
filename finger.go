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
)

// fingerLine is the pressure made up for the stroke a finger draws.
type fingerLine struct {
	on bool
	// trail is where the finger was over the last fingerSpan.
	trail []fingerAt
	speed float64 // DIPs a second, eased
	// still is where it last stood, moved when it last went from there,
	// began when it first did, 0 until then.
	still        ui.Point
	moved, began float64
	// times are when each sample of the stroke was taken.
	times []float64
}

type fingerAt struct {
	ui.Point
	t   float64
	far float64 // how far the finger had gone
}

// start starts a stroke at pt, at t seconds.
func (f *fingerLine) start(pt ui.Point, t float64) {
	*f = fingerLine{on: true, trail: append(f.trail[:0], fingerAt{pt, t, 0}), still: pt, moved: t, times: append(f.times[:0], t)}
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
		if f.began == 0 {
			f.began = t
		}
	}
	from, to := f.trail[0], f.trail[len(f.trail)-1]
	v := (to.far - from.far) / max(to.t-from.t, smoothMinDT)
	f.speed += (1 - math.Exp(-(t-last.t)/fingerEase)) * (v - f.speed)

	p := fingerFast + (fingerRest-fingerFast)*math.Exp(-f.speed/fingerSpeed)
	if f.began == 0 {
		return 0
	}
	return float32(p * taper((t-f.began)/fingerIn))
}

// sampled notes the time of the samples st got since.
func (f *fingerLine) sampled(st *Stroke, t float64) {
	for len(f.times) < len(st.Pts) {
		f.times = append(f.times, t)
	}
}

// finish tapers the end of st, let go at t seconds.
func (f *fingerLine) finish(st *Stroke, t float64) {
	f.on = false
	if f.began == 0 || f.trail[len(f.trail)-1].far < fingerDot {
		for i := range st.Pts {
			st.Pts[i].Pressure = steadyPress
		}
		return
	}
	// The last sample is where the finger already was when it last moved.
	f.sampled(st, f.moved)
	out := min(fingerOut, (t-f.times[0])/2)
	if out <= 0 {
		return
	}
	for i := len(st.Pts) - 1; i >= 0 && t-f.times[i] < out; i-- {
		st.Pts[i].Pressure *= float32(taper((t - f.times[i]) / out))
	}
}

// taper goes from 0 at 0 to 1 at 1, smoothly.
func taper(x float64) float64 {
	x = min(max(x, 0), 1)
	return x * x * (3 - 2*x)
}

func dist(a, b ui.Point) float64 {
	return math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
}

// fingerBegin starts what a finger draws at pt.
func (a *app) fingerBegin(pt ui.Point) {
	a.begin(pt, steadyPress)
	if a.cur != nil && a.fingerVary.Peek() {
		a.finger.start(pt, a.now())
		a.cur.Pts[0].Pressure = 0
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
