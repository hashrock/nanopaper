package main

import (
	"fmt"
	"math"
	"nanopaper/locales"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Pages (boards): rectangles of the drawing kept with it, each exported as
// a picture, numbered in order, as the pages of a manga's storyboard.
//
// The pages are edited in a mode of their own (startBoards): selected,
// moved, sized, added, copied and deleted. Their order is the pages'.

// frameRatio is a page's proportions, width to height.
type frameRatio struct {
	name func() string
	w, h float32
}

var frameRatios = []frameRatio{
	{locales.RatioA4Portrait, 1, math.Sqrt2},
	{locales.RatioA4Landscape, math.Sqrt2, 1},
	{locales.RatioSquare, 1, 1},
	{func() string { return "16:9" }, 16, 9},
}

// pageFlows are where the next page goes from the last.
func pageFlows() []string {
	return []string{locales.FlowLeft(), locales.FlowRight(), locales.FlowDown()}
}

// pageFlowCount is how many pageFlows there are.
const pageFlowCount = 3

// startBoards edits the pages: the drawing tools rest; a page is
// selected by a tap, moved by a drag, sized by its handles, and a drag
// off the pages (with the pencil or the mouse) makes one.
func (a *app) startBoards() {
	a.showUI() // the way out is there
	a.clearSelection()
	a.boardMode.Set(true)
	a.canvas.Repaint()
}

func (a *app) stopBoards() {
	a.restBoards()
	a.boardMode.Set(false)
	a.boardSel.Set(-1)
	a.canvas.Repaint()
}

// What a press in the pages takes.
type hitKind int

const (
	hitNone   hitKind = iota
	hitBody           // a page, to move
	hitCorner         // a corner of the one selected, to size keeping its proportions
	hitEdge           // an edge's middle, to size one way
	hitNew            // off the pages: a new page dragged out
)

type boardHit struct {
	kind hitKind
	i    int
	// The handle: which corner or edge, as the sides it moves: -1 the
	// left (top), 1 the right (bottom), 0 neither.
	hx, hy int
}

// boardDrag is a page moved, sized or dragged out.
type boardDrag struct {
	on    bool
	hit   boardHit
	from  Board
	grab  Point // in world units
	last  ui.Point
	moved bool
	// next: pressed on the next page's preview, which a tap adds.
	next bool
	// art is the drawing in the page, moving with it, if it does (pageart.go).
	art *pageArt
}

// boardHandle is how far from a handle, in DIPs, a press takes it: a
// finger's width.
const boardHandle = 16

// boardScreen is the page b on the canvas, in its (unturned) DIPs.
func (a *app) boardScreen(b Board) (x0, y0, x1, y1 float32) {
	v := a.view
	return b.X*v.Zoom + v.TX, b.Y*v.Zoom + v.TY, (b.X+b.W)*v.Zoom + v.TX, (b.Y+b.H)*v.Zoom + v.TY
}

// boardHit is what a press at pt takes: the handles of the page
// selected, then the pages, the last on top, else nothing.
func (a *app) boardHit(pt ui.Point) boardHit {
	if i := a.boardSel.Peek(); i >= 0 && i < len(a.doc.Boards) {
		x0, y0, x1, y1 := a.boardScreen(a.doc.Boards[i])
		xs, ys := [3]float32{x0, (x0 + x1) / 2, x1}, [3]float32{y0, (y0 + y1) / 2, y1}
		for hy := -1; hy <= 1; hy++ {
			for hx := -1; hx <= 1; hx++ {
				if hx == 0 && hy == 0 {
					continue
				}
				if abs32(pt.X-xs[hx+1]) <= boardHandle && abs32(pt.Y-ys[hy+1]) <= boardHandle {
					k := hitEdge
					if hx != 0 && hy != 0 {
						k = hitCorner
					}
					return boardHit{kind: k, i: i, hx: hx, hy: hy}
				}
			}
		}
	}
	for i := len(a.doc.Boards) - 1; i >= 0; i-- {
		x0, y0, x1, y1 := a.boardScreen(a.doc.Boards[i])
		t := a.pageTab(i)
		if pt.X >= x0 && pt.X <= x1 && pt.Y >= y0 && pt.Y <= y1 ||
			pt.X >= t.X && pt.X <= t.X+t.W && pt.Y >= t.Y && pt.Y <= t.Y+t.H {
			return boardHit{kind: hitBody, i: i}
		}
	}
	return boardHit{}
}

func (a *app) boardBegin(pt ui.Point) {
	h := a.boardHit(pt)
	next := false
	if h.kind == hitNone {
		h.kind, h.i = hitNew, -1
		next = a.onNextBoard(pt)
	}
	wx, wy := a.view.ToWorld(pt.X, pt.Y)
	a.bd = boardDrag{on: true, hit: h, grab: Point{X: wx, Y: wy}, last: pt, next: next}
	if h.i >= 0 {
		a.bd.from = a.doc.Boards[h.i]
		a.boardSel.Set(h.i)
	}
	a.canvas.Repaint()
}

// minBoard is a page's least side, in DIPs on the canvas.
const minBoard = 24

func (a *app) boardMove(pt ui.Point) {
	d := &a.bd
	d.last = pt
	if !d.moved {
		dx, dy := abs32(pt.X-d.grab.X*a.view.Zoom-a.view.TX), abs32(pt.Y-d.grab.Y*a.view.Zoom-a.view.TY)
		// The pencil slips a few DIPs in a tap: on the next page's preview,
		// it drags once it has gone as far as a page kept is wide.
		if d.next && max(dx, dy) < minBoard || dx+dy < 4 {
			return
		}
		if d.hit.kind == hitBody && a.moveArt.Peek() {
			d.art = a.liftArt(d.hit.i)
		}
	}
	d.moved = true
	wx, wy := a.view.ToWorld(pt.X, pt.Y)
	dx, dy := wx-d.grab.X, wy-d.grab.Y
	least := minBoard / a.view.Zoom
	b := d.from
	switch d.hit.kind {
	case hitBody:
		b.X += dx
		b.Y += dy
	case hitEdge, hitCorner:
		x0, y0, x1, y1 := b.X, b.Y, b.X+b.W, b.Y+b.H
		switch d.hit.hx {
		case -1:
			x0 = min(x0+dx, x1-least)
		case 1:
			x1 = max(x1+dx, x0+least)
		}
		switch d.hit.hy {
		case -1:
			y0 = min(y0+dy, y1-least)
		case 1:
			y1 = max(y1+dy, y0+least)
		}
		if d.hit.kind == hitCorner {
			// Its proportions kept: the larger of the two scales, about the
			// opposite corner.
			k := max((x1-x0)/b.W, (y1-y0)/b.H)
			w, h := b.W*k, b.H*k
			if d.hit.hx < 0 {
				x0 = x1 - w
			} else {
				x1 = x0 + w
			}
			if d.hit.hy < 0 {
				y0 = y1 - h
			} else {
				y1 = y0 + h
			}
		}
		b = Board{x0, y0, x1 - x0, y1 - y0}
	case hitNew:
		// Dragged out from the press, of the proportions chosen.
		r := frameRatios[a.frameRatio.Peek()]
		w, h := abs32(dx), abs32(dy)
		k := max(w/r.w, h/r.h)
		w, h = r.w*k, r.h*k
		x, y := d.grab.X, d.grab.Y
		if dx < 0 {
			x -= w
		}
		if dy < 0 {
			y -= h
		}
		b = Board{x, y, w, h}
		if d.hit.i < 0 {
			// Shown as a page from now, kept or not at the end.
			a.doc.Boards = append(slices.Clip(a.doc.Boards), b)
			d.hit.i = len(a.doc.Boards) - 1
			a.boardSel.Set(d.hit.i)
		}
	}
	a.doc.Boards[d.hit.i] = b // shown; made undoable at the end
	a.canvas.Repaint()
}

func (a *app) boardEnd(pt ui.Point, canceled bool) {
	d := a.bd
	a.bd = boardDrag{}
	if d.hit.kind == hitNew {
		if d.hit.i < 0 {
			if d.next && !canceled {
				a.addBoard()
				return
			}
			// A tap off the pages: none selected.
			a.boardSel.Set(-1)
			a.canvas.Repaint()
			return
		}
		b := a.doc.Boards[d.hit.i]
		a.doc.Boards = a.doc.Boards[:d.hit.i]
		x0, y0, x1, y1 := a.boardScreen(b)
		if canceled || x1-x0 < minBoard || y1-y0 < minBoard {
			a.boardSel.Set(-1)
			a.canvas.Repaint()
			return
		}
		a.doc.SetBoards(append(slices.Clip(a.doc.Boards), b))
		a.afterChange()
		a.boardSel.Set(len(a.doc.Boards) - 1)
		return
	}
	moved := a.doc.Boards[d.hit.i]
	a.doc.Boards[d.hit.i] = d.from
	if d.art != nil {
		a.putBack(d.art)
	}
	if canceled || !d.moved || moved == d.from {
		a.canvas.Repaint()
		return
	}
	b := slices.Clone(a.doc.Boards)
	b[d.hit.i] = moved
	if d.art != nil {
		a.doc.MoveBoards(b, d.art.idx, a.movedArt(d.art, d.from, moved))
	} else {
		a.doc.SetBoards(b)
	}
	a.afterChange()
}

// besideBoard is b moved to where the settings put the page after it.
func (a *app) besideBoard(b Board) Board {
	gap := 0.06 * min(b.W, b.H)
	switch a.pageFlow.Peek() {
	case 0:
		b.X -= b.W + gap
	case 1:
		b.X += b.W + gap
	default:
		b.Y += b.H + gap
	}
	return b
}

// nextBoard is the page addBoard adds, of the proportions chosen: beside
// the last, where the settings say, when it has them, else in the middle of
// the canvas; beside reports which.
func (a *app) nextBoard() (b Board, beside bool) {
	r := frameRatios[a.frameRatio.Peek()]
	if n := len(a.doc.Boards); n > 0 && abs32(a.doc.Boards[n-1].W/a.doc.Boards[n-1].H-r.w/r.h) < 0.01*r.w/r.h {
		return a.besideBoard(a.doc.Boards[n-1]), true
	}
	c := a.canvas.Bounds()
	aw, ah := max(c.W-140, 100), max(c.H-170, 100)
	k := min(aw/r.w, ah/r.h) / a.view.Zoom
	// Less turnOff, by which the view is moved while it paints turned.
	u := a.unturn(c.W/2, c.H/2-10)
	cx, cy := a.view.ToWorld(u.X-a.turnOff.X, u.Y-a.turnOff.Y)
	return Board{cx - r.w*k/2, cy - r.h*k/2, r.w * k, r.h * k}, false
}

// addBoard adds the page nextBoard says; it is selected. The view stays, that
// the next may follow it, unless the page is all out of it.
func (a *app) addBoard() {
	a.restBoards()
	b, _ := a.nextBoard()
	a.doc.SetBoards(append(slices.Clip(a.doc.Boards), b))
	a.afterChange()
	i := len(a.doc.Boards) - 1
	a.boardSel.Set(i)
	a.panToBoard(b)
}

// panToBoard moves the view as little as shows b between the controls, or its
// middle if it is larger, when none of b shows; the zoom and the angle stay.
func (a *app) panToBoard(b Board) {
	c := a.canvas.Bounds()
	x0, y0, x1, y1 := a.boardScreen(b)
	// The page on the canvas and the canvas in the unturned view, each in the
	// box about its corners: the two lie over each other if both boxes do.
	on := boxOf(a.turn(x0, y0), a.turn(x1, y0), a.turn(x0, y1), a.turn(x1, y1))
	seen := boxOf(a.unturn(0, 0), a.unturn(c.W, 0), a.unturn(0, c.H), a.unturn(c.W, c.H))
	if on.X0 < c.W && on.X1 > 0 && on.Y0 < c.H && on.Y1 > 0 &&
		x0 < seen.X1 && x1 > seen.X0 && y0 < seen.Y1 && y1 > seen.Y0 {
		return
	}
	into := func(p0, p1, lo, hi float32) float32 {
		if p1-p0 > hi-lo {
			return (lo+hi)/2 - (p0+p1)/2
		}
		return max(lo-p0, 0) + min(hi-p1, 0)
	}
	a.panScreen(into(on.X0, on.X1, 70, c.W-70), into(on.Y0, on.Y1, 75, c.H-95))
	a.save()
}

// boxOf is the box about ps.
func boxOf(ps ...ui.Point) Rect {
	r := Rect{ps[0].X, ps[0].Y, ps[0].X, ps[0].Y}
	for _, p := range ps {
		r = Rect{min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X), max(r.Y1, p.Y)}
	}
	return r
}

