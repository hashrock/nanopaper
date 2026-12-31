package main

import (
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

const stride = 16

// View maps world coordinates to the canvas element's DIPs:
// screen = world*Zoom + (TX, TY).
type View struct {
	TX, TY, Zoom float32
}

func (v View) ToWorld(x, y float32) (float32, float32) {
	return (x - v.TX) / v.Zoom, (y - v.TY) / v.Zoom
}

// target is where instances are built for: its units (DIPs of the window,
// or pixels of a canvas), the world-to-unit mapping, and the visible area.
type target struct {
	zoom   float32 // units per world unit
	ox, oy float32 // where world (0, 0) is, in units
	unitPx float32 // device pixels per unit
	clip   Rect    // visible area, in units
	paper  Paper   // what it is on
	trim   bool    // nothing draws past clip, of whole pixels, at all
}

// batch collects instances and draws them in chunks the GPU takes.
type batch struct {
	rects []ui.Rect
	data  []float32
	built int // segments made into instances, for tests
}

func (b *batch) reset() {
	b.rects = b.rects[:0]
	b.data = b.data[:0]
}

func (b *batch) flush(p *ui.Painter, t target) {
	b.draw(p, t)
	b.reset()
}

// draw draws the instances, keeping them.
func (b *batch) draw(p *ui.Painter, t target) {
	if len(b.rects) == 0 {
		return
	}
	vals := strokeShader.NewValues()
	vals.Float(zoomVar, t.zoom).Float(unitPxVar, t.unitPx).Float(toothVar, t.paper.tooth())
	for i := 0; i < len(b.rects); i += shader.MaxInstances {
		j := min(i+shader.MaxInstances, len(b.rects))
		strokeShader.DrawInstances(p, shader.Instances{
			Rects:  b.rects[i:j],
			Data:   b.data[i*stride : j*stride],
			Stride: stride,
		}, shader.Options{Values: vals})
	}
}

var (
	zoomVar   = strokeShader.Uniform("Zoom")
	unitPxVar = strokeShader.Uniform("UnitPx")
	toothVar  = strokeShader.Uniform("Tooth")
)

// addStroke appends the instances of a stroke's visible segments.
func (b *batch) addStroke(s *Stroke, t target) {
	// Cull the whole stroke first.
	wb := s.bounds
	sb := Rect{wb.X0*t.zoom + t.ox, wb.Y0*t.zoom + t.oy, wb.X1*t.zoom + t.ox, wb.Y1*t.zoom + t.oy}
	if !sb.Intersects(t.clip) {
		return
	}
	s.ensure()
	if len(s.segs) == 0 {
		return
	}
	b.addSegs(s, s.level(t.zoom*t.unitPx, lodPx), t)
	b.addStart(s, nil, t)
}

// addStart appends the dot at the start of a stroke still shorter than it
// is wide, extra being its predicted samples. A line gathers its darkness
// along a radius to each side, so one just begun is far lighter than the
// single dot of its first sample: the stroke would flash dark and fade as
// its second sample came. The dot makes up for what the line lacks, less
// as it grows, and is gone once it is as long as wide.
func (b *batch) addStart(s *Stroke, extra []Point, t target) {
	if s.Brush == BrushFill || len(s.Pts) == 0 || len(s.Pts)+len(extra) < 2 {
		return // a single sample is a dot already
	}
	if !s.Cut.whole() {
		return // left of a line, as dark as it was there
	}
	a := s.Pts[0]
	pr := pressureCurve(a.Pressure)
	r := s.radiusAt(pr)
	var l float32
	last := a
	for _, pts := range [2][]Point{s.Pts[1:], extra} {
		for _, p := range pts {
			l += float32(math.Hypot(float64(p.X-last.X), float64(p.Y-last.Y)))
			if l >= 2*r {
				return
			}
			last = p
		}
	}
	n := len(b.data)
	b.addSegs(s, []float32{a.X, a.Y, a.X, a.Y, r, r, pr, pr}, t)
	if len(b.data) > n {
		b.data[n+flowAt] *= 1 - l/(2*r)
	}
}

// flowAt is where an instance's flow is in its data.
const flowAt = 13

// Level of detail: segments shorter than lodPx device pixels merge into
// one instance with their neighbours, unless the chord would stray from
// them by more than a quarter pixel (at corners), so a drawing seen whole
// costs about as much as its outline on screen, not its samples.
const lodPx = 4

// minRadiusPx is the radius, in device pixels, a thinner line is widened
// (and lightened) to.
const minRadiusPx = 0.7

// addSegs appends the instances of segs, segments of s.
func (b *batch) addSegs(s *Stroke, segs []float32, t target) {
	b.built += len(segs) / 8
	px := t.zoom * t.unitPx // device pixels per world unit
	minR := minRadiusPx / px
	lod2 := sq(lodPx / px)
	n := len(segs) / 8
	b.rects = slices.Grow(b.rects, n)
	b.data = slices.Grow(b.data, n*stride)
	inv := 1 / t.unitPx
	kind, faint := float32(s.Brush), float32(0)
	if is, smooth, f := s.Brush.pencil(); is && f {
		kind, faint = float32(BrushPencil), 1
		if smooth {
			kind = float32(BrushPencilSmooth)
		}
	}
	tol := 0.25 / px
	for i := 0; i+8 <= len(segs); {
		g := segs[i : i+8]
		ax, ay, r0, p0 := g[0], g[1], g[4], g[6]
		var bx, by, r1, p1 float32
		i, bx, by, r1, p1 = mergeRun(segs, i, lod2, tol)
		flow := s.Flow
		if m := min(r0, r1); m < minR {
			k := minR / max(m, 1e-6)
			r0 *= k
			r1 *= k
			flow /= k
		}
		// The quad: the segment's box grown by its radius, snapped to device
		// pixels so the shader's positions line up with the corner we know.
		x0 := (min(ax-r0, bx-r1))*t.zoom + t.ox
		y0 := (min(ay-r0, by-r1))*t.zoom + t.oy
		x1 := (max(ax+r0, bx+r1))*t.zoom + t.ox
		y1 := (max(ay+r0, by+r1))*t.zoom + t.oy
		if x1 < t.clip.X0 || x0 > t.clip.X1 || y1 < t.clip.Y0 || y0 > t.clip.Y1 {
			continue
		}
		x0 = (floor32(x0*t.unitPx) - 1) * inv
		y0 = (floor32(y0*t.unitPx) - 1) * inv
		x1 = (-floor32(-x1*t.unitPx) + 1) * inv
		y1 = (-floor32(-y1*t.unitPx) + 1) * inv
		if t.trim {
			x0, y0 = max(x0, t.clip.X0), max(y0, t.clip.Y0)
			x1, y1 = min(x1, t.clip.X1), min(y1, t.clip.Y1)
			if x1 <= x0 || y1 <= y0 {
				continue
			}
		}
		wx, wy := (x0-t.ox)/t.zoom, (y0-t.oy)/t.zoom
		b.rects = append(b.rects, ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
		k := len(b.data)
		b.data = b.data[:k+stride]
		d := b.data[k : k+stride : k+stride]
		d[0], d[1], d[2], d[3] = ax-wx, ay-wy, bx-wx, by-wy
		d[4], d[5], d[6], d[7] = r0, r1, p0, p1
		d[8], d[9] = wx, wy
		d[10], d[11], d[12] = s.Color[0], s.Color[1], s.Color[2]
		d[13], d[14], d[15] = flow, kind, faint
	}
}

// floor32 is math.Floor for the float32s of a screen's coordinates.
func floor32(v float32) float32 {
	f := float32(int32(v))
	if f > v {
		f--
	}
	return f
}

// cache holds the committed strokes drawn in tiles of tileSize device
// pixels, on a grid fixed to the world at the view's zoom: while drawing,
// only the live stroke is drawn anew each frame. A pan draws only the
// tiles it brings into view, a change only the tiles it touches, and a
// zoom all of them (on the GPU, one instanced draw per 65536 segments, at
// the level of detail the zoom needs).
//
// Each tile draws its strokes itself rather than copying another canvas:
// a canvas is drawn again from what it was told to draw whenever its
// renderer lacks its texture, so a canvas made from another one would
// show that one as it is then, not as it was.
type cache struct {
	// hold keeps the tiles at the zoom they were drawn at, scaled, while
	// two fingers zoom: drawing them all anew each time the fingers rest
	// a moment stalls the GPU for a few hundred milliseconds.
	hold bool
	// turned says the view is turned: the tiles draw through tileShader.
	turned  bool
	tiles   map[[2]int32]*tile
	zoom    float32 // device pixels per world unit the tiles are drawn at
	version int
	frame   int
	free    []*ui.Canvas

	// While the zoom changes, the tiles show scaled over the overview, and
	// are drawn at the new zoom once it rests for zoomSettle.
	lastZoom float32
	zoomedAt time.Time
	ov       overview
	sheet    sheet
	gesture  gestureSheet

	// fadedPx is the pixels of the tiles' pictures of what is faded.
	fadedPx int

	tilesDrawn int // for tests
}

// fadedMax is about the most of them: past it, the tiles out of view go,
// and strokes faded draw smaller. At 4 bytes each, 192 MB.
const fadedMax = 48 << 20

// zoomSettle is how long the zoom rests before the tiles are drawn at it.
const zoomSettle = 150 * time.Millisecond

type tile struct {
	cv    *ui.Canvas
	i, j  int32 // where in the grid
	valid bool
	seen  int // last frame it showed in
	// strokes are the strokes over it, while it is drawn.
	strokes []*Stroke
	// drawn are the strokes it was drawn with, at drawnZoom on drawnPaper: a tile to
	// draw again with the same strokes at the same zoom is drawn as it is
	// already (a stroke added and erased between two frames, many changes
	// marking every tile, a zoom away and back).
	drawn      []*Stroke
	drawnZoom  float32
	drawnPaper Paper
	// drawnFades are the fades of their layers.
	drawnFades []float32
	// easel holds the pictures of what is faded in it.
	easel easel
}

const tileSize = 512

func (c *cache) draw(p *ui.Painter, r ui.Rect, v View, doc *Document) {
	scale := p.Scale()
	z := v.Zoom * scale
	if c.tiles == nil {
		c.tiles = map[[2]int32]*tile{}
	}
	c.frame++
	now := p.Now()
	if z != c.lastZoom {
		c.lastZoom, c.zoomedAt = z, now
	}
	// World (0, 0) in the element's device pixels; whole pixels, as the
	// view is kept on them.
	ox := float32(math.Round(float64(v.TX * scale)))
	oy := float32(math.Round(float64(v.TY * scale)))
	if c.zoom != 0 && z != c.zoom && len(c.tiles) > 0 && doc.version == c.version {
		if c.hold {
			c.preview(p, r, doc, z, ox, oy, scale)
			return
		}
		if wait := zoomSettle - now.Sub(c.zoomedAt); wait > 0 {
			c.preview(p, r, doc, z, ox, oy, scale)
			p.RepaintAfter(wait)
			return
		}
	}
	if z != c.zoom {
		c.invalidateAll()
		c.zoom = z
	}
	if doc.version != c.version {
		c.version = doc.version
		rects, all := doc.takeDirty()
		if all {
			c.invalidateAll()
		}
		for _, wr := range rects {
			c.invalidate(wr)
		}
	}
	w, h := r.W*scale, r.H*scale
	i0, i1 := int32(floor32(-ox/tileSize)), int32(floor32((w-ox)/tileSize))
	j0, j1 := int32(floor32(-oy/tileSize)), int32(floor32((h-oy)/tileSize))
	visible := int(i1-i0+1) * int(j1-j0+1)
	var stale []*tile
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			key := [2]int32{i, j}
			tl := c.tiles[key]
			if tl == nil {
				tl = &tile{cv: c.canvas(), i: i, j: j}
				c.tiles[key] = tl
			}
			tl.seen = c.frame
			if !tl.valid {
				stale = append(stale, tl)
			}
		}
	}
	if len(stale) > 0 {
		c.drawTiles(p, stale, doc.ordered(), z, doc.Paper, doc.Layers)
	}
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			tl := c.tiles[[2]int32{i, j}]
			if len(tl.drawn) == 0 {
				continue // clear: it would cost the GPU as much to show nothing
			}
			x := (ox + float32(i)*tileSize) / scale
			y := (oy + float32(j)*tileSize) / scale
			c.drawTile(p, tl.cv, ui.Rect{X: r.X + x, Y: r.Y + y, W: tileSize / scale, H: tileSize / scale}, r)
		}
	}
	// Keep the tiles about the view, for panning back; let the others go.
	if keep := 3 * visible; len(c.tiles) > keep || c.fadedPx > fadedMax {
		freed := false
		for k, tl := range c.tiles {
			if tl.seen != c.frame {
				c.free = append(c.free, tl.cv)
				freed = freed || tl.easel.px > 0
				c.fadedPx -= tl.easel.px
				delete(c.tiles, k)
			}
		}
		if freed {
			// Their textures go only once Go collects the canvases.
			go runtime.GC()
		}
	}
}

