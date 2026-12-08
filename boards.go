package main

import (
	"fmt"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Pages (boards): rectangles of the drawing kept with it, each exported as
// a picture, numbered in order, as the pages of a manga's storyboard.
//
// Framing shows a guide of a page's proportions at the middle of the
// canvas, the drawing moving under it as it pans and zooms: the guide is
// exported as it is, or added as a page. A guide keeps its size in the
// world while it shows, that of the last page when it has the same
// proportions, so that the pages come out the same size; adding a page
// moves the view on to where the next one goes.

// frameRatio is a page's proportions, width to height.
type frameRatio struct {
	name string
	w, h float32
}

var frameRatios = []frameRatio{
	{"A4 縦", 1, math.Sqrt2},
	{"A4 横", math.Sqrt2, 1},
	{"正方形", 1, 1},
	{"16:9", 16, 9},
}

// pageFlows are where the next page goes from the last.
var pageFlows = []string{"左へ（漫画）", "右へ", "下へ"}

// startFraming shows the guide.
func (a *app) startFraming() {
	a.clearSelection()
	a.fitFrame()
	a.framing.Set(true)
	a.canvas.Repaint()
}

func (a *app) stopFraming() {
	a.framing.Set(false)
	a.canvas.Repaint()
}

// fitFrame sizes the guide in the world: as the last page, when it has
// the guide's proportions, else as large as the canvas takes at this zoom.
func (a *app) fitFrame() {
	r := frameRatios[a.frameRatio.Peek()]
	if n := len(a.doc.Boards); n > 0 {
		b := a.doc.Boards[n-1]
		if abs32(b.W/b.H-r.w/r.h) < 0.01*r.w/r.h {
			a.frameW, a.frameH = b.W, b.H
			return
		}
	}
	c := a.canvas.Bounds()
	// Room for the bars above and below.
	aw, ah := max(c.W-140, 100), max(c.H-170, 100)
	k := min(aw/r.w, ah/r.h)
	a.frameW, a.frameH = r.w*k/a.view.Zoom, r.h*k/a.view.Zoom
}

// frameWorld is the guide in world units: centered on the canvas.
func (a *app) frameWorld() Board {
	c := a.canvas.Bounds()
	cx, cy := a.view.ToWorld(c.W/2, c.H/2-10)
	return Board{cx - a.frameW/2, cy - a.frameH/2, a.frameW, a.frameH}
}

// addPage adds the guide as a page and moves the view on to the next.
func (a *app) addPage() {
	b := a.frameWorld()
	a.doc.SetBoards(append(slices.Clip(a.doc.Boards), b))
	gap := 0.06 * min(b.W, b.H)
	var dx, dy float32
	switch a.pageFlow.Peek() {
	case 0:
		dx = -(b.W + gap)
	case 1:
		dx = b.W + gap
	default:
		dy = b.H + gap
	}
	a.view.TX -= dx * a.view.Zoom
	a.view.TY -= dy * a.view.Zoom
	a.afterChange()
}

// exportFrame exports what the guide shows.
func (a *app) exportFrame() {
	b := a.frameWorld()
	a.runExport([]exportJob{a.boardJob(b, "hashpaper")}, false)
}

// boardJob is the export of the page b at the size the settings ask.
func (a *app) boardJob(b Board, name string) exportJob {
	long := float32(exportSizes[a.exportSize.Peek()])
	return a.jobFor(b.rect(), long/max(b.W, b.H), name)
}

// exportPages exports every page, numbered.
func (a *app) exportPages() {
	if len(a.doc.Boards) == 0 {
		return
	}
	jobs := make([]exportJob, len(a.doc.Boards))
	for i, b := range a.doc.Boards {
		jobs[i] = a.boardJob(b, fmt.Sprintf("page-%03d", i+1))
	}
	a.runExport(jobs, true)
}

// showPage fits the page i to the canvas.
func (a *app) showPage(i int) {
	b := a.doc.Boards[i]
	c := a.canvas.Bounds()
	z := min((c.W-140)/b.W, (c.H-170)/b.H)
	z = min(max(z, 0.02), 64)
	a.view = View{Zoom: z, TX: c.W/2 - (b.X+b.W/2)*z, TY: c.H/2 - 10 - (b.Y+b.H/2)*z}
	a.zoomText.Set(fmt.Sprintf("%.0f%%", z*100))
	a.canvas.Repaint()
	a.save()
}

// movePage moves the page i to j in the order.
func (a *app) movePage(i, j int) {
	if j < 0 || j >= len(a.doc.Boards) {
		return
	}
	b := slices.Clone(a.doc.Boards)
	b[i], b[j] = b[j], b[i]
	a.doc.SetBoards(b)
	a.afterChange()
}

func (a *app) deletePage(i int) {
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
	frameDim  = s.RGBA(30, 28, 24, 0.10)
	pageLabel = s.Of(s.FontSize(11))
)

// paintBoards draws the pages and the guide; r is the canvas.
func (a *app) paintBoards(p *ui.Painter, r ui.Rect) {
	v := a.view
	for i, b := range a.doc.Boards {
		x0, y0 := r.X+b.X*v.Zoom+v.TX, r.Y+b.Y*v.Zoom+v.TY
		x1, y1 := x0+b.W*v.Zoom, y0+b.H*v.Zoom
		if x1 < r.X || y1 < r.Y-tabH || x0 > r.X+r.W || y0 > r.Y+r.H {
			continue
		}
		var box ui.Path
		box.MoveTo(x0, y0).LineTo(x1, y0).LineTo(x1, y1).LineTo(x0, y1).Close()
		p.StrokePath(&box, 1, pageLine)
		t := a.pageTab(i)
		p.Fill(ui.Rect{X: r.X + t.X, Y: r.Y + t.Y, W: t.W, H: t.H}, s.RGBA(38, 38, 42, 0.07), 4)
		l := p.ShapeText(fmt.Sprint(i+1), pageLabel, 0)
		p.Text(l, r.X+t.X+(t.W-l.Width)/2, r.Y+t.Y+(t.H-l.Height)/2, pageText)
	}
	if a.framing.Peek() {
		f := a.frameWorld()
		x0, y0 := r.X+f.X*v.Zoom+v.TX, r.Y+f.Y*v.Zoom+v.TY
		x1, y1 := x0+f.W*v.Zoom, y0+f.H*v.Zoom
		// Dim what the guide leaves out.
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: max(y0-r.Y, 0)}, frameDim, 0)
		p.Fill(ui.Rect{X: r.X, Y: y1, W: r.W, H: max(r.Y+r.H-y1, 0)}, frameDim, 0)
		p.Fill(ui.Rect{X: r.X, Y: y0, W: max(x0-r.X, 0), H: y1 - y0}, frameDim, 0)
		p.Fill(ui.Rect{X: x1, Y: y0, W: max(r.X+r.W-x1, 0), H: y1 - y0}, frameDim, 0)
		var box ui.Path
		box.MoveTo(x0, y0).LineTo(x1, y0).LineTo(x1, y1).LineTo(x0, y1).Close()
		p.StrokePath(&box, 1, ink)
	}
}

