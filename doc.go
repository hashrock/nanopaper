package main

import (
	"math"
)

// Brush is how a stroke is drawn.
type Brush uint8

const (
	BrushPencil Brush = 0
	BrushInk    Brush = 1
	// BrushPencilSmooth is a pencil without the paper's grain: as dark
	// with the pressure, but even.
	BrushPencilSmooth Brush = 2
	// BrushFill is a shape filled (fill.go): its samples are its corners.
	BrushFill Brush = 3
	// BrushPencilFaint and BrushPencilSmoothFaint are the two pencils as
	// they draw now, down to next to nothing at the lightest touch. Those
	// above stop at about a quarter dark, and are kept for the strokes drawn
	// with them.
	BrushPencilFaint       Brush = 4
	BrushPencilSmoothFaint Brush = 5
)

// pencil reports whether b is a pencil, and whether it is one without the
// grain and one that goes faint.
func (b Brush) pencil() (is, smooth, faint bool) {
	switch b {
	case BrushPencil:
		return true, false, false
	case BrushPencilSmooth:
		return true, true, false
	case BrushPencilFaint:
		return true, false, true
	case BrushPencilSmoothFaint:
		return true, true, true
	}
	return false, false, false
}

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
	// Fade is how much of it its opacity takes away, of 1 (opacity.go).
	Fade float32
	Pts  []Point
	// Layer is the ID of the layer it is on (layers.go).
	Layer int
	// Cut is the part of the curve through Pts it is, for a piece left of a
	// stroke erased in part (cut.go).
	Cut Cut
	// place, unless 0, is one more than the index in Document.Strokes of the
	// stroke it was cut from: it draws where that one did.
	place int
	// cutting says the eraser is taking parts of it, pieces being what is
	// left, drawn in its stead.
	cutting bool
	pieces  []*Stroke

	deleted bool
	bounds  Rect
	// segs holds 8 floats per segment: ax ay bx by r0 r1 p0 p1.
	segs []float32
	// lods are segs merged coarser and coarser for drawing far out
	// (level), made as they are first needed.
	lods [lodLevels][]float32
	// live is kept while the stroke is drawn (grow).
	live *liveBuild
	// idx is where it is in Document.Strokes.
	idx int
	// hidden keeps it out of the cache's tiles while it is moved (and
	// drawn moving each frame).
	hidden bool
	// home is the page it was in when a page last moved with its drawing
	// (pageOf), none if zero; not saved.
	home Board
	// unbuilt says segs are not made yet, and bounds hold every point the
	// curve can pass (ensure): strokes loaded are built as they are first
	// needed, mostly as they come into view.
	unbuilt bool
}

// ensure builds a stroke loaded but not built yet.
func (s *Stroke) ensure() {
	if s.unbuilt {
		s.unbuilt = false
		s.build()
	}
}

// roughBounds sets bounds to hold the stroke however it is built: its
// samples grown by its widest radius and by how far a Catmull-Rom curve
// can bulge out of them (a quarter of the longest step), for a stroke
// not built yet.
func (s *Stroke) roughBounds() {
	b := emptyRect()
	var step float32
	for i, p := range s.Pts {
		b.addCircle(p.X, p.Y, 0)
		if i > 0 {
			q := s.Pts[i-1]
			step = max(step, abs32(p.X-q.X)+abs32(p.Y-q.Y))
		}
	}
	m := s.Size + step/4 + 1
	s.bounds = Rect{b.X0 - m, b.Y0 - m, b.X1 + m, b.Y1 + m}
}

// The levels of detail: level k merges segments to chords of at least
// lodWorld·4^k world units.
const (
	lodLevels = 4
	lodWorld  = 4
)

// level returns the stroke's segments merged as coarse as a view of px
// device pixels per world unit allows: chords of at most maxPx pixels.
func (s *Stroke) level(px, maxPx float32) []float32 {
	s.ensure()
	segs := s.segs
	thr := float32(lodWorld)
	for k := 0; k < lodLevels && thr*px <= maxPx; k++ {
		if s.lods[k] == nil {
			// Straying from the curve by at most thr/16: a sixteenth of
			// maxPx where this level is used.
			s.lods[k] = mergeSegs(segs, thr, thr/16)
		}
		segs = s.lods[k]
		thr *= 4
	}
	return segs
}