// duplicateBoard copies the page i beside it, as addBoard would place the
// next.
func (a *app) duplicateBoard(i int) {
	a.restBoards()
	b := a.besideBoard(a.doc.Boards[i])
	a.doc.SetBoards(slices.Insert(slices.Clone(a.doc.Boards), i+1, b))
	a.afterChange()
	a.boardSel.Set(i + 1)
}

// The preview of the next page: while the pages are edited, where addBoard
// would put the next shows, the first too, with a plus; a tap on it adds
// the page there. A drag from it does as off the pages, and the pages
// and the handles lie over it.

// nextShown reports whether the next page's preview shows: not when the
// settings hide it, nor while a page
// is dragged out, which is the next itself.
func (a *app) nextShown() bool {
	return a.boardMode.Peek() && a.pagePreview.Peek() && !(a.bd.on && a.bd.hit.kind == hitNew && a.bd.hit.i >= 0)
}

// onNextBoard reports whether a tap at pt, which is on no page, adds the
// next page: anywhere on its preview, but with pages there, only on the
// plus of one in the middle of the canvas, which takes up most of it and
// would leave no room to tap off the pages.
func (a *app) onNextBoard(pt ui.Point) bool {
	if !a.nextShown() {
		return false
	}
	b, beside := a.nextBoard()
	x0, y0, x1, y1 := a.boardScreen(b)
	if !beside && len(a.doc.Boards) > 0 {
		cx, cy := (x0+x1)/2, (y0+y1)/2
		return sq(pt.X-cx)+sq(pt.Y-cy) <= sq(nextPlus/2+4)
	}
	return pt.X >= x0 && pt.X <= x1 && pt.Y >= y0 && pt.Y <= y1
}

