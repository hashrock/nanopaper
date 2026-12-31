package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Selecting: the lasso picks the strokes it encloses; dragging inside
// their box moves them, dragging a corner scales them about the
// opposite one, and dragging the round handle off the box turns them about
// its middle (selturn.go). Each is one undoable change, made as the
// strokes moved added and the strokes before erased, so that undo, the
// eraser and the saved log need nothing more.

// selection is what is selected and what is being done with it.
type selection struct {
	idx    []int // the strokes selected, in Document.Strokes
	bounds Rect  // their bounds, in world units

	lasso []ui.Point // the lasso being drawn, in the canvas's DIPs

	// A move or scale under way: world point w shows at k·w + (tx, ty).
	xf        bool
	k, tx, ty float32
	grab      ui.Point // where the pointer took hold, in DIPs
	anchor    Point    // scale: the corner that stays, in world units
	corner    Point    // scale: the corner taken, in world units
	scaling   bool
	turn      selTurn // turning them
	// shapes are the filled ones of the strokes moving, each a picture made
	// once as they are taken: made each frame, at the pixels it then has, one
	// as large as the canvas takes longer than a frame.
	shapes map[*Stroke]*ui.Bitmap
	// easel holds the pictures of those moving that are faded.
	easel easel
}

// handleSize is the side of a corner handle, in DIPs.
const handleSize = 10

func (sel *selection) any() bool { return len(sel.idx) > 0 }

func (a *app) clearSelection() {
	if a.sel.xf {
		a.cancelTransform()
	}
	a.sel = selection{}
	a.hasSel.Set(false)
	a.canvas.Repaint()
}

// setSelection selects the strokes idx.
func (a *app) setSelection(idx []int) {
	a.sel = selection{idx: idx, bounds: emptyRect()}
	for _, i := range idx {
		b := a.doc.Strokes[i].bounds
		a.sel.bounds = Rect{min(a.sel.bounds.X0, b.X0), min(a.sel.bounds.Y0, b.Y0), max(a.sel.bounds.X1, b.X1), max(a.sel.bounds.Y1, b.Y1)}
	}
	a.hasSel.Set(len(idx) > 0)
	a.canvas.Repaint()
}

// selectAll selects every stroke shown.
func (a *app) selectAll() {
	var idx []int
	for i, st := range a.doc.Strokes {
		if !st.deleted && a.onActive(st) {
			idx = append(idx, i)
		}
	}
	a.tool.Set(int(ToolSelect))
	a.setSelection(idx)
}

// selBox is the selection's box in the canvas's DIPs, as it shows now
// (moved or scaled while a transform is under way).
func (a *app) selBox() (x0, y0, x1, y1 float32) {
	b := a.sel.bounds
	if a.sel.xf {
		k := a.sel.k
		b = Rect{b.X0*k + a.sel.tx, b.Y0*k + a.sel.ty, b.X1*k + a.sel.tx, b.Y1*k + a.sel.ty}
	}
	v := a.view
	return b.X0*v.Zoom + v.TX, b.Y0*v.Zoom + v.TY, b.X1*v.Zoom + v.TX, b.Y1*v.Zoom + v.TY
}

// selBegin starts a lasso, a move or a scale at pt.
func (a *app) selBegin(pt ui.Point) {
	if a.selTurnBegin(pt) {
		return
	}
	if i := a.pageAt(pt); i >= 0 {
		a.pageDragBegin(i, pt)
		return
	}
	if a.sel.any() {
		x0, y0, x1, y1 := a.selBox()
		corners := [4][2]float32{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}}
		for i, c := range corners {
			if abs32(pt.X-c[0]) <= handleSize && abs32(pt.Y-c[1]) <= handleSize {
				o := corners[3-i]
				ax, ay := a.view.ToWorld(o[0], o[1])
				cx, cy := a.view.ToWorld(c[0], c[1])
				a.startTransform(pt)
				a.sel.scaling = true
				a.sel.anchor, a.sel.corner = Point{X: ax, Y: ay}, Point{X: cx, Y: cy}
				return
			}
		}
		if pt.X >= x0 && pt.X <= x1 && pt.Y >= y0 && pt.Y <= y1 {
			a.startTransform(pt)
			return
		}
	}
	a.clearSelection()
	a.sel.lasso = append(a.sel.lasso[:0], pt)
}