// mergeSegs merges consecutive segments into chords at least min long
// (but the last, and at corners), none straying from the points it
// replaces by more than tol.
func mergeSegs(src []float32, min, tol float32) []float32 {
	out := make([]float32, 0, len(src)/4+8)
	for i := 0; i+8 <= len(src); {
		j, bx, by, r1, p1 := mergeRun(src, i, min*min, tol)
		g := src[i : i+8]
		out = append(out, g[0], g[1], bx, by, g[4], r1, g[6], p1)
		i = j
	}
	return out
}

// mergeRun merges the segments from src[i:] while the chord is shorter
// than √min2 and every point it passes stays within tol of it. It returns
// where the next run starts and the chord's end, with its radius (the
// widest of the run) and pressure.
func mergeRun(src []float32, i int, min2, tol float32) (next int, bx, by, r1, p1 float32) {
	ax, ay := src[i], src[i+1]
	bx, by, r1, p1 = src[i+2], src[i+3], src[i+5], src[i+7]
	j := i + 8
	for (bx-ax)*(bx-ax)+(by-ay)*(by-ay) < min2 && j+8 <= len(src) {
		h := src[j : j+8]
		cx, cy := h[2], h[3]
		// Every point the longer chord would pass: the ends of the
		// segments from i to j.
		dx, dy := cx-ax, cy-ay
		l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
		ok := true
		for k := i + 8; k <= j; k += 8 {
			qx, qy := src[k], src[k+1]
			var d float32
			if l > 1e-6 {
				d = abs32((qx-ax)*dy-(qy-ay)*dx) / l
			} else {
				d = float32(math.Hypot(float64(qx-ax), float64(qy-ay)))
			}
			if d > tol {
				ok = false
				break
			}
		}
		if !ok {
			break
		}
		bx, by, r1, p1 = cx, cy, max(r1, h[5]), h[7]
		j += 8
	}
	return j, bx, by, r1, p1
}

// pressureCurve shapes raw pressure for a natural feel.
func pressureCurve(p float32) float32 {
	x := min(max(p, 0), 1) * (curveSteps - 1)
	i := min(int(x), curveSteps-2)
	f := x - float32(i)
	return pressureTable[i] + (pressureTable[i+1]-pressureTable[i])*f
}

// pressureTable is p^0.85 at curveSteps pressures from 0 to 1, between
// which pressureCurve interpolates: math.Pow for every sample of every
// stroke is most of building them.
const curveSteps = 257

var pressureTable = func() (t [curveSteps]float32) {
	for i := range t {
		t[i] = float32(math.Pow(float64(i)/(curveSteps-1), 0.85))
	}
	return t
}()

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
	s.live = nil
	if s.Brush == BrushFill {
		s.buildFill()
		return
	}
	if !s.Cut.whole() {
		s.buildCut()
		return
	}
	s.buildFrom(0)
}

// liveBuild is what a stroke being drawn keeps to build only its end anew
// as samples arrive (grow): the end of each interval's segments in segs,
// and the bounds of the segments up to it.
type liveBuild struct {
	ends   []int
	bounds []Rect
	n      int // samples at the last build
}

// grow builds the segments of a stroke being drawn after samples were
// added or its last one changed: the intervals that reach its last three
// samples, as the curve through each depends on the samples about it.
func (s *Stroke) grow() {
	if s.live == nil {
		s.live = &liveBuild{}
		s.buildFrom(0)
		return
	}
	from := max(0, min(s.live.n, len(s.Pts))-3)
	s.buildFrom(from)
}