// nextPlus is how wide the plus on the next page's preview is, in DIPs, at
// most.
const nextPlus = 44

// paintNext draws the next page's preview over r, the canvas; pages are the
// pages there, which it leaves clear.
func (a *app) paintNext(p *ui.Painter, r ui.Rect, pages []Rect) {
	b, _ := a.nextBoard()
	x0, y0, x1, y1 := a.boardScreen(b)
	x0, y0, x1, y1 = x0+r.X, y0+r.Y, x1+r.X, y1+r.Y
	in := ui.Rect{X: max(x0, r.X), Y: max(y0, r.Y)}
	in.W, in.H = min(x1, r.X+r.W)-in.X, min(y1, r.Y+r.H)-in.Y
	if in.W <= 0 || in.H <= 0 {
		return
	}
	dimShader.DrawInstances(p, shader.Instances{Rects: offPages(in, pages)}, shader.Options{Values: nextValues})
	dashBox(p, r, x0, y0, x1, y1, 1.5, nextLine)

	// The plus in its middle, on the canvas or not; none where a page lies
	// there.
	d := min(nextPlus, min(x1-x0, y1-y0)*0.6)
	if d < 16 {
		return
	}
	cx, cy := (x0+x1)/2, (y0+y1)/2
	for _, q := range pages {
		if cx >= q.X0 && cx <= q.X1 && cy >= q.Y0 && cy <= q.Y1 {
			return
		}
	}
	p.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, boardSelC, d/2)
	l, w := d*0.42, max(d/18, 1.5)
	p.Fill(ui.Rect{X: cx - l/2, Y: cy - w/2, W: l, H: w}, handleColor, w/2)
	p.Fill(ui.Rect{X: cx - w/2, Y: cy - l/2, W: w, H: l}, handleColor, w/2)
}