// drawTiles draws the tiles stale at z device pixels per world unit:
// one pass over the strokes sorts them into the tiles they cross, then
// each tile draws its own.
func (c *cache) drawTiles(p *ui.Painter, stale []*tile, strokes []*Stroke, z float32, paper Paper, layers []Layer) {
	sortIntoTiles(stale, strokes, z)
	limit := max(fadedMax/len(stale), 4*tileSize*tileSize)
	var fades []float32
	for _, tl := range stale {
		tl.valid = true
		fades = fades[:0]
		if faded(nil, layers) {
			for _, s := range tl.strokes {
				fades = append(fades, layerFade(layers, s.Layer))
			}
		}
		if tl.drawnZoom == z && tl.drawnPaper == paper && slices.Equal(tl.drawnFades, fades) && slices.Equal(tl.drawn, tl.strokes) {
			clear(tl.strokes)
			tl.strokes = tl.strokes[:0]
			continue
		}
		c.tilesDrawn++
		tl.drawn, tl.drawnZoom, tl.drawnPaper = append(tl.drawn[:0], tl.strokes...), z, paper
		tl.drawnFades = append(tl.drawnFades[:0], fades...)
		t := tl.target(z)
		t.paper = paper
		c.fadedPx -= tl.easel.px
		tl.easel.begin()
		pl := tl.easel.plan(p, tl.drawn, layers, t, limit, nil)
		tl.easel.end()
		c.fadedPx += tl.easel.px
		tl.cv.Draw(p, pl.show)
		clear(tl.strokes)
		tl.strokes = tl.strokes[:0]
	}
}