// buildFrom builds the segments of intervals from the one starting at
// sample from on, keeping those before.
func (s *Stroke) buildFrom(from int) {
	pts := s.Pts
	n := len(pts)
	lb := s.live
	if n < 3 || lb == nil || from > len(lb.ends) {
		from = 0
	}
	s.lods = [lodLevels][]float32{}
	if from == 0 {
		if s.segs == nil && lb == nil {
			s.segs = make([]float32, 0, 8*s.countSegs())
		}
		s.segs = s.segs[:0]
		s.bounds = emptyRect()
	} else {
		s.segs = s.segs[:lb.ends[from-1]]
		s.bounds = lb.bounds[from-1]
	}
	if lb != nil {
		lb.ends, lb.bounds, lb.n = lb.ends[:from], lb.bounds[:from], n
	}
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
	for i := from; i < n-1; i++ {
		p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
		k := s.subdivisions(p1, p2)
		prev := p1
		for j := 1; j <= k; j++ {
			t := float32(j) / float32(k)
			cur := catmull(p0, p1, p2, p3, t)
			emit(prev, cur)
			prev = cur
		}
		if lb != nil {
			lb.ends = append(lb.ends, len(s.segs))
			lb.bounds = append(lb.bounds, s.bounds)
		}
	}
}

// subdivisions is how many segments the curve from a to b is cut into:
// by its length relative to the stroke's size.
func (s *Stroke) subdivisions(a, b Point) int {
	step := max(s.Size*0.6, 1.5)
	dist := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
	k := int(math.Ceil(float64(dist / step)))
	return min(max(k, 1), 24)
}

// countSegs is how many segments build makes.
func (s *Stroke) countSegs() int {
	if len(s.Pts) < 2 {
		return len(s.Pts)
	}
	c := 0
	for i := 1; i < len(s.Pts); i++ {
		c += s.subdivisions(s.Pts[i-1], s.Pts[i])
	}
	return c
}

// settled returns the end, in segs, of the segments of the stroke being
// drawn that no sample to come changes: those before the intervals that
// reach its last three samples (grow).
func (s *Stroke) settled() int {
	from := len(s.Pts) - 3
	if s.live == nil || from <= 0 || from > len(s.live.ends) {
		return 0
	}
	return s.live.ends[from-1]
}

// tailSegs returns the segments of the stroke being drawn after stable
// (settled), with the predicted samples extra at its end: built from the
// samples the curve there needs, not the whole stroke.
func (s *Stroke) tailSegs(stable int, extra []Point) []float32 {
	if len(extra) == 0 {
		return s.segs[stable:]
	}
	from := len(s.Pts) - 3
	if stable == 0 || from <= 0 {
		return s.withTail(extra).segs[stable:]
	}
	t := &Stroke{Brush: s.Brush, Size: s.Size, Flow: s.Flow, live: &liveBuild{}}
	t.Pts = append(append(make([]Point, 0, 4+len(extra)), s.Pts[from-1:]...), extra...)
	t.buildFrom(0)
	return t.segs[t.live.ends[0]:]
}

// withTail returns a copy of the stroke being drawn with extra samples at
// its end (the predicted ones), built from its own segments.
func (s *Stroke) withTail(extra []Point) *Stroke {
	t := *s
	t.Pts = append(append(make([]Point, 0, len(s.Pts)+len(extra)), s.Pts...), extra...)
	from := len(s.Pts) - 3
	if s.live == nil || from <= 0 || from > len(s.live.ends) {
		t.segs, t.live = nil, nil
		t.build()
		return &t
	}
	t.segs = append([]float32(nil), s.segs[:s.live.ends[from-1]]...)
	t.live = &liveBuild{
		ends:   append([]int(nil), s.live.ends[:from]...),
		bounds: append([]Rect(nil), s.live.bounds[:from]...),
		n:      len(s.Pts),
	}
	t.buildFrom(from)
	return &t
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
	if s.Brush == BrushFill {
		return s.hitFill(x, y, rad)
	}
	s.ensure()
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
	// boards, when set, are the pages before and after; layers the
	// layers.
	boards *[2][]Board
	layers *[2][]Layer
}

// Board is a page: a rectangle of the drawing, in world units, exported
// as a picture of its own. The pages are numbered in their order.
type Board struct{ X, Y, W, H float32 }

func (b Board) rect() Rect { return Rect{b.X, b.Y, b.X + b.W, b.Y + b.H} }

