package main

import (
	"bytes"
	"encoding/gob"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Brush is how a stroke is drawn.
type Brush uint8

const (
	BrushPencil Brush = 0
	BrushInk    Brush = 1
)

// Point is an input sample in world coordinates.
type Point struct {
	X, Y     float32
	Pressure float32
}

// Rect is an axis-aligned box in world coordinates.
type Rect struct{ X0, Y0, X1, Y1 float32 }

func (r Rect) Intersects(o Rect) bool {
	return r.X0 <= o.X1 && o.X0 <= r.X1 && r.Y0 <= o.Y1 && o.Y0 <= r.Y1
}

func emptyRect() Rect {
	inf := float32(math.Inf(1))
	return Rect{inf, inf, -inf, -inf}
}

func (r *Rect) addCircle(x, y, rad float32) {
	r.X0 = min(r.X0, x-rad)
	r.Y0 = min(r.Y0, y-rad)
	r.X1 = max(r.X1, x+rad)
	r.Y1 = max(r.Y1, y+rad)
}

// Stroke is one stroke of the drawing: the input samples are the document;
// the segments are derived from them and cached for drawing.
type Stroke struct {
	Brush Brush
	// Size is the radius at full pressure, in world units.
	Size  float32
	Color [3]float32
	Flow  float32
	Pts   []Point

	deleted bool
	bounds  Rect
	// segs holds 8 floats per segment: ax ay bx by r0 r1 p0 p1.
	segs []float32
}

// pressureCurve shapes raw pressure for a natural feel.
func pressureCurve(p float32) float32 {
	p = min(max(p, 0), 1)
	return float32(math.Pow(float64(p), 0.85))
}

func (s *Stroke) radiusAt(p float32) float32 {
	switch s.Brush {
	case BrushInk:
		return s.Size * (0.15 + 0.85*p)
	default:
		return s.Size * (0.45 + 0.55*p)
	}
}

// build derives the drawing segments from the samples: a Catmull-Rom curve
// through them, subdivided so curves stay round at any zoom.
func (s *Stroke) build() {
	s.segs = s.segs[:0]
	s.bounds = emptyRect()
	pts := s.Pts
	n := len(pts)
	if n == 0 {
		return
	}
	emit := func(a, b Point) {
		pa, pb := pressureCurve(a.Pressure), pressureCurve(b.Pressure)
		ra, rb := s.radiusAt(pa), s.radiusAt(pb)
		s.segs = append(s.segs, a.X, a.Y, b.X, b.Y, ra, rb, pa, pb)
		s.bounds.addCircle(a.X, a.Y, ra)
		s.bounds.addCircle(b.X, b.Y, rb)
	}
	if n == 1 {
		emit(pts[0], pts[0])
		return
	}
	at := func(i int) Point { return pts[min(max(i, 0), n-1)] }
	for i := 0; i < n-1; i++ {
		p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
		dx, dy := p2.X-p1.X, p2.Y-p1.Y
		dist := float32(math.Hypot(float64(dx), float64(dy)))
		// Subdivide by length relative to the stroke's size.
		step := max(s.Size*0.6, 1.5)
		k := int(math.Ceil(float64(dist / step)))
		k = min(max(k, 1), 24)
		prev := p1
		for j := 1; j <= k; j++ {
			t := float32(j) / float32(k)
			cur := catmull(p0, p1, p2, p3, t)
			emit(prev, cur)
			prev = cur
		}
	}
}

func catmull(p0, p1, p2, p3 Point, t float32) Point {
	t2, t3 := t*t, t*t*t
	f := func(a, b, c, d float32) float32 {
		return 0.5 * (2*b + (-a+c)*t + (2*a-5*b+4*c-d)*t2 + (-a+3*b-3*c+d)*t3)
	}
	return Point{
		X:        f(p0.X, p1.X, p2.X, p3.X),
		Y:        f(p0.Y, p1.Y, p2.Y, p3.Y),
		Pressure: p1.Pressure + (p2.Pressure-p1.Pressure)*t,
	}
}

// hit reports whether a circle at (x, y) of radius rad touches the stroke.
func (s *Stroke) hit(x, y, rad float32) bool {
	if !s.bounds.Intersects(Rect{x - rad, y - rad, x + rad, y + rad}) {
		return false
	}
	for i := 0; i+8 <= len(s.segs); i += 8 {
		g := s.segs[i : i+8]
		r := max(g[4], g[5])
		if distSeg(x, y, g[0], g[1], g[2], g[3]) <= rad+r {
			return true
		}
	}
	return false
}

func distSeg(px, py, ax, ay, bx, by float32) float32 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	t := float32(0)
	if l2 > 0 {
		t = min(max(((px-ax)*dx+(py-ay)*dy)/l2, 0), 1)
	}
	ex, ey := ax+dx*t-px, ay+dy*t-py
	return float32(math.Sqrt(float64(ex*ex + ey*ey)))
}