// liveDraw draws the stroke being drawn each frame, making instances only
// of what changed since the frame before: the segments no sample to come
// changes (Stroke.settled) are kept as instances, and those after them,
// and the predicted samples', made anew. Drawn as two batches, the stroke
// is the same as drawn whole, as the segments' darkness multiplies.
type liveDraw struct {
	s    *Stroke
	t    target
	done int   // floats of s.segs held as instances
	held batch // their instances
	tail batch
	// sheet is where it is drawn when it is faded (opacity.go).
	sheet liveSheet
}

func (l *liveDraw) draw(p *ui.Painter, s *Stroke, predicted []Point, t target) {
	stable := s.settled()
	if l.s != s || l.t != t || stable < l.done {
		l.s, l.t, l.done = s, t, 0
		l.held.reset()
	}
	if stable > l.done {
		l.held.addSegs(s, s.segs[l.done:stable], t)
		l.done = stable
	}
	l.tail.reset()
	l.tail.addSegs(s, s.tailSegs(stable, predicted), t)
	l.tail.addStart(s, predicted, t)
	l.held.draw(p, t)
	l.tail.draw(p, t)
}

// stop lets the stroke drawn go.
func (l *liveDraw) stop() {
	l.s = nil
	l.done = 0
	l.held.reset()
	l.tail.reset()
}