// Document is the drawing: strokes in order, with undo history.
type Document struct {
	Strokes []*Stroke
	Boards  []Board
	// Layers, bottom to top; none set is one (layerList).
	Layers []Layer
	// Paper is what it is drawn on (paper.go).
	Paper Paper
	// order is the strokes shown as they draw, at orderVer (ordered).
	order    []*Stroke
	orderVer int
	undo     []action
	redo     []action
	// version changes whenever what is drawn changes, and dirty collects
	// where (world bounds), until the drawing takes them (takeDirty);
	// dirtyAll says everywhere.
	version  int
	dirty    []Rect
	dirtyAll bool
	// journal holds the changes not yet saved, as records of the saved
	// log (save.go).
	journal []byte
}

// setDeleted erases s or brings it back.
func (d *Document) setDeleted(s *Stroke, del bool) {
	if s.deleted == del {
		return
	}
	s.deleted = del
	d.touch(s)
	d.journal = appendDeletedRecord(d.journal, s.idx, del)
}

// takeJournal returns the changes since the last call, as log records.
func (d *Document) takeJournal() []byte {
	j := d.journal
	d.journal = nil
	return j
}

// touch tells that s was added, erased or brought back.
func (d *Document) touch(s *Stroke) { d.touchRect(s.bounds) }

// touchRect tells that what is drawn in r, in world units, changed.
func (d *Document) touchRect(r Rect) {
	d.version++
	if d.dirtyAll {
		return
	}
	if len(d.dirty) >= 256 {
		d.dirty, d.dirtyAll = nil, true
		return
	}
	d.dirty = append(d.dirty, r)
}

// takeDirty returns where the drawing changed since the last call.
func (d *Document) takeDirty() (rects []Rect, all bool) {
	rects, all = d.dirty, d.dirtyAll
	d.dirty, d.dirtyAll = nil, false
	return rects, all
}

func (d *Document) Add(s *Stroke) {
	s.build()
	s.idx = len(d.Strokes)
	d.Strokes = append(d.Strokes, s)
	d.push(action{added: []int{s.idx}})
	d.touch(s)
	d.journal = appendStrokeRecord(d.journal, s)
}

// Replace adds strokes and erases the strokes old, as one undoable
// action, and returns where the strokes added are.
func (d *Document) Replace(old []int, strokes []*Stroke) []int {
	added := d.replace(old, strokes)
	d.push(action{added: added, erased: append([]int(nil), old...)})
	return added
}

// MoveBoards makes b the pages, adds strokes and erases the strokes old, as
// one undoable action.
func (d *Document) MoveBoards(b []Board, old []int, strokes []*Stroke) {
	added := d.replace(old, strokes)
	d.push(action{added: added, erased: old, boards: &[2][]Board{d.Boards, b}})
	d.setBoards(b)
}

func (d *Document) replace(old []int, strokes []*Stroke) []int {
	added := make([]int, len(strokes))
	for n, s := range strokes {
		s.build()
		s.idx = len(d.Strokes)
		d.Strokes = append(d.Strokes, s)
		added[n] = s.idx
		d.touch(s)
		d.journal = appendStrokeRecord(d.journal, s)
	}
	for _, i := range old {
		d.setDeleted(d.Strokes[i], true)
	}
	return added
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
	if a.layers != nil {
		if forward {
			d.setLayers(a.layers[1])
		} else {
			d.setLayers(a.layers[0])
		}
	}
	if a.boards != nil {
		if forward {
			d.setBoards(a.boards[1])
		} else {
			d.setBoards(a.boards[0])
		}
	}
	for _, i := range a.added {
		d.setDeleted(d.Strokes[i], !forward)
	}
	for _, i := range a.erased {
		d.setDeleted(d.Strokes[i], forward)
	}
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

// SetBoards makes b the pages, undoably.
func (d *Document) SetBoards(b []Board) {
	d.push(action{boards: &[2][]Board{d.Boards, b}})
	d.setBoards(b)
}

func (d *Document) setBoards(b []Board) {
	d.Boards = b
	d.journal = appendBoardsRecord(d.journal, b)
}

// Clear erases everything, undoably.
func (d *Document) Clear() {
	var idx []int
	for i, s := range d.Strokes {
		if !s.deleted {
			idx = append(idx, i)
			d.setDeleted(s, true)
		}
	}
	d.Erase(idx)
}

func abs32(v float32) float32 { return max(v, -v) }