// frameBar is the bar under the guide while framing.
func (a *app) frameBar() {
	ui.Show(a.framing, func() {
		const w = 520
		ui.Row().Style(panel, s.Bottom(18), s.Left(s.Percent(50)), s.Translate(-w/2, 0), s.Width(w),
			s.Padding(6, 8), s.Gap(8)).Children(func() {
			ui.Segmented(a.frameRatio, "A4 縦", "A4 横", "正方形", "16:9").Label("比率")
			ui.Spacer()
			ui.Button("書き出し").OnClick(a.exportFrame).Disabled(func() bool { return a.exporting.Get() != "" })
			ui.PrimaryButton("ページに追加").OnClick(a.addPage)
			iconButton(iconX, "閉じる (Esc)").OnClick(a.stopFraming)
		})
	})
	ui.Effect(func() {
		a.frameRatio.Get()
		if a.framing.Peek() {
			a.fitFrame()
			a.canvas.Repaint()
		}
	})
}

// pagesPanel is the list of pages, in a popover from anchor.
func (a *app) pagesPanel(anchor ui.Element, open *ui.Signal[bool], side ui.Side) {
	ui.Popover(anchor, open, func(p ui.Element) {
		p.Style(s.Padding(8), s.Gap(2), s.Width(220), s.Radius(10))
		n := a.pageCount.Get()
		if n == 0 {
			ui.Text("ページはまだありません。切り抜き（✂）の枠から追加できます。").
				Style(s.TextColor(inkSoft), s.FontSize(12), s.Padding(6))
			return
		}
		for i := range n {
			ui.Row().Style(s.Align(s.Center), s.Gap(0)).Children(func() {
				ui.Button(fmt.Sprintf("ページ %d", i+1)).Style(iconBtn, s.Width(s.Auto), s.Grow(1),
					s.Justify(s.Start), s.Padding(0, 8), s.FontSize(13), s.TextColor(ink)).
					OnClick(func() { a.showPage(i) })
				iconButton(iconUp, "前へ").Style(s.Width(28)).Disabled(i == 0).OnClick(func() { a.movePage(i, i-1) })
				iconButton(iconDown, "後ろへ").Style(s.Width(28)).Disabled(i == n-1).OnClick(func() { a.movePage(i, i+1) })
				iconButton(iconTrash, "削除").Style(s.Width(28)).OnClick(func() { a.deletePage(i) })
			})
		}
		ui.Box().Style(rule, s.Width(s.Fill))
		ui.Button(fmt.Sprintf("すべて書き出し（%d枚）", n)).Style(s.Width(s.Fill)).
			Disabled(func() bool { return a.exporting.Get() != "" }).
			OnClick(func() {
				open.Set(false)
				a.exportPages()
			})
	}, ui.Placement{Side: side, Align: s.Start, Offset: 8})
}
