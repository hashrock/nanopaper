package main

import (
	"io"
	"log"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nanopaper/modules/cloud"
	"nanopaper/modules/pencil"
)

// Tool is what the pen does.
type Tool int

const (
	ToolPencil Tool = 0
	ToolInk    Tool = 1
	ToolEraser Tool = 2
	ToolSelect Tool = 3
	ToolFill   Tool = 4
)

type app struct {
	doc   *Document
	view  View
	cache cache
	live  batch
	// liveDraw draws the stroke being drawn.
	liveDraw liveDraw
	saver    *saver

	canvas ui.Element
	// floats are the panels over the canvas, and overlays what opens over it
	// (controls.go); penOff is a touch of the pencil that went down on them,
	// which they take.
	floats   []ui.Element
	overlays []*overlay
	penOff   bool
	// penDown is the pencil down, since penAt its last sample: what it does
	// is its own, whatever the hand with it touches (penHolds).
	penDown bool
	penAt   time.Time

	tool *ui.Signal[int]
	size *ui.Signal[float64]
	// color is the color drawn with, and palette those to choose from
	// (color.go); mixOpen shows what makes one (mixer.go).
	color   *ui.Signal[[3]uint8]
	palette *ui.Signal[[][3]uint8]
	mixOpen *ui.Signal[bool]
	// pickOn: the next press on the canvas, pick, takes its color (pick.go).
	pickOn *ui.Signal[bool]
	pick   picking
	// opacity is the opacity drawn with, and layerOpacity that of the layer
	// drawn on, of 100; fadeFrom is the layers before its slider was dragged,
	// while it is (opacity.go).
	opacity, layerOpacity *ui.Signal[float64]
	fadeFrom              []Layer
	// layer is the ID of the layer drawn on; layersVer changes as the
	// layers might have (layers.go).
	layer     *ui.Signal[int]
	layersVer *ui.Signal[int]
	// layersOpen shows the layers' popover.
	layersOpen *ui.Signal[bool]
	// filling is the shape being drawn to fill, in world units; fillLast
	// its last corner, in DIPs (fill.go).
	filling  []Point
	fillLast ui.Point
	// zoomText and history are what the toolbar shows.
	zoomText *ui.Signal[string]
	canUndo  *ui.Signal[bool]
	canRedo  *ui.Signal[bool]
	hasSel   *ui.Signal[bool]
	// exporting is what the export button says while it works, "" when
	// idle.
	exporting    *ui.Signal[string]
	importing    *ui.Signal[bool] // choosing files to import (transfer.go)
	toOpen       []string         // files the system opened with the app, before it was up
	picturesHeld bool             // no picture is drawn, of an export or a thumbnail (tests)

	sel selection

	// toolSide is where the tools are: 0 at the left, 1 at the right.
	toolSide *ui.Signal[int]
	// uiHidden: the controls are hidden (hide.go).
	uiHidden     *ui.Signal[bool]
	settingsOpen *ui.Signal[bool]
	settingsTab  *ui.Signal[int]
	// penCurve shapes the pen's pressure, curve is its dialog and penRaw
	// the pencil's pressure before it (pencurve.go).
	penCurve *ui.Signal[penCurve]
	curve    curveEdit
	penRaw   float32
	// dataDir is where the drawing and the settings are kept, "" for none.
	dataDir string

	// Settings of exports: the longest side of a page (an index of
	// exportSizes) and where the next page goes (of pageFlows).
	exportSize *ui.Signal[int]
	exportBack *ui.Signal[int] // a Backdrop
	pageFlow   *ui.Signal[int]
	// pagePreview shows the next page's preview while the pages are edited.
	pagePreview *ui.Signal[bool]
	// moveArt moves the drawing in a page with it (pageart.go).
	moveArt *ui.Signal[bool]

	// Editing the pages (artboards, boards.go): boardSel is the page
	// selected (-1 for none), bd a page dragged; a page added has the
	// proportions frameRatios[frameRatio].
	boardMode  *ui.Signal[bool]
	boardSel   *ui.Signal[int]
	bd         boardDrag
	frameRatio *ui.Signal[int]
	// pageCount is how many pages there are, for the controls.
	pageCount *ui.Signal[int]
	// A page dragged by its tab: its index (-1 for none), where the
	// pointer took it and where the page was.
	pageDrag int
	pageGrab ui.Point
	pageFrom Board
	// unitPx is the display's pixels per DIP, as the canvas last drew.
	unitPx float32

	// The stroke being drawn, in world coordinates.
	cur *Stroke
	// predicted is the tail of samples the pencil predicts, drawn with the
	// live stroke but never kept.
	predicted []Point

	// eraseParts: the eraser takes the parts of strokes it touches (1,
	// cut.go), or all of each (0).
	eraseParts *ui.Signal[int]
	// Erasing: the strokes erased by this drag, whole or in part, and the
	// eraser's circle.
	erasing    []int
	partly     bool // eraseParts, as this drag began
	eraserAt   ui.Point
	showEraser bool
	// turnOff is where paintTurned moved the canvas's corner to, in the
	// unturned view, while it paints the turned world: a point of the
	// unturned view paints at the rectangle's corner less it.
	turnOff ui.Point

	// Panning with a finger, the middle button or Space held.
	panning   bool
	panLast   ui.Point
	panStart  ui.Point // where a finger panning went down
	panFar    bool     // it went off from there: no tap
	spaceHeld bool
	pinchAt   ui.Point
	pinchT    time.Time

	// iPad: the Apple Pencil's samples come from the native module.
	tracker  pencil.Tracker
	watching io.Closer
	tapping  io.Closer
	penTaps  io.Closer
	// On a touchscreen (iPad): pencilOnly has fingers pan, the pencil alone
	// drawing; else a finger draws too, as at first, until a pencil is
	// seen (pencilSeen) and the app goes over to it. touchDrawing is a
	// stroke (or an erase, a lasso) a finger started.
	touchscreen bool
	// phone: an iPhone, whose controls leave out the pencil's (penControls).
	phone        bool
	pencilOnly   *ui.Signal[int] // 1: pencil only
	pencilSeen   bool
	touchDrawing bool
	// prevTool is the tool before this one, which a double tap on the
	// pencil goes back to; lastTool the one shown, to tell it.
	prevTool, lastTool Tool
	sizeOpen           *ui.Signal[bool]
	fingerW            io.Closer
	// Two fingers on iPad (gesture.go), once a finger went down on the
	// canvas.
	// pencilSmooth: the pencil draws without the paper's grain (1) or
	// with it (0).
	pencilSmooth *ui.Signal[int]
	// paper is the paper of the drawing shown (Document.Paper).
	paper       *ui.Signal[int]
	two         twoFingers
	fingersDown int
	// manyFingers: more than one finger has been down since the first of
	// those down, or last down, landed.
	manyFingers    bool
	fingerOnCanvas bool
	// touchView is the view as a finger last touched, which a tap of
	// fingers puts back.
	touchView  *View
	touchAngle float32
	// angle is how far the view is turned, clockwise in radians
	// (rotate.go); turnTo where a trackpad's turning has got to, unsnapped.
	angle, turnTo float32

	// The library of drawings (library.go) and the one shown; the
	// gallery (gallery.go).
	lib         library
	current     string
	docName     *ui.Signal[string]
	galleryOpen *ui.Signal[bool]
	drawings    []drawingInfo
	drawingsVer *ui.Signal[int] // changes as drawings do
	thumbs      map[string]*ui.Bitmap
	thumbing    sync.WaitGroup // thumbnails being written
	thumbsNow   bool           // written before going on (tests)
	renameOpen  *ui.Signal[bool]
	renameText  *ui.Signal[string]
	renaming    string
	deleteOpen  *ui.Signal[bool]
	deleteName  *ui.Signal[string]
	deleting    string
	uictx       *ui.Context

	// Syncing with iCloud (sync.go): whether the user has it on, what the
	// settings say of it, and it running. newFolder is nil where there is
	// none, as on a Mac.
	syncOn    *ui.Signal[bool]
	syncText  *ui.Signal[string]
	syncing   *syncLoop
	syncAlone sync.Mutex
	newFolder func() (cloud.Folder, error)

	perf *perfRun // HASHPAPER_PERF: measuring frames

	// smooth filters the live stroke's samples; sampleT is the time of the
	// sample being handled, in seconds, where the input tells it (the
	// pencil, a finger), else 0 for now.
	smooth  smoother
	sampleT float64
	// finger is the pressure made up for a finger's stroke (finger.go),
	// fingerPad how it is set (fingerpad.go).
	finger    fingerLine
	fingerPad fingerPad
}