// boardJob is the export of the page b at the size the settings ask.
func (a *app) boardJob(b Board, name string) exportJob {
	long := float32(exportSizes[a.exportSize.Peek()])
	return a.jobFor(b.rect(), long/max(b.W, b.H), name)
}

// exportPages exports every page, numbered.
func (a *app) exportPages() { a.runExport(a.pageJobs(), true) }

// exportPagesZip exports every page, numbered, in one zip.
func (a *app) exportPagesZip() {
	name := a.docName.Peek()
	a.runSave(a.pageJobs(), func(jobs []exportJob, progress func(int)) error {
		return exportZip(name, jobs, progress)
	})
}

// pageJobs are the exports of every page, numbered.
func (a *app) pageJobs() []exportJob {
	jobs := make([]exportJob, len(a.doc.Boards))
	for i, b := range a.doc.Boards {
		jobs[i] = a.boardJob(b, fmt.Sprintf("page-%03d", i+1))
	}
	return jobs
}

// showPage fits the page i to the canvas.
func (a *app) showPage(i int) {
	b := a.doc.Boards[i]
	c := a.canvas.Bounds()
	z := min((c.W-140)/b.W, (c.H-170)/b.H)
	z = min(max(z, 0.02), 64)
	a.placeWorld(b.X+b.W/2, b.Y+b.H/2, c.W/2, c.H/2-10, z, a.angle)
	a.showZoom()
	a.canvas.Repaint()
	a.save()
}