// target is where a tile draws, at z device pixels per world unit.
func (tl *tile) target(z float32) target {
	return target{
		zoom: z, ox: -float32(tl.i) * tileSize, oy: -float32(tl.j) * tileSize,
		unitPx: 1, clip: Rect{0, 0, tileSize, tileSize},
	}
}

// sortIntoTiles sets the strokes of each tile: those whose bounds cross it.
func sortIntoTiles(tiles []*tile, strokes []*Stroke, z float32) {
	idx := make(map[[2]int32]*tile, len(tiles))
	// The tiles' extent, in the grid, to pass over strokes far from all.
	var gi0, gj0, gi1, gj1 int32 = math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32
	for _, tl := range tiles {
		idx[[2]int32{tl.i, tl.j}] = tl
		tl.strokes = tl.strokes[:0]
		gi0, gj0 = min(gi0, tl.i), min(gj0, tl.j)
		gi1, gj1 = max(gi1, tl.i), max(gj1, tl.j)
	}
	k := z / tileSize
	ext := Rect{float32(gi0) / k, float32(gj0) / k, float32(gi1+1) / k, float32(gj1+1) / k}
	for _, s := range strokes {
		if s.deleted || s.hidden || len(s.Pts) == 0 || !s.bounds.Intersects(ext) {
			continue
		}
		s.ensure() // its bounds, exact
		b := s.bounds
		i0, i1 := int32(floor32(b.X0*k)), int32(floor32(b.X1*k))
		j0, j1 := int32(floor32(b.Y0*k)), int32(floor32(b.Y1*k))
		if i0 != i1 && j0 != j1 && s.Brush != BrushFill {
			// Across tiles both ways: only those its segments cross, not
			// every one of its bounds, as a line across a tile's corner.
			addBySegments(idx, s, z)
			continue
		}
		if int(i1-i0+1)*int(j1-j0+1) > len(tiles) {
			for _, tl := range tiles {
				if tl.i >= i0 && tl.i <= i1 && tl.j >= j0 && tl.j <= j1 {
					tl.strokes = append(tl.strokes, s)
				}
			}
			continue
		}
		for j := j0; j <= j1; j++ {
			for i := i0; i <= i1; i++ {
				if tl := idx[[2]int32{i, j}]; tl != nil {
					tl.strokes = append(tl.strokes, s)
				}
			}
		}
	}
}