func (a *app) selMove(pt ui.Point) {
	if a.pageDrag >= 0 {
		a.pageDragMove(pt)
		return
	}
	switch {
	case a.sel.turn.on:
		a.selTurnMove(pt)
	case a.sel.xf && a.sel.scaling:
		// Uniform scale about the anchor: how far along the diagonal from
		// the anchor to the corner taken the pointer is.
		wx, wy := a.view.ToWorld(pt.X, pt.Y)
		an, co := a.sel.anchor, a.sel.corner
		dx, dy := co.X-an.X, co.Y-an.Y
		l2 := dx*dx + dy*dy
		k := float32(1)
		if l2 > 0 {
			k = ((wx-an.X)*dx + (wy-an.Y)*dy) / l2
		}
		k = max(k, 0.05)
		a.sel.k, a.sel.tx, a.sel.ty = k, an.X*(1-k), an.Y*(1-k)
	case a.sel.xf:
		a.sel.tx = (pt.X - a.sel.grab.X) / a.view.Zoom
		a.sel.ty = (pt.Y - a.sel.grab.Y) / a.view.Zoom
	case a.sel.lasso != nil:
		last := a.sel.lasso[len(a.sel.lasso)-1]
		if sq(pt.X-last.X)+sq(pt.Y-last.Y) < 4 {
			return
		}
		a.sel.lasso = append(a.sel.lasso, pt)
	default:
		return
	}
	a.canvas.Repaint()
}

func (a *app) selEnd(canceled bool) {
	switch {
	case a.sel.xf && canceled:
		a.cancelTransform()
	case a.sel.xf:
		a.commitTransform()
	case a.sel.lasso != nil:
		lasso := a.sel.lasso
		a.sel.lasso = nil
		if !canceled && len(lasso) >= 3 {
			a.setSelection(a.lassoPick(lasso))
		}
	}
	a.canvas.Repaint()
}

// lassoPick returns the strokes shown that the lasso, in DIPs, encloses:
// those with at least half their samples inside it.
func (a *app) lassoPick(lasso []ui.Point) []int {
	poly := make([]Point, len(lasso))
	lb := emptyRect()
	for i, p := range lasso {
		x, y := a.view.ToWorld(p.X, p.Y)
		poly[i] = Point{X: x, Y: y}
		lb.addCircle(x, y, 0)
	}
	var idx []int
	for i, st := range a.doc.Strokes {
		if st.deleted || !st.bounds.Intersects(lb) || len(st.Pts) == 0 || !a.onActive(st) {
			continue
		}
		in, pts := 0, st.shownPts()
		for _, p := range pts {
			if inPolygon(poly, p.X, p.Y) {
				in++
			}
		}
		if 2*in >= len(pts) {
			idx = append(idx, i)
		}
	}
	return idx
}

// inPolygon reports whether (x, y) is inside poly, by the even-odd rule.
func inPolygon(poly []Point, x, y float32) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > y) != (b.Y > y) && x < (b.X-a.X)*(y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}

// startTransform hides the strokes selected from the cache's tiles, to
// draw them moving each frame.
func (a *app) startTransform(pt ui.Point) {
	a.sel.xf, a.sel.k, a.sel.tx, a.sel.ty, a.sel.grab = true, 1, 0, 0, pt
	a.sel.scaling, a.sel.shapes = false, map[*Stroke]*ui.Bitmap{}
	for _, i := range a.sel.idx {
		st := a.doc.Strokes[i]
		st.hidden = true
		a.doc.touch(st)
	}
}

func (a *app) cancelTransform() {
	for _, i := range a.sel.idx {
		st := a.doc.Strokes[i]
		st.hidden = false
		a.doc.touch(st)
	}
	a.sel.xf, a.sel.shapes, a.sel.turn = false, nil, selTurn{}
	a.sel.easel.drop()
}

// commitTransform replaces the strokes selected with them moved, as one
// undoable change, and selects those.
func (a *app) commitTransform() {
	k, tx, ty, turn := a.sel.k, a.sel.tx, a.sel.ty, a.sel.turn
	a.cancelTransform()
	if k == 1 && tx == 0 && ty == 0 && turn.by == 0 {
		return
	}
	moved := make([]*Stroke, len(a.sel.idx))
	for n, i := range a.sel.idx {
		if st := a.doc.Strokes[i]; turn.on {
			moved[n] = st.turned(turn.by, a.sel.middle())
		} else {
			moved[n] = st.transformed(k, tx, ty)
		}
	}
	added := a.doc.Replace(a.sel.idx, moved)
	a.setSelection(added)
	a.afterChange()
}