// movePage moves the page i to j in the order.
func (a *app) movePage(i, j int) {
	a.restBoards()
	if j < 0 || j >= len(a.doc.Boards) {
		return
	}
	b := slices.Clone(a.doc.Boards)
	b[i], b[j] = b[j], b[i]
	a.doc.SetBoards(b)
	a.afterChange()
}

func (a *app) deletePage(i int) {
	a.restBoards()
	if i < 0 || i >= len(a.doc.Boards) {
		return
	}
	a.doc.SetBoards(slices.Delete(slices.Clone(a.doc.Boards), i, i+1))
	a.afterChange()
}

// The tab above a page's top left shows its number; the select tool drags
// the page by it.

const tabW, tabH = 26, 17

func (a *app) pageTab(i int) ui.Rect {
	b := a.doc.Boards[i]
	x, y := b.X*a.view.Zoom+a.view.TX, b.Y*a.view.Zoom+a.view.TY
	return ui.Rect{X: x, Y: y - tabH, W: tabW, H: tabH}
}

// pageAt returns the page whose tab is at pt, or -1.
func (a *app) pageAt(pt ui.Point) int {
	for i := len(a.doc.Boards) - 1; i >= 0; i-- {
		t := a.pageTab(i)
		if pt.X >= t.X && pt.X <= t.X+t.W && pt.Y >= t.Y && pt.Y <= t.Y+t.H {
			return i
		}
	}
	return -1
}

func (a *app) pageDragBegin(i int, pt ui.Point) {
	a.pageDrag, a.pageGrab, a.pageFrom = i, pt, a.doc.Boards[i]
}

func (a *app) pageDragMove(pt ui.Point) {
	b := a.pageFrom
	b.X += (pt.X - a.pageGrab.X) / a.view.Zoom
	b.Y += (pt.Y - a.pageGrab.Y) / a.view.Zoom
	a.doc.Boards[a.pageDrag] = b // shown; made undoable at the end
	a.canvas.Repaint()
}

func (a *app) pageDragEnd(canceled bool) {
	i := a.pageDrag
	a.pageDrag = -1
	moved := a.doc.Boards[i]
	a.doc.Boards[i] = a.pageFrom
	if canceled || moved == a.pageFrom {
		a.canvas.Repaint()
		return
	}
	b := slices.Clone(a.doc.Boards)
	b[i] = moved
	a.doc.SetBoards(b)
	a.afterChange()
}

var (
	pageLine  = s.RGBA(38, 38, 42, 0.35)
	pageText  = s.RGBA(38, 38, 42, 0.6)
	boardDim  = s.RGBA(30, 28, 24, 0.06)
	boardSelC = s.RGB(38, 110, 230)
	pageLabel = s.Of(s.FontSize(11))
	dimValues = dimShader.NewValues().Color(dimShader.Uniform("Dim"), boardDim)

	nextLine   = s.RGBA(38, 110, 230, 0.6)
	nextValues = dimShader.NewValues().Color(dimShader.Uniform("Dim"), s.RGBA(38, 110, 230, 0.07))
)