// addBySegments adds s to the tiles of idx its segments can paint, at z
// device pixels per world unit: each segment's box grown by its radius, by
// the radius a thin line is widened to, and by pixels for the snapping of
// the quads and the merging of segments drawing far out.
func addBySegments(idx map[[2]int32]*tile, s *Stroke, z float32) {
	k := z / tileSize
	pad := (minRadiusPx + 3) / z
	segs := s.segs
	for i := 0; i+8 <= len(segs); i += 8 {
		g := segs[i : i+8]
		m := max(g[4], g[5]) + pad
		i0, i1 := int32(floor32((min(g[0], g[2])-m)*k)), int32(floor32((max(g[0], g[2])+m)*k))
		j0, j1 := int32(floor32((min(g[1], g[3])-m)*k)), int32(floor32((max(g[1], g[3])+m)*k))
		for j := j0; j <= j1; j++ {
			for i := i0; i <= i1; i++ {
				tl := idx[[2]int32{i, j}]
				if tl != nil && (len(tl.strokes) == 0 || tl.strokes[len(tl.strokes)-1] != s) {
					tl.strokes = append(tl.strokes, s)
				}
			}
		}
	}
}

// preview shows the tiles drawn at the zoom before, scaled to z, over
// the overview, which shows where they do not reach (zooming out).
func (c *cache) preview(p *ui.Painter, r ui.Rect, doc *Document, z, ox, oy, scale float32) {
	k := z / c.zoom
	// The tiles drawn at the zoom before, scaled, over the canvas.
	step := tileSize * k
	w, h := r.W*scale, r.H*scale
	i0, i1 := int32(floor32(-ox/step)), int32(floor32((w-ox)/step))
	j0, j1 := int32(floor32(-oy/step)), int32(floor32((h-oy)/step))
	// What no tile covers (zooming out, or panned to) shows from the
	// overview, low in resolution: only there, as the tiles are clear
	// between the strokes, and it would blur them under.
	var ov *ui.Canvas
	var full ui.Rect
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			if tl := c.tiles[[2]int32{i, j}]; tl != nil && tl.valid {
				continue
			}
			if ov == nil {
				if ov = c.ov.get(p, doc); ov == nil {
					break
				}
				b := c.ov.world
				full = ui.Rect{
					X: r.X + (b.X0*z+ox)/scale, Y: r.Y + (b.Y0*z+oy)/scale,
					W: (b.X1 - b.X0) * z / scale, H: (b.Y1 - b.Y0) * z / scale,
				}
			}
			cell := ui.Rect{X: r.X + (ox+float32(i)*step)/scale, Y: r.Y + (oy+float32(j)*step)/scale, W: step / scale, H: step / scale}
			c.drawTile(p, ov, full, clipRect(cell, r))
		}
	}
	size := step / scale
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			tl := c.tiles[[2]int32{i, j}]
			if tl == nil || !tl.valid || len(tl.drawn) == 0 {
				continue
			}
			x := r.X + (ox+float32(i)*step)/scale
			y := r.Y + (oy+float32(j)*step)/scale
			c.drawTile(p, tl.cv, ui.Rect{X: x, Y: y, W: size, H: size}, r)
		}
	}
}