// action is one undoable change: strokes added and strokes erased, by
// index into Document.Strokes.
type action struct {
	added  []int
	erased []int
}

// Document is the drawing: strokes in order, with undo history.
type Document struct {
	Strokes []*Stroke
	undo    []action
	redo    []action
	// version changes whenever what is drawn changes.
	version int
}

func (d *Document) changed() { d.version++ }

func (d *Document) Add(s *Stroke) {
	s.build()
	d.Strokes = append(d.Strokes, s)
	d.push(action{added: []int{len(d.Strokes) - 1}})
	d.changed()
}

// Erase removes the strokes in idx as one undoable action.
func (d *Document) Erase(idx []int) {
	if len(idx) == 0 {
		return
	}
	d.push(action{erased: idx})
}

func (d *Document) push(a action) {
	d.undo = append(d.undo, a)
	d.redo = d.redo[:0]
}

func (d *Document) apply(a action, forward bool) {
	for _, i := range a.added {
		d.Strokes[i].deleted = !forward
	}
	for _, i := range a.erased {
		d.Strokes[i].deleted = forward
	}
	d.changed()
}

func (d *Document) Undo() bool {
	if len(d.undo) == 0 {
		return false
	}
	a := d.undo[len(d.undo)-1]
	d.undo = d.undo[:len(d.undo)-1]
	d.apply(a, false)
	d.redo = append(d.redo, a)
	return true
}

func (d *Document) Redo() bool {
	if len(d.redo) == 0 {
		return false
	}
	a := d.redo[len(d.redo)-1]
	d.redo = d.redo[:len(d.redo)-1]
	d.apply(a, true)
	d.undo = append(d.undo, a)
	return true
}

// Clear erases everything, undoably.
func (d *Document) Clear() {
	var idx []int
	for i, s := range d.Strokes {
		if !s.deleted {
			idx = append(idx, i)
			s.deleted = true
		}
	}
	if len(idx) > 0 {
		d.Erase(idx)
		d.changed()
	}
}

// --- Saving -------------------------------------------------------------

type savedStroke struct {
	Brush Brush
	Size  float32
	Color [3]float32
	Flow  float32
	Pts   []Point
}

type savedDoc struct {
	Version int
	Strokes []savedStroke
	View    [3]float32
}

// saver writes snapshots to disk on a goroutine, the latest one winning.
type saver struct {
	path string
	mu   sync.Mutex
	next *savedDoc
	wake chan struct{}
}

func newSaver(path string) *saver {
	sv := &saver{path: path, wake: make(chan struct{}, 1)}
	go sv.loop()
	return sv
}

// Snapshot captures the live strokes; their samples never change once
// committed, so they are shared, not copied.
func (d *Document) Snapshot(view [3]float32) *savedDoc {
	out := &savedDoc{Version: 1, View: view}
	for _, s := range d.Strokes {
		if s.deleted {
			continue
		}
		out.Strokes = append(out.Strokes, savedStroke{s.Brush, s.Size, s.Color, s.Flow, s.Pts})
	}
	return out
}

func (sv *saver) Save(doc *savedDoc) {
	if sv == nil {
		return
	}
	sv.mu.Lock()
	sv.next = doc
	sv.mu.Unlock()
	select {
	case sv.wake <- struct{}{}:
	default:
	}
}

func (sv *saver) loop() {
	for range sv.wake {
		// Coalesce bursts of changes.
		time.Sleep(500 * time.Millisecond)
		sv.mu.Lock()
		doc := sv.next
		sv.next = nil
		sv.mu.Unlock()
		if doc == nil {
			continue
		}
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(doc); err != nil {
			continue
		}
		tmp := sv.path + ".tmp"
		if err := os.MkdirAll(filepath.Dir(sv.path), 0o755); err != nil {
			continue
		}
		if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err == nil {
			os.Rename(tmp, sv.path)
		}
	}
}

func load(path string) (*Document, [3]float32, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, [3]float32{}, false
	}
	var sd savedDoc
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&sd); err != nil {
		return nil, [3]float32{}, false
	}
	d := &Document{}
	for _, ss := range sd.Strokes {
		s := &Stroke{Brush: ss.Brush, Size: ss.Size, Color: ss.Color, Flow: ss.Flow, Pts: ss.Pts}
		s.build()
		d.Strokes = append(d.Strokes, s)
	}
	return d, sd.View, true
}