// paintBoards draws the pages, and while they are edited, the one
// selected with its handles; r is the canvas.
func (a *app) paintBoards(p *ui.Painter, r ui.Rect) {
	editing := a.boardMode.Peek()
	if editing {
		// The paper off the pages dimmed a little, so they stand out.
		pages := make([]Rect, len(a.doc.Boards))
		for i, b := range a.doc.Boards {
			x0, y0, x1, y1 := a.boardScreen(b)
			pages[i] = Rect{x0 + r.X, y0 + r.Y, x1 + r.X, y1 + r.Y}
		}
		dimShader.DrawInstances(p, shader.Instances{Rects: offPages(r, pages)}, shader.Options{Values: dimValues})
		if a.nextShown() {
			a.paintNext(p, r, pages)
		}
	}
	sel := a.boardSel.Peek()
	for i, b := range a.doc.Boards {
		x0, y0, x1, y1 := a.boardScreen(b)
		x0, y0, x1, y1 = x0+r.X, y0+r.Y, x1+r.X, y1+r.Y
		if x1 < r.X || y1 < r.Y-tabH || x0 > r.X+r.W || y0 > r.Y+r.H {
			continue
		}
		line, tab, text := pageLine, s.RGBA(38, 38, 42, 0.07), pageText
		if editing && i == sel {
			line, tab, text = boardSelC, boardSelC, s.RGB(255, 255, 255)
		}
		w := float32(1)
		if editing && i == sel {
			w = 2
		}
		strokeBox(p, x0, y0, x1, y1, w, line)
		t := a.pageTab(i)
		p.Fill(ui.Rect{X: r.X + t.X, Y: r.Y + t.Y, W: t.W, H: t.H}, tab, 4)
		l := p.ShapeText(fmt.Sprint(i+1), pageLabel, 0)
		p.Text(l, r.X+t.X+(t.W-l.Width)/2, r.Y+t.Y+(t.H-l.Height)/2, text)
		if editing && i == sel {
			xs, ys := [3]float32{x0, (x0 + x1) / 2, x1}, [3]float32{y0, (y0 + y1) / 2, y1}
			for hy := range 3 {
				for hx := range 3 {
					if hx == 1 && hy == 1 {
						continue
					}
					const n = handleSize
					h := ui.Rect{X: xs[hx] - n/2, Y: ys[hy] - n/2, W: n, H: n}
					p.Fill(h, boardSelC, n/2)
					p.Fill(ui.Rect{X: h.X + 2, Y: h.Y + 2, W: h.W - 4, H: h.H - 4}, handleColor, n/2-2)
				}
			}
		}
	}
}

// offPages is r less the pages, in rectangles: rows of them between the
// pages' tops and bottoms. Where two pages lie over each other counts as
// off them, three as on, and so on.
//
// Rectangles, not a path: MyGo draws a path's mask on the CPU, as large as
// the canvas here, and anew each frame the canvas's box changes, as it does
// while the view turns.
func offPages(r ui.Rect, pages []Rect) []ui.Rect {
	ys := []float32{r.Y, r.Y + r.H}
	for _, b := range pages {
		for _, y := range [2]float32{b.Y0, b.Y1} {
			if y > r.Y && y < r.Y+r.H {
				ys = append(ys, y)
			}
		}
	}
	slices.Sort(ys)
	ys = slices.Compact(ys)
	var out []ui.Rect
	var xs []float32
	for i := range len(ys) - 1 {
		y0, y1 := ys[i], ys[i+1]
		// The sides of the canvas and of the pages in the row, in order:
		// between each two of them, off the pages.
		xs = append(xs[:0], r.X, r.X+r.W)
		for _, b := range pages {
			if b.Y0 <= y0 && b.Y1 >= y1 {
				xs = append(xs, min(max(b.X0, r.X), r.X+r.W), min(max(b.X1, r.X), r.X+r.W))
			}
		}
		slices.Sort(xs)
		for k := 0; k < len(xs); k += 2 {
			if xs[k+1] > xs[k] {
				out = append(out, ui.Rect{X: xs[k], Y: y0, W: xs[k+1] - xs[k], H: y1 - y0})
			}
		}
	}
	return out
}