var start = time.Now()

// now is the time of the sample being handled, in seconds.
func (a *app) now() float64 {
	if a.sampleT > 0 {
		return a.sampleT
	}
	return time.Since(start).Seconds()
}

func newApp() *app {
	a := &app{
		doc:          &Document{},
		view:         View{Zoom: 1},
		tool:         ui.NewSignal(int(ToolPencil)),
		size:         ui.NewSignal(3.0),
		color:        ui.NewSignal(standard[0]),
		palette:      ui.NewSignalFunc(standard, slices.Equal),
		mixOpen:      ui.NewSignal(false),
		pickOn:       ui.NewSignal(false),
		opacity:      ui.NewSignal(100.0),
		layerOpacity: ui.NewSignal(100.0),
		layer:        ui.NewSignal(0),
		layersVer:    ui.NewSignal(0),
		layersOpen:   ui.NewSignal(false),
		zoomText:     ui.NewSignal("100%"),
		pencilSmooth: ui.NewSignal(0),
		eraseParts:   ui.NewSignal(0),
		paper:        ui.NewSignal(0),
		docName:      ui.NewSignal(""),
		sizeOpen:     ui.NewSignal(false),
		pencilOnly:   ui.NewSignal(0),
		fingerPad:    newFingerPad(),
		settingsTab:  ui.NewSignal(0),
		galleryOpen:  ui.NewSignal(false),
		drawingsVer:  ui.NewSignal(0),
		renameOpen:   ui.NewSignal(false),
		renameText:   ui.NewSignal(""),
		deleteOpen:   ui.NewSignal(false),
		deleteName:   ui.NewSignal(""),
		canUndo:      ui.NewSignal(false),
		canRedo:      ui.NewSignal(false),
		hasSel:       ui.NewSignal(false),

		exporting: ui.NewSignal(""),
		importing: ui.NewSignal(false),

		toolSide:     ui.NewSignal(0),
		uiHidden:     ui.NewSignal(false),
		settingsOpen: ui.NewSignal(false),
		syncOn:       ui.NewSignal(false),
		syncText:     ui.NewSignal(""),
		penCurve:     ui.NewSignal(curveStandard),
		curve:        newCurveEdit(),
		exportSize:   ui.NewSignal(1),
		exportBack:   ui.NewSignal(int(BackPaper)),
		pageFlow:     ui.NewSignal(0),
		pagePreview:  ui.NewSignal(true),
		moveArt:      ui.NewSignal(false),
		boardMode:    ui.NewSignal(false),
		boardSel:     ui.NewSignal(-1),
		frameRatio:   ui.NewSignal(0),
		pageCount:    ui.NewSignal(0),
		pageDrag:     -1,
	}
	return a
}

