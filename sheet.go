package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// sheet is the paper and the strokes as the canvas shows them, in one
// picture of the canvas's pixels. While neither the view nor the drawing
// changes, as the pen draws or the eraser moves, a frame shows it rather
// than work out the paper's grain and lay the tiles over the whole screen
// again, which on a turned view takes an iPad longer than a frame.
type sheet struct {
	cv *ui.Canvas
	// last is what the frame before showed, and drawn what cv holds.
	last, drawn sheetKey
	draws       int // for tests
}

// sheetKey is all that the sheet's picture depends on.
type sheetKey struct {
	doc         *Document
	version     int
	view        View
	angle       float32
	w, h        int // in device pixels
	scale       float32
	accelerated bool // the paper's grain shows
}

// showSheet shows the sheet's picture over r, making it first if need be,
// and reports whether it did: not on a frame that shows something else
// than the one before, as while panning, when a picture would serve once;
// nor while the tiles show scaled, a zoom going on.
func (a *app) showSheet(p *ui.Painter, r ui.Rect) bool {
	sc := p.Scale()
	sh := &a.cache.sheet
	key := sheetKey{
		doc: a.doc, version: a.doc.version, view: a.view, angle: a.angle,
		w: int(math.Round(float64(r.W * sc))), h: int(math.Round(float64(r.H * sc))),
		scale: sc, accelerated: p.Accelerated(),
	}
	same := key == sh.last
	sh.last = key
	if !same || key.w <= 0 || key.h <= 0 || a.two.on ||
		a.cache.zoom != a.view.Zoom*sc || a.cache.version != a.doc.version {
		return false
	}
	if sh.cv == nil || sh.drawn != key {
		if sh.cv != nil {
			if w, h := sh.cv.Size(); w != key.w || h != key.h {
				sh.cv = nil
			}
		}
		if sh.cv == nil {
			sh.cv = ui.NewCanvas(key.w, key.h)
		}
		sh.drawn = key
		sh.draws++
		sh.cv.Draw(p, func(cp *ui.Painter) {
			// The canvas's units are device pixels: the view in them. Set in
			// here, as MyGo may call this again later in the frame.
			saved := a.view
			a.view = View{TX: saved.TX * sc, TY: saved.TY * sc, Zoom: saved.Zoom * sc}
			defer func() { a.view = saved }()
			a.paintTurned(cp, ui.Rect{W: float32(key.w), H: float32(key.h)}, func(r ui.Rect) { a.paintSheet(cp, r) })
		})
	}
	p.ImageRegion(sh.cv.Bitmap(), ui.Rect{W: float32(key.w), H: float32(key.h)},
		ui.Rect{X: r.X, Y: r.Y, W: float32(key.w) / sc, H: float32(key.h) / sc})
	return true
}