// strokeBox draws the outline of a box, w wide about its edges, as four
// lines: a path's mask would take as many pixels as the box holds.
func strokeBox(p *ui.Painter, x0, y0, x1, y1, w float32, c s.Color) {
	h := w / 2
	p.Fill(ui.Rect{X: x0 - h, Y: y0 - h, W: x1 - x0 + w, H: w}, c, 0)
	p.Fill(ui.Rect{X: x0 - h, Y: y1 - h, W: x1 - x0 + w, H: w}, c, 0)
	p.Fill(ui.Rect{X: x0 - h, Y: y0 + h, W: w, H: y1 - y0 - w}, c, 0)
	p.Fill(ui.Rect{X: x1 - h, Y: y0 + h, W: w, H: y1 - y0 - w}, c, 0)
}

// dashBox draws the outline of a box as strokeBox does, dashed, where it is
// in r: far zoomed in, most of the dashes are not.
func dashBox(p *ui.Painter, r ui.Rect, x0, y0, x1, y1, w float32, c s.Color) {
	const on, period = 7, 12
	h := w / 2
	// The dashes from a to b, those between lo and hi.
	dashes := func(a, b, lo, hi float32, fill func(at, l float32)) {
		k := math.Floor(float64(max(lo-a, 0)) / period)
		for at := float64(a) + k*period; at < float64(min(b, hi)); at += period {
			fill(float32(at), min(on, b-float32(at)))
		}
	}
	for _, y := range [2]float32{y0, y1} {
		if y > r.Y-w && y < r.Y+r.H+w {
			dashes(x0, x1, r.X, r.X+r.W, func(at, l float32) { p.Fill(ui.Rect{X: at, Y: y - h, W: l, H: w}, c, 0) })
		}
	}
	for _, x := range [2]float32{x0, x1} {
		if x > r.X-w && x < r.X+r.W+w {
			dashes(y0, y1, r.Y, r.Y+r.H, func(at, l float32) { p.Fill(ui.Rect{X: x - h, Y: at, W: w, H: l}, c, 0) })
		}
	}
}

// boardBar is the bar at the bottom while the pages are edited.
func (a *app) boardBar() {
	ui.Show(a.boardMode, func() {
		// Centered at the bottom, 820 wide at most: in a narrow window (Split
		// View) as wide as it is, its controls going onto more lines.
		ui.Row().Style(s.Position(s.Absolute), s.Bottom(18), s.Left(12), s.Right(12), s.Justify(s.Center)).Children(func() {
			a.boardBarPanel()
		})
	})
	a.boardBarLeave()
	// The next page's preview goes by these.
	ui.Effect(func() {
		a.frameRatio.Get()
		a.pageFlow.Get()
		a.pagePreview.Get()
		a.canvas.Repaint()
	})
}