// clipRect is the part of a inside b, empty if none.
func clipRect(a, b ui.Rect) ui.Rect {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: max(x1-x0, 0), H: max(y1-y0, 0)}
}

// drawTile draws the canvas cv stretched over dst, only the part of it
// inside r: the GPU samples no pixel out of view.
func (c *cache) drawTile(p *ui.Painter, cv *ui.Canvas, dst, r ui.Rect) {
	drawPicture(p, cv.Bitmap(), dst, r, c.turned)
}

// drawPicture draws bm stretched over dst, only the part of it inside r;
// turned says the view is, for which it goes through tileShader.
func drawPicture(p *ui.Painter, bm *ui.Bitmap, dst, r ui.Rect, turned bool) {
	x0, y0 := max(dst.X, r.X), max(dst.Y, r.Y)
	x1, y1 := min(dst.X+dst.W, r.X+r.W), min(dst.Y+dst.H, r.Y+r.H)
	if x1 <= x0 || y1 <= y0 || dst.W <= 0 || dst.H <= 0 {
		return
	}
	bw, bh := bm.Size()
	sx, sy := float32(bw)/dst.W, float32(bh)/dst.H
	part := ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	if turned {
		vals := tileShader.NewValues()
		vals.Vec2(tileFrom, (x0-dst.X)*sx, (y0-dst.Y)*sy).Vec2(tileStep, sx, sy)
		tileShader.Draw(p, part, shader.Options{Values: vals, Images: [4]*ui.Bitmap{bm}})
		return
	}
	src := ui.Rect{X: (x0 - dst.X) * sx, Y: (y0 - dst.Y) * sy, W: part.W * sx, H: part.H * sy}
	p.ImageRegion(bm, src, part)
}