var (
	paperColor = s.RGB(250, 248, 243)
)

func (a *app) layout() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(paperColor)).Children(func() {
		// The canvas goes on under the status bar and the home indicator, to
		// the screen's edges: MyGo keeps the view, and so the controls, inside
		// them, and a strip there would show no paper.
		safe := ui.Current().SafeArea()
		a.canvas = ui.Box().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr {
			in := safe.Get()
			return s.Of(s.Top(-in.Top), s.Right(-in.Right), s.Bottom(-in.Bottom), s.Left(-in.Left))
		}), s.Dynamic(func() s.Attr {
			switch t := Tool(a.tool.Get()); {
			case a.pickOn.Get():
			case t == ToolEraser:
				return s.Cursor(s.CursorNone)
			case t == ToolSelect:
				return s.Cursor(s.CursorDefault)
			}
			return s.Cursor(s.CursorCrosshair)
		})).
			Focusable().AutoFocus().
			Draw(a.paint).
			OnPointer(a.pointer).
			OnPointerMove(a.hover).
			OnHover(func(in bool) {
				if !in && a.showEraser {
					a.showEraser = false
					a.canvas.Repaint()
				}
			}).
			OnScroll(a.scroll).
			OnPinch(a.pinch).
			OnKey(func(ev ui.KeyEvent) bool {
				switch ev.Key {
				case ui.KeySpace:
					a.spaceHeld = true
					return true
				case ui.KeyDelete, ui.KeyBackspace:
					if i := a.boardSel.Peek(); a.boardMode.Peek() && i >= 0 {
						a.deletePage(i)
						return true
					}
					if a.sel.any() {
						a.deleteSelection()
						return true
					}
				case ui.KeyEscape:
					if a.pickOn.Peek() {
						a.stopPicking()
						return true
					}
					if a.boardMode.Peek() {
						if a.boardSel.Peek() >= 0 {
							a.boardSel.Set(-1)
							a.canvas.Repaint()
						} else {
							a.stopBoards()
						}
						return true
					}
					if a.sel.any() {
						a.clearSelection()
						return true
					}
					if a.uiHidden.Peek() {
						a.showUI()
						return true
					}
				}
				return false
			}).
			OnKeyUp(func(ev ui.KeyEvent) bool {
				if ev.Key == ui.KeySpace {
					a.spaceHeld = false
					return true
				}
				return false
			})

		ui.Show(a.uiHidden, a.showButton, func() {
			ui.Show(func() bool { return a.toolSide.Get() == 1 },
				func() { a.controls(true) },
				func() { a.controls(false) })
		})
		a.hiding()
		a.settingsDialog()
		a.curveDialog()
		a.boardBar()
		a.uictx = ui.Current()
		a.uictx.Post(func() { a.openFiles(nil) })
		a.gallery()
	})

	ui.Shortcut(ui.Cmd, ui.KeyZ, a.undo)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, a.redo)
	ui.Shortcut(ui.Cmd, ui.KeyY, a.redo)
	ui.Shortcut(ui.Cmd, ui.Key0, a.resetView)
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		if a.current != "" {
			a.newDrawing()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyO, a.showGallery)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.settingsOpen.Set(true) })
	ui.Shortcut(0, ui.KeyP, func() { a.tool.Set(int(ToolPencil)) })
	ui.Shortcut(0, ui.KeyB, func() { a.tool.Set(int(ToolInk)) })
	ui.Shortcut(0, ui.KeyE, func() { a.tool.Set(int(ToolEraser)) })
	ui.Shortcut(0, ui.KeyV, func() { a.tool.Set(int(ToolSelect)) })
	ui.Shortcut(0, ui.KeyG, func() { a.tool.Set(int(ToolFill)) })
	ui.Shortcut(0, ui.KeyI, a.startPicking)
	ui.Shortcut(0, ui.KeyF, func() {
		if a.boardMode.Peek() {
			a.stopBoards()
		} else {
			a.startBoards()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyA, a.selectAll)
	ui.Shortcut(ui.Cmd, ui.KeyE, a.export)
	ui.Shortcut(0, ui.KeyBracketLeft, func() { a.size.Update(func(v float64) float64 { return max(0.5, v/1.25) }) })
	ui.Shortcut(0, ui.KeyBracketRight, func() { a.size.Update(func(v float64) float64 { return min(24, v*1.25) }) })

	// A tool chosen puts the eyedropper away.
	ui.Watch(a.tool.Get, func(_, _ int) { a.stopPicking() })
	// The tool before, for a double tap on the pencil.
	ui.Effect(func() {
		if t := Tool(a.tool.Get()); t != a.lastTool {
			a.prevTool, a.lastTool = a.lastTool, t
		}
	})
	ui.Effect(func() {
		if Tool(a.tool.Get()) != ToolSelect && a.sel.any() {
			a.clearSelection()
		}
		a.canvas.Repaint()
	})
}

// --- Painting -----------------------------------------------------------

var (
	paperZoom   = paperShader.Uniform("Zoom")
	paperUnitPx = paperShader.Uniform("UnitPx")
	paperOffset = paperShader.Uniform("Offset")
	paperPaper  = paperShader.Uniform("Paper")
)

func (a *app) paint(p *ui.Painter, r ui.Rect) {
	// Keep the view on whole device pixels, so a pan moves the drawing of
	// the strokes by whole pixels (cache.draw).
	sc := p.Scale()
	a.unitPx = sc
	a.view.TX = float32(math.Round(float64(a.view.TX*sc))) / sc
	a.view.TY = float32(math.Round(float64(a.view.TY*sc))) / sc
	if !a.two.on {
		a.restGesture(p)
	}
	if !a.showSheet(p, r) && !a.showGesture(p, r) {
		a.paintTurned(p, r, func(r ui.Rect) { a.paintSheet(p, r) })
	}
	a.paintTurned(p, r, func(r ui.Rect) { a.paintOver(p, r) })
	if a.perf != nil {
		a.perf.tick(a, p)
	}
}

// paintSheet paints the paper and the strokes on it, in a.view, over r.
func (a *app) paintSheet(p *ui.Painter, r ui.Rect) {
	v := a.view
	a.paintPaper(p, r, v)
	a.cache.hold = a.two.on
	a.cache.turned = a.angle != 0
	a.cache.draw(p, r, v, a.doc)
}

// paintPaper paints the paper over r, in the view v, where a GPU does.
func (a *app) paintPaper(p *ui.Painter, r ui.Rect, v View) {
	a.doc.Paper.draw(p, r, v.TX, v.TY, v.Zoom)
}

// paintOver paints what goes over the sheet: the stroke being drawn, the
// pages, the selection and the eraser, in a.view, over r.
func (a *app) paintOver(p *ui.Painter, r ui.Rect) {
	v := a.view
	// The live stroke, drawn directly in the window's DIPs.
	if a.cur != nil {
		t := target{
			zoom:   v.Zoom,
			ox:     r.X + v.TX,
			oy:     r.Y + v.TY,
			unitPx: p.Scale(),
			clip:   Rect{r.X, r.Y, r.X + r.W, r.Y + r.H},
			paper:  a.doc.Paper,
		}
		if f := a.liveFade(a.cur.Fade); f != 0 {
			a.liveDraw.drawFaded(p, a.cur, a.predicted, t, 1-f)
		} else {
			a.liveDraw.draw(p, a.cur, a.predicted, t)
		}
	} else if a.liveDraw.s != nil {
		a.liveDraw.stop()
	}
	if a.filling != nil {
		a.paintFilling(p, target{
			zoom: v.Zoom, ox: r.X + v.TX, oy: r.Y + v.TY, unitPx: p.Scale(),
			clip: Rect{r.X, r.Y, r.X + r.W, r.Y + r.H}, paper: a.doc.Paper,
		})
	}

	a.paintArt(p, r)
	a.paintBoards(p, r)
	a.paintSelection(p, r)

	a.paintPick(p, r)

	if a.showEraser && Tool(a.tool.Peek()) == ToolEraser && !a.pickOn.Peek() {
		var c ui.Path
		c.Circle(r.X-a.turnOff.X+a.eraserAt.X, r.Y-a.turnOff.Y+a.eraserAt.Y, a.eraserRadius())
		p.StrokePath(&c, 1, s.RGBA(0, 0, 0, 0.5))
	}
}

// eraserRadius is the eraser's radius in DIPs.
func (a *app) eraserRadius() float32 { return float32(4 + a.size.Peek()*2) }

// --- Input --------------------------------------------------------------

func (a *app) pointer(ev ui.PointerEvent) {
	if ev.Pointer == ui.PointerTouch && ev.Time > 0 {
		// When the screen sampled the finger, not when it is told.
		a.sampleT = ev.Time / 1000
		defer func() { a.sampleT = 0 }()
	}
	pt := a.unturn(ev.X, ev.Y)
	if a.penHolds() && (ev.Pointer == ui.PointerTouch || ev.Kind == ui.PointerCancel) {
		// The hand holding the pencil, down or taken by the system: it
		// neither does anything nor ends what the pencil does.
		a.panning, a.touchDrawing = false, false
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if b := a.canvas.Bounds(); !a.canvasTakes(ev.X+b.X, ev.Y+b.Y) {
			return // between the buttons of a panel, which let it through
		}
		a.canvas.Focus()
		if ev.Pointer == ui.PointerTouch {
			a.fingerOnCanvas = true
		}
		switch {
		case ev.Pointer == ui.PointerTouch && a.pickOn.Peek() && a.fingersDown < 2:
			// The eyedropper is a finger's too, even where the pencil draws.
			a.touchDrawing = true
			a.begin(pt, 0.5)
		case ev.Pointer == ui.PointerTouch && a.boardMode.Peek() && a.fingersDown < 2 && a.boardHit(pt).kind != hitNone:
			// A finger on a page, or the handles of the one selected, edits it.
			a.begin(pt, 0.5)
		case ev.Pointer == ui.PointerTouch && !a.boardMode.Peek() && a.pencilOnly.Peek() == 0 && a.fingersDown < 2:
			// A finger draws, until a pencil is used.
			a.touchDrawing = true
			a.fingerBegin(pt)
		case ev.Pointer == ui.PointerTouch, ev.Button == 2, a.spaceHeld:
			a.panStart, a.panFar = pt, false
			// Fingers pan (the Apple Pencil draws); so do the middle button
			// and Space held.
			a.panning, a.panLast = true, pt
		case ev.Button != 0:
		case a.tracker != nil && ev.Pointer != ui.PointerTouch:
			// iPad: the pencil's input arrives through the native module, with
			// its real pressure; MyGo reports it as a mouse without one.
		default:
			a.begin(pt, a.pressureOf(ev))
		}
	case ui.PointerMove:
		if a.bd.on && ev.Pointer == ui.PointerTouch {
			if a.letGoAway(ev) || a.fingersDown >= 2 {
				return
			}
			a.move(pt, 0.5)
			return
		}
		if a.panning {
			if a.letGoAway(ev) || a.two.on || ev.Pointer == ui.PointerTouch && a.fingersDown >= 2 {
				// A press MyGo cancels, as a second finger goes down, is
				// moved off before it ends (far off the window, or to its
				// corner as both land at once): no pan while more than one
				// finger is down, as the system tells first; nor while two
				// fingers move the view.
				return
			}
			if ev.Pointer == ui.PointerTouch {
				a.hideEraser()
			}
			if abs32(pt.X-a.panStart.X)+abs32(pt.Y-a.panStart.Y) >= 6 {
				a.panFar = true
			}
			a.panBy(pt.X-a.panLast.X, pt.Y-a.panLast.Y)
			a.panLast = pt
			return
		}
		if a.tracker != nil && ev.Pointer != ui.PointerTouch {
			return
		}
		if ev.Pointer == ui.PointerTouch {
			// A finger drawing, while it is the only one: MyGo moves a press
			// it is about to cancel off the window, or to its corner.
			if a.touchDrawing && !a.letGoAway(ev) && a.fingersDown < 2 {
				a.fingerMove(pt)
			}
			return
		}
		a.move(pt, a.pressureOf(ev))
	case ui.PointerRelease:
		if a.bd.on && ev.Pointer == ui.PointerTouch {
			a.end(pt, false)
			return
		}
		if a.panning {
			a.panning = false
			if a.boardMode.Peek() && !a.letGoAway(ev) && abs32(pt.X-a.panStart.X)+abs32(pt.Y-a.panStart.Y) < 6 {
				if ev.Pointer == ui.PointerTouch && !a.panFar && !a.manyFingers && a.onNextBoard(pt) {
					// On the next page's preview: it is added.
					a.addBoard()
					return
				}
				// A finger tapping off the pages: none selected.
				a.boardSel.Set(-1)
				a.canvas.Repaint()
			}
			return
		}
		if a.tracker != nil && ev.Pointer != ui.PointerTouch {
			return
		}
		if ev.Pointer == ui.PointerTouch {
			if !a.touchDrawing {
				return
			}
			a.touchDrawing = false
		}
		a.end(pt, false)
	case ui.PointerCancel:
		a.touchDrawing = false
		a.panning = false
		a.end(pt, true)
	}
}

// letGoAway reports whether ev is where MyGo lets a canceled press go, as
// a second finger lands: far off any window, or, where that is held to the
// window, at its corner.
func (a *app) letGoAway(ev ui.PointerEvent) bool {
	if ev.X < -1e5 || ev.Y < -1e5 || ev.X > 1e5 || ev.Y > 1e5 {
		return true
	}
	if ev.Pointer != ui.PointerTouch || !a.canvas.Valid() {
		return false
	}
	b := a.canvas.Bounds()
	return abs32(ev.X+b.X) < 0.5 && abs32(ev.Y+b.Y) < 0.5
}

func (a *app) pressureOf(ev ui.PointerEvent) float32 {
	if ev.Pointer == ui.PointerPen {
		return a.penCurve.Peek().at(ev.Pressure)
	}
	// A mouse: a steady middle pressure.
	return 0.5
}

// hideEraser hides the eraser's ring, unless it is erasing: the fingers
// move the view, and the ring would stay where the pencil left it.
func (a *app) hideEraser() {
	if a.showEraser && a.erasing == nil {
		a.showEraser = false
		a.canvas.Repaint()
	}
}

func (a *app) hover(x, y float32) {
	if Tool(a.tool.Peek()) == ToolEraser {
		if a.erasing != nil {
			// Erasing: the eraser goes where the strokes are erased.
			return
		}
		if a.fingersDown > 0 {
			return // a finger, which moves the view
		}
		a.eraserAt, a.showEraser = a.unturn(x, y), true
		a.canvas.Repaint()
	}
}

// begin starts a stroke (or an erase) at pt, in the canvas's DIPs.
func (a *app) begin(pt ui.Point, pressure float32) {
	a.predicted = a.predicted[:0]
	a.finger.on = false
	if a.pickOn.Peek() {
		a.pickMove(pt)
		return
	}
	if a.boardMode.Peek() {
		a.boardBegin(pt)
		return
	}
	tool := Tool(a.tool.Peek())
	if tool == ToolSelect {
		a.selBegin(pt)
		return
	}
	if tool == ToolFill {
		a.showActiveLayer()
		a.fillBegin(pt)
		return
	}
	if tool == ToolEraser {
		a.erasing, a.partly = a.erasing[:0], a.eraseParts.Peek() == 1
		a.eraserAt, a.showEraser = pt, true
		a.eraseAt(pt)
		a.canvas.Repaint()
		return
	}
	a.showActiveLayer()
	st := a.newStroke()
	st.Layer = a.activeLayer()
	a.smooth = smoother{}
	a.smooth.reset(pt, a.now())
	x, y := a.view.ToWorld(pt.X, pt.Y)
	st.Pts = append(st.Pts, Point{x, y, pressure})
	st.grow()
	a.cur = st
	a.canvas.Repaint()
}

// newStroke is a stroke of the pen or the pencil chosen, the pencil for the
// other tools, with no samples.
func (a *app) newStroke() *Stroke {
	st := &Stroke{Brush: BrushPencilFaint, Size: float32(a.size.Peek()), Flow: 1.1}
	switch {
	case Tool(a.tool.Peek()) == ToolInk:
		st.Brush, st.Flow = BrushInk, 8
	case a.pencilSmooth.Peek() == 1:
		st.Brush = BrushPencilSmoothFaint
	}
	st.Color, st.Fade = a.colorFor(st.Brush), fadeOf(a.opacity.Peek())
	return st
}

func (a *app) move(pt ui.Point, pressure float32) {
	if a.pick.down {
		a.pickMove(pt)
		return
	}
	if a.bd.on {
		a.boardMove(pt)
		return
	}
	if Tool(a.tool.Peek()) == ToolSelect {
		a.selMove(pt)
		return
	}
	if a.filling != nil {
		a.fillMove(pt)
		return
	}
	if Tool(a.tool.Peek()) == ToolEraser {
		if a.showEraser && a.cur == nil && a.erasing != nil {
			a.eraseAlong(a.eraserAt, pt)
		}
		a.eraserAt = pt
		a.canvas.Repaint()
		return
	}
	if a.cur == nil {
		return
	}
	a.addSample(a.smooth.next(pt, a.now()), pressure)
	a.canvas.Repaint()
}

// addSample adds a (filtered) sample at pt, in the canvas's DIPs, to the
// live stroke.
func (a *app) addSample(pt ui.Point, pressure float32) {
	x, y := a.view.ToWorld(pt.X, pt.Y)
	a.cur.addSample(x, y, pressure, a.view.Zoom)
	a.cur.grow()
}

// addSample adds a sample drawn in a view at zoom.
func (s *Stroke) addSample(x, y, pressure, zoom float32) {
	last := &s.Pts[len(s.Pts)-1]
	// Drop samples closer than a third of a DIP: they only add segments.
	if dx, dy := x-last.X, y-last.Y; dx*dx+dy*dy < sq(0.33/zoom) {
		last.Pressure = max(last.Pressure, pressure)
	} else {
		s.Pts = append(s.Pts, Point{x, y, pressure})
	}
}

func (a *app) end(pt ui.Point, canceled bool) {
	if a.pick.down {
		a.pickEnd(canceled)
		return
	}
	if a.bd.on {
		a.boardEnd(pt, canceled)
		return
	}
	if a.pageDrag >= 0 {
		a.pageDragEnd(canceled)
		return
	}
	if a.sel.xf || a.sel.lasso != nil {
		a.selEnd(canceled)
		return
	}
	if a.filling != nil {
		a.fillEnd(canceled)
		return
	}
	if a.erasing != nil && a.partly {
		a.finishParts(canceled)
		a.erasing = nil
		if canceled {
			a.canvas.Repaint()
			return
		}
		a.afterChange()
		return
	}
	if a.erasing != nil {
		if canceled {
			// Nothing erased: the strokes it took come back (a second
			// finger landing to move the view, say).
			for _, i := range a.erasing {
				a.doc.setDeleted(a.doc.Strokes[i], false)
			}
			a.erasing = nil
			a.canvas.Repaint()
			return
		}
		a.doc.Erase(append([]int(nil), a.erasing...))
		a.erasing = nil
		a.afterChange()
		return
	}
	if a.cur == nil {
		return
	}
	if !canceled && len(a.cur.Pts) > 1 {
		// The filter lags a little: end where the pen left the paper.
		a.addSample(pt, a.cur.Pts[len(a.cur.Pts)-1].Pressure)
	}
	st := a.cur
	a.cur = nil
	a.predicted = a.predicted[:0]
	if canceled {
		a.canvas.Repaint()
		return
	}
	if a.finger.on {
		a.finger.finish(st, a.now(), a.view.Zoom)
	}
	a.doc.Add(st)
	a.afterChange()
}

func sq(v float32) float32 { return v * v }

func (a *app) eraseAt(pt ui.Point) {
	if a.erasing == nil {
		a.erasing = []int{}
	}
	x, y := a.view.ToWorld(pt.X, pt.Y)
	rad := a.eraserRadius() / a.view.Zoom
	if a.partly {
		a.erasePartsAt(x, y, rad)
		return
	}
	for i, st := range a.doc.Strokes {
		if !st.deleted && st.hit(x, y, rad) && a.onActive(st) {
			a.doc.setDeleted(st, true)
			a.erasing = append(a.erasing, i)
		}
	}
}

// eraseAlong erases under the eraser as it moves from p0 to p1, in steps
// so fast moves miss nothing.
func (a *app) eraseAlong(p0, p1 ui.Point) {
	d := float32(math.Hypot(float64(p1.X-p0.X), float64(p1.Y-p0.Y)))
	step := a.eraserRadius() / 2
	n := int(d/step) + 1
	for i := 1; i <= n; i++ {
		t := float32(i) / float32(n)
		a.eraseAt(ui.Point{X: p0.X + (p1.X-p0.X)*t, Y: p0.Y + (p1.Y-p0.Y)*t})
	}
}

func (a *app) afterChange() {
	a.layersVer.Update(func(v int) int { return v + 1 })
	a.activeLayer()
	a.pageCount.Set(len(a.doc.Boards))
	if a.boardSel.Peek() >= len(a.doc.Boards) {
		a.boardSel.Set(-1)
	}
	a.canUndo.Set(len(a.doc.undo) > 0)
	a.canRedo.Set(len(a.doc.redo) > 0)
	a.canvas.Repaint()
	a.save()
	a.syncSoon()
}

// saveNow writes the drawing now, and its thumbnail.
func (a *app) saveNow() {
	if a.saver == nil || a.current == "" {
		return
	}
	a.save()
	a.saver.flush()
	a.thumbnail(a.current)
	a.syncNow()
}

func (a *app) save() {
	a.settleFade()
	a.saver.Append(a.doc.takeJournal(), [3]float32{a.view.TX, a.view.TY, a.view.Zoom})
}

func (a *app) undo() {
	if a.cur != nil || a.erasing != nil || a.sel.xf {
		return
	}
	a.settleFade()
	a.restBoards()
	a.clearSelection()
	if a.doc.Undo() {
		a.afterChange()
	}
}

func (a *app) redo() {
	if a.cur != nil || a.erasing != nil || a.sel.xf {
		return
	}
	a.settleFade()
	a.restBoards()
	a.clearSelection()
	if a.doc.Redo() {
		a.afterChange()
	}
}

// --- Pan and zoom -------------------------------------------------------

func (a *app) panBy(dx, dy float32) {
	a.view.TX += dx
	a.view.TY += dy
	a.canvas.Repaint()
}

// zoomAt scales the view by k about (x, y), in the canvas's DIPs.
func (a *app) zoomAt(x, y, k float32) {
	u := a.unturn(x, y)
	x, y = u.X, u.Y
	z := min(max(a.view.Zoom*k, 0.02), 64)
	k = z / a.view.Zoom
	a.view.TX = x - (x-a.view.TX)*k
	a.view.TY = y - (y-a.view.TY)*k
	a.view.Zoom = z
	a.showZoom()
	a.canvas.Repaint()
}

// panScreen pans by (dx, dy) on the canvas, turned or not.
func (a *app) panScreen(dx, dy float32) {
	u := a.unturn(dx, dy)
	a.panBy(u.X, u.Y)
}

func (a *app) resetView() {
	b := a.canvas.Bounds()
	cx, cy := b.W/2, b.H/2
	wx, wy := a.toWorld(cx, cy)
	a.turnTo = 0
	a.placeWorld(wx, wy, cx, cy, 1, 0)
	a.showZoom()
	a.canvas.Repaint()
}

func (a *app) scroll(ev ui.ScrollEvent) bool {
	dx, dy := ev.Distance()
	if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 || !ev.Precise {
		// A wheel, or Cmd held: zoom about the pointer.
		a.zoomAt(ev.X, ev.Y, float32(math.Exp(float64(-dy)*0.005)))
		return true
	}
	a.panScreen(-dx, -dy)
	return true
}

func (a *app) pinch(pn ui.Pinch) {
	if a.tracker != nil {
		// iPad: the fingers move the view (gesture.go).
		return
	}
	now := time.Now()
	// Two fingers moving together pan too (on a touchscreen; a touchpad's
	// pinch stays where the pointer is).
	if now.Sub(a.pinchT) < 150*time.Millisecond {
		a.panScreen(pn.X-a.pinchAt.X, pn.Y-a.pinchAt.Y)
	}
	a.pinchAt, a.pinchT = ui.Point{X: pn.X, Y: pn.Y}, now
	// A pinch interrupts a single-finger pan.
	a.panning = false
	a.zoomAt(pn.X, pn.Y, pn.Scale)
	if pn.Rotation != 0 {
		a.turnAt(pn.X, pn.Y, pn.Rotation)
	}
}

// --- Apple Pencil (iPad) -----------------------------------------------

func (a *app) startPencil() {
	t, err := pencil.NewTracker()
	if err != nil {
		return // macOS: MyGo's pointer events carry the pen's pressure
	}
	a.tracker = t
	a.touchscreen = true
	if cloudReady {
		a.newFolder = cloud.NewFolder
	}
	a.phone = t.OnPhone()
	a.watching = t.Watch(a.pencilSamples)
	a.tapping = t.WatchTaps(a.fingerTap)
	a.fingerW = t.WatchFingers(a.fingers)
	a.penTaps = t.WatchPencilTaps(a.pencilTap)
}

// pencilTap is a double tap on the pencil, or a squeeze: what the user
// chose for it in the system's settings.
func (a *app) pencilTap(act pencil.PencilAction) {
	cur := Tool(a.tool.Peek())
	switch act {
	case pencil.ActionSwitchEraser:
		if cur == ToolEraser {
			back := a.prevTool
			if back == ToolEraser {
				back = ToolPencil
			}
			a.tool.Set(int(back))
		} else {
			a.tool.Set(int(ToolEraser))
		}
	case pencil.ActionSwitchPrev:
		if a.prevTool != cur {
			a.tool.Set(int(a.prevTool))
		}
	case pencil.ActionShowPalette, pencil.ActionShowInk:
		a.showUI()
		a.sizeOpen.Set(!a.sizeOpen.Peek())
	}
}

// fingerTap is fingers tapping together: two undo, three redo, as in
// drawing apps, and four hide the controls or show them. The fingers panned or pinched the view a little on the
// way: it goes back to where it was as they touched.
func (a *app) fingerTap(fingers int) {
	if a.touchView != nil {
		a.view = *a.touchView
		a.angle, a.turnTo = a.touchAngle, a.touchAngle
		a.showZoom()
		a.canvas.Repaint()
	}
	switch fingers {
	case 2:
		a.undo()
	case 3:
		a.redo()
	case 4:
		if !a.penHolds() { // the hand holding the pencil taps nothing
			a.toggleUI()
		}
	}
}

// penHolds reports whether the pencil is down. One that has said nothing for
// seconds is taken to have gone without a word: the fingers work again.
func (a *app) penHolds() bool { return a.penDown && time.Since(a.penAt) < 3*time.Second }

func (a *app) pencilSamples(samples []pencil.Sample) {
	if !a.canvas.Valid() {
		return
	}
	b := a.canvas.Bounds()
	a.predicted = a.predicted[:0]
	for _, sm := range samples {
		// Window points to the canvas's DIPs.
		pt := a.unturn(float32(sm.X)-b.X, float32(sm.Y)-b.Y)
		raw := float32(sm.Pressure)
		pr := a.penCurve.Peek().at(raw)
		if sm.Predicted {
			if a.cur != nil {
				x, y := a.view.ToWorld(pt.X, pt.Y)
				a.predicted = append(a.predicted, Point{x, y, pr})
			}
			continue
		}
		a.penRaw = raw
		a.sampleT = sm.Time
		a.penAt = time.Now()
		switch sm.Phase {
		case pencil.Began:
			if a.touchDrawing || a.bd.on {
				// The hand came down before the pencil: what it began goes.
				a.end(pt, true)
			}
			a.panning, a.touchDrawing = false, false
			a.penDown = true
			if !a.pencilSeen {
				// A pencil: from now it draws, and fingers pan.
				a.pencilSeen = true
				a.pencilOnly.Set(1)
			}
			// The module sees the pencil over all of the window: what goes
			// down on the controls is theirs, which MyGo presses.
			a.penOff = !a.canvasTakes(float32(sm.X), float32(sm.Y))
			if !a.penOff {
				a.begin(pt, pr)
			}
		case pencil.Moved:
			if !a.penOff {
				a.move(pt, pr)
			}
		case pencil.Ended, pencil.Canceled:
			if !a.penOff {
				a.end(pt, sm.Phase == pencil.Canceled)
			}
			a.penOff, a.penDown = false, false
		}
	}
	a.sampleT = 0
	a.canvas.Repaint()
}

// staged makes the app's content with a scene for a screenshot: nil but in a
// build with the tag storeshots (storeshots.go).
var staged func(a *app) func()

func main() {
	a := newApp()
	content := a.layout
	if staged != nil {
		content = staged(a)
	}
	mygo.App.OnOpenFiles(a.openFiles)
	mygo.App.WhenReady(func() {
		if n := perfCount(); n > 0 {
			a.doc, a.perf = sketchDoc(n), &perfRun{}
			a.doc.Paper = perfPaper()
			perfOpacity(a, a.doc)
			a.paper.Set(int(a.doc.Paper))
		} else if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && staged == nil {
			a.dataDir = dir
			st := loadSettings(dir)
			a.applySettings(st)
			a.lib = library{dir: dir}
			a.lib.migrate()
			a.loadDrawing(a.startDrawing(st.Current))
		}
		// The system may stop the app soon after it leaves the screen: what is
		// waiting is written then, not 300 ms later.
		mygo.App.OnDidResignActive(a.saveNow)
		mygo.App.OnDidBecomeActive(a.syncNow)
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.saveNow() })
		if a.perf == nil {
			a.startPencil()
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "nanopaper",
			Width:     1200,
			Height:    800,
			MinWidth:  480,
			MinHeight: 360,
			StateKey:  "main",
			Content:   ui.View(content),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