func (a *app) boardBarPanel() {
	a.panel(ui.Row()).Style(s.Position(s.Relative), s.MaxWidth(820), s.Width(s.Fill), s.Wrap(true),
		s.Padding(6, 8), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Dynamic(func() {
			i := a.boardSel.Get()
			a.pageCount.Get()
			if i < 0 || i >= len(a.doc.Boards) {
				ui.Segmented(a.frameRatio, locales.RatioA4Portrait(), locales.RatioA4Landscape(), locales.RatioSquare(), "16:9").Label(locales.NewPageRatio())
				ui.Spacer()
				if !a.phone || a.pencilSeen { // a finger moves the paper
					ui.Text(locales.DragToCreate()).Style(s.FontSize(12), s.TextColor(inkSoft))
				}
				ui.PrimaryButton(locales.AddPage()).OnClick(a.addBoard)
				return
			}
			ui.Text(locales.PageN(i+1)).Style(s.FontSize(13), s.TextColor(ink), s.Padding(0, 6))
			iconButton(iconUp, locales.MoveEarlier()).Disabled(i == 0).OnClick(func() {
				a.movePage(i, i-1)
				a.boardSel.Set(i - 1)
			})
			iconButton(iconDown, locales.MoveLater()).Disabled(i == len(a.doc.Boards)-1).OnClick(func() {
				a.movePage(i, i+1)
				a.boardSel.Set(i + 1)
			})
			ui.Spacer()
			ui.Button(locales.Export()).Disabled(func() bool { return a.exporting.Get() != "" }).OnClick(func() {
				a.runExport([]exportJob{a.boardJob(a.doc.Boards[i], fmt.Sprintf("page-%03d", i+1))}, false)
			})
			ui.Button(locales.Duplicate()).OnClick(func() { a.duplicateBoard(i) })
			iconButton(iconTrash, locales.DeleteKey()).OnClick(func() { a.deletePage(i) })
		})
		// Kept together at the right, on a line of their own where all does
		// not fit.
		ui.Row().Style(s.MarginLeft(s.AutoMargin), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			// With a page selected or none: a finger or the pencil selects a
			// page and moves it in one go.
			ui.Switch(a.moveArt, locales.MoveArt()).Style(s.Height(32), s.FontSize(13), s.TextColor(ink))
			ui.Box().Style(s.Width(1), s.Height(22), s.Background(s.RGBA(0, 0, 0, 0.08)))
			ui.Button(locales.Done()).OnClick(a.stopBoards)
		})
	})
}

func (a *app) boardBarLeave() {
	// Choosing a drawing tool leaves the pages.
	ui.Effect(func() {
		a.tool.Get()
		if a.boardMode.Peek() {
			a.stopBoards()
		}
	})
}

// pagesPanel is the list of pages, in a popover from anchor.
func (a *app) pagesPanel(anchor ui.Element, open *ui.Signal[bool], side ui.Side) {
	a.popover(anchor, open, func(p ui.Element) {
		p.Style(s.Padding(8), s.Gap(2), s.Width(232))
		// Made anew as the pages change: the popover's content is made once
		// as it opens.
		ui.Dynamic(func() {
			n := a.pageCount.Get()
			if n == 0 {
				ui.Text(locales.PagesEmpty()).
					Style(s.TextColor(inkSoft), s.FontSize(12), s.Padding(6))
				ui.Button(locales.EditArtboards()).Style(s.Width(s.Fill)).OnClick(func() {
					open.Set(false)
					a.startBoards()
				})
				return
			}
			for i := range n {
				ui.Row().Style(s.Align(s.Center), s.Gap(0)).Children(func() {
					ui.Button(locales.PageN(i+1)).Style(iconBtn, s.Width(s.Auto), s.Grow(1),
						s.Justify(s.Start), s.Padding(0, 8), s.FontSize(13), s.TextColor(ink)).
						OnClick(func() {
							a.showPage(i)
							if a.boardMode.Peek() {
								a.boardSel.Set(i)
							}
						})
					iconButton(iconUp, locales.MoveEarlier()).Style(s.Width(28)).Disabled(i == 0).OnClick(func() { a.movePage(i, i-1) })
					iconButton(iconDown, locales.MoveLater()).Style(s.Width(28)).Disabled(i == n-1).OnClick(func() { a.movePage(i, i+1) })
					iconButton(iconTrash, locales.Delete()).Style(s.Width(28)).OnClick(func() { a.deletePage(i) })
				})
			}
			ui.Box().Style(rule, s.Width(s.Fill))
			ui.Button(locales.ExportAll(n)).Style(s.Width(s.Fill)).
				Disabled(func() bool { return a.exporting.Get() != "" }).
				OnClick(func() {
					open.Set(false)
					a.exportPages()
				})
			ui.Button(locales.ExportZip()).Style(s.Width(s.Fill), s.MarginTop(4)).
				Disabled(func() bool { return a.exporting.Get() != "" }).
				OnClick(func() {
					open.Set(false)
					a.exportPagesZip()
				})
		})
	}, ui.Placement{Side: side, Align: s.Start, Offset: 8})
}