var (
	tileFrom = tileShader.Uniform("From")
	tileStep = tileShader.Uniform("Step")
)

// overview is the whole drawing in one canvas of at most overviewSize
// pixels a side, drawn when a zoom starts after the drawing changed.
type overview struct {
	cv      *ui.Canvas
	world   Rect // what it shows, in world units
	version int
	ok      bool
	easel   easel
}

const overviewSize = 1024

func (o *overview) get(p *ui.Painter, doc *Document) *ui.Canvas {
	if o.ok && o.version == doc.version {
		return o.cv
	}
	o.ok, o.version = true, doc.version
	wb := emptyRect()
	shown := doc.ordered()
	for _, s := range shown {
		if !s.hidden && len(s.Pts) > 0 {
			wb = Rect{min(wb.X0, s.bounds.X0), min(wb.Y0, s.bounds.Y0), max(wb.X1, s.bounds.X1), max(wb.Y1, s.bounds.Y1)}
		}
	}
	if wb.X0 > wb.X1 {
		o.cv = nil
		return nil
	}
	ppw := overviewSize / max(wb.X1-wb.X0, wb.Y1-wb.Y0, 1)
	w := int(math.Ceil(float64((wb.X1-wb.X0)*ppw))) + 2
	h := int(math.Ceil(float64((wb.Y1-wb.Y0)*ppw))) + 2
	if o.cv == nil {
		o.cv = ui.NewCanvas(w, h)
	} else if cw, ch := o.cv.Size(); cw != w || ch != h {
		o.cv = ui.NewCanvas(w, h)
	}
	// A pixel's margin all round.
	x0, y0 := wb.X0-1/ppw, wb.Y0-1/ppw
	o.world = Rect{x0, y0, x0 + float32(w)/ppw, y0 + float32(h)/ppw}
	t := target{zoom: ppw, ox: -x0 * ppw, oy: -y0 * ppw, unitPx: 1, clip: Rect{0, 0, float32(w), float32(h)}, paper: doc.Paper}
	seen := make([]*Stroke, 0, len(shown))
	for _, s := range shown {
		if !s.hidden {
			seen = append(seen, s)
		}
	}
	o.easel.begin()
	pl := o.easel.plan(p, seen, doc.Layers, t, 0, nil)
	o.easel.end()
	o.cv.Draw(p, pl.show)
	return o.cv
}

// canvas returns a tile's canvas, reusing one let go.
func (c *cache) canvas() *ui.Canvas {
	if n := len(c.free); n > 0 {
		cv := c.free[n-1]
		c.free = c.free[:n-1]
		return cv
	}
	return ui.NewCanvas(tileSize, tileSize)
}

func (c *cache) invalidateAll() {
	for _, tl := range c.tiles {
		tl.valid = false
	}
}

// invalidate marks the tiles over wr, in world units, to draw again.
func (c *cache) invalidate(wr Rect) {
	if c.zoom == 0 {
		return
	}
	k := c.zoom / tileSize
	i0, i1 := int32(floor32(wr.X0*k)), int32(floor32(wr.X1*k))
	j0, j1 := int32(floor32(wr.Y0*k)), int32(floor32(wr.Y1*k))
	if int64(i1-i0+1)*int64(j1-j0+1) > int64(len(c.tiles)) {
		for key, tl := range c.tiles {
			if key[0] >= i0 && key[0] <= i1 && key[1] >= j0 && key[1] <= j1 {
				tl.valid = false
			}
		}
		return
	}
	for j := j0; j <= j1; j++ {
		for i := i0; i <= i1; i++ {
			if tl := c.tiles[[2]int32{i, j}]; tl != nil {
				tl.valid = false
			}
		}
	}
}