// transformed returns a copy of the stroke at k·w + (tx, ty), its width
// scaled too.
func (s *Stroke) transformed(k, tx, ty float32) *Stroke {
	t := &Stroke{Brush: s.Brush, Size: s.Size * k, Color: s.Color, Flow: s.Flow, Fade: s.Fade, Layer: s.Layer, Cut: s.Cut, Pts: make([]Point, len(s.Pts))}
	for i, p := range s.Pts {
		t.Pts[i] = Point{X: p.X*k + tx, Y: p.Y*k + ty, Pressure: p.Pressure}
	}
	return t
}

// deleteSelection erases the strokes selected, undoably.
func (a *app) deleteSelection() {
	if !a.sel.any() || a.sel.xf {
		return
	}
	idx := a.sel.idx
	for _, i := range idx {
		a.doc.setDeleted(a.doc.Strokes[i], true)
	}
	a.doc.Erase(idx)
	a.clearSelection()
	a.afterChange()
}

var (
	selColor    = s.RGB(38, 38, 42)
	lassoColor  = s.RGBA(0, 0, 0, 0.6)
	handleColor = s.RGB(255, 255, 255)
)

// paintSelection draws the strokes being moved, the selection's box and
// handles, and the lasso; r is the canvas.
func (a *app) paintSelection(p *ui.Painter, r ui.Rect) {
	if a.sel.xf {
		a.paintSelTurned(p, r, func(clip Rect) { a.paintMoving(p, r, clip) })
	}
	if a.sel.any() {
		c := a.selCorners()
		for i := range c {
			c[i].X, c[i].Y = c[i].X+r.X, c[i].Y+r.Y
		}
		a.paintTurnHandle(p, r)
		drawLine(p, r, c[:], true, 1, dashes{4, 3}, selColor)
		for _, c := range c {
			h := ui.Rect{X: c.X - handleSize/2, Y: c.Y - handleSize/2, W: handleSize, H: handleSize}
			p.Fill(h, selColor, 2)
			p.Fill(ui.Rect{X: h.X + 1.5, Y: h.Y + 1.5, W: h.W - 3, H: h.H - 3}, handleColor, 1)
		}
	}
	if len(a.sel.lasso) > 1 {
		l := make([]ui.Point, len(a.sel.lasso))
		for i, pt := range a.sel.lasso {
			l[i] = ui.Point{X: r.X + pt.X, Y: r.Y + pt.Y}
		}
		drawLine(p, r, l, false, 1, dashes{5, 4}, lassoColor)
	}
}

// paintMoving draws the strokes being moved, where k·w + t shows, those in
// clip; r is the canvas.
func (a *app) paintMoving(p *ui.Painter, r ui.Rect, clip Rect) {
	v := a.view
	t := target{
		zoom:   v.Zoom * a.sel.k,
		ox:     r.X + v.TX + v.Zoom*a.sel.tx,
		oy:     r.Y + v.TY + v.Zoom*a.sel.ty,
		unitPx: p.Scale(),
		clip:   clip,
		paper:  a.doc.Paper,
	}
	moving := make([]*Stroke, len(a.sel.idx))
	for n, i := range a.sel.idx {
		moving[n] = a.doc.Strokes[i]
	}
	px := v.Zoom * p.Scale()
	e := &a.sel.easel
	e.begin()
	pl := e.plan(p, moving, a.doc.Layers, t, 0, func(p *ui.Painter, st *Stroke, t target) { a.paintShape(p, st, t, px) })
	e.end()
	pl.show(p)
}

// paintShape draws the filled shape st of those moving, at t, from its
// picture, made at px pixels per world unit the first time.
func (a *app) paintShape(p *ui.Painter, st *Stroke, t target, px float32) {
	b := st.bounds
	bm := a.sel.shapes[st]
	if bm == nil {
		if bm = fillPicture(st.Pts, b, min(px, shapeMax/max(b.X1-b.X0, b.Y1-b.Y0)), st.Color, st.Flow*(1-st.Fade)); bm == nil {
			return
		}
		a.sel.shapes[st] = bm
	}
	dst := ui.Rect{X: b.X0*t.zoom + t.ox, Y: b.Y0*t.zoom + t.oy, W: (b.X1 - b.X0) * t.zoom, H: (b.Y1 - b.Y0) * t.zoom}
	c := t.clip
	drawPicture(p, bm, dst, ui.Rect{X: c.X0, Y: c.Y0, W: c.X1 - c.X0, H: c.Y1 - c.Y0}, a.angle != 0 || a.sel.turn.by != 0)
}

// shapeMax is the most pixels a side of the picture of a shape moving.
const shapeMax = 2048
