package main

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// The drawing in a page moves with it, when the bar says so (moveArt): the
// strokes in it, whole, none cut at its edge. Like the lasso's, the move is
// strokes added where they get to and those before erased, with the page in
// one undoable change.

// pageArt is the drawing in a page while the page is dragged. The sheet stays
// as it is under it, without these strokes: they are drawn once, in tiles of
// their own, which move with the page as in a pan.
type pageArt struct {
	idx   []int     // the strokes, in Document.Strokes
	doc   *Document // copies of them alone, to draw
	cache cache
}

// pageOf returns the page the stroke is in, or -1: the page with the most of
// its samples, at least half, the one on top if as many are in two. But where
// pages lie over each other, a stroke stays with the page it was in before one
// of them moved there (home), or a page dropped a little over another, then
// moved off it, would leave its strokes behind or take the other's.
func (d *Document) pageOf(s *Stroke) int {
	if s.home != (Board{}) {
		if i := slices.Index(d.Boards, s.home); i >= 0 {
			return i
		}
	}
	page, most, pts := -1, 1, s.shownPts()
	for i, b := range d.Boards {
		r := b.rect()
		if !s.bounds.Intersects(r) {
			continue
		}
		in := 0
		for _, p := range pts {
			if p.X >= r.X0 && p.X <= r.X1 && p.Y >= r.Y0 && p.Y <= r.Y1 {
				in++
			}
		}
		if 2*in >= len(pts) && in >= most {
			page, most = i, in
		}
	}
	return page
}

// liftArt takes the strokes in the page i off the sheet, to move with it: on
// all the layers, those hidden too, that they stay in register. It returns nil
// for none.
func (a *app) liftArt(i int) *pageArt {
	art := &pageArt{doc: &Document{Layers: a.doc.Layers, Paper: a.doc.Paper}}
	for n, st := range a.doc.Strokes {
		if st.deleted {
			continue
		}
		page := a.doc.pageOf(st)
		if page < 0 {
			continue
		}
		st.home = a.doc.Boards[page]
		if page != i {
			continue
		}
		st.ensure()
		c := *st
		art.idx = append(art.idx, n)
		art.doc.Strokes = append(art.doc.Strokes, &c)
		st.hidden = true
		a.doc.touch(st)
	}
	if len(art.idx) == 0 {
		return nil
	}
	return art
}

// putBack puts the strokes back on the sheet, where they were.
func (a *app) putBack(art *pageArt) {
	for _, i := range art.idx {
		st := a.doc.Strokes[i]
		st.hidden = false
		a.doc.touch(st)
	}
}

// movedArt returns the strokes moved as their page is, from from to to.
func (a *app) movedArt(art *pageArt, from, to Board) []*Stroke {
	out := make([]*Stroke, len(art.idx))
	for n, i := range art.idx {
		out[n] = a.doc.Strokes[i].transformed(1, to.X-from.X, to.Y-from.Y)
		out[n].home = to
	}
	return out
}

// paintArt draws the strokes moving with the page dragged, over r, the canvas.
func (a *app) paintArt(p *ui.Painter, r ui.Rect) {
	art := a.bd.art
	if art == nil {
		return
	}
	b, v := a.doc.Boards[a.bd.hit.i], a.view
	v.TX += (b.X - a.bd.from.X) * v.Zoom
	v.TY += (b.Y - a.bd.from.Y) * v.Zoom
	art.cache.hold, art.cache.turned = a.two.on, a.angle != 0
	art.cache.draw(p, r, v, art.doc)
}

// restBoards puts a page being dragged back, before the drawing changes in
// another way: a button pressed, or a key, during the drag.
func (a *app) restBoards() {
	if a.bd.on {
		a.boardEnd(a.bd.last, true)
	}
}
