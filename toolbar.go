package main

import (
	_ "embed"
	"nanopaper/locales"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The controls: a slim rail of tools at the left and a few actions at the
// top right, icons of Lucide (icons/, ISC license), drawn in the ink's
// color on the paper, with no labels.

var (
	//go:embed icons/pencil.svg
	pencilSVG []byte
	//go:embed icons/pen-tool.svg
	penSVG []byte
	//go:embed icons/eraser.svg
	eraserSVG []byte
	//go:embed icons/lasso-select.svg
	lassoSVG []byte
	//go:embed icons/undo-2.svg
	undoSVG []byte
	//go:embed icons/redo-2.svg
	redoSVG []byte
	//go:embed icons/download.svg
	downloadSVG []byte
	//go:embed icons/trash.svg
	trashSVG []byte
	//go:embed icons/ellipsis.svg
	moreSVG []byte
	//go:embed icons/pointer.svg
	pointerSVG []byte
	//go:embed icons/frame.svg
	frameSVG []byte
	//go:embed icons/book-open.svg
	pagesSVG []byte
	//go:embed icons/chevron-up.svg
	upSVG []byte
	//go:embed icons/chevron-down.svg
	downSVG []byte
	//go:embed icons/x.svg
	xSVG []byte

	iconPencil   = ui.MustParseSVG(pencilSVG)
	iconPen      = ui.MustParseSVG(penSVG)
	iconEraser   = ui.MustParseSVG(eraserSVG)
	iconLasso    = ui.MustParseSVG(lassoSVG)
	iconUndo     = ui.MustParseSVG(undoSVG)
	iconRedo     = ui.MustParseSVG(redoSVG)
	iconDownload = ui.MustParseSVG(downloadSVG)
	iconTrash    = ui.MustParseSVG(trashSVG)
	iconMore     = ui.MustParseSVG(moreSVG)
	iconFrame    = ui.MustParseSVG(frameSVG)
	iconPointer  = ui.MustParseSVG(pointerSVG)
	iconPages    = ui.MustParseSVG(pagesSVG)
	iconUp       = ui.MustParseSVG(upSVG)
	iconDown     = ui.MustParseSVG(downSVG)
	iconX        = ui.MustParseSVG(xSVG)
)

var (
	ink     = s.RGB(36, 36, 38)
	inkSoft = s.RGB(124, 124, 128)
	// The panels and their popovers: white, a hairline and a soft shadow,
	// alike everywhere.
	surface = s.Of(
		s.Background(s.RGBA(255, 255, 255, 0.98)),
		s.BorderWidth(0.5), s.BorderColor(s.RGBA(0, 0, 0, 0.08)),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.08)}),
	)
	panelLook = s.Of(surface,
		s.Position(s.Absolute), s.Gap(0), s.Padding(4), s.Align(s.Center), s.Radius(14),
	)
	popoverLook = s.Of(surface, s.Background(s.RGB(255, 255, 255)), s.Radius(16))
	// iconBtn: a 44 pt target (a finger's) round a 20 pt icon. Checked is
	// the tool drawing with, or a mode on.
	iconBtn = s.Of(
		s.Width(44), s.Height(44), s.Padding(0), s.Radius(12),
		s.Justify(s.Center), s.Align(s.Center),
		s.Background(s.RGBA(0, 0, 0, 0)), s.BorderWidth(0),
		s.TextColor(inkSoft), s.FontSize(20),
		s.Hover(s.Background(s.RGBA(0, 0, 0, 0.04)), s.TextColor(ink)),
		s.Pressed(s.Background(s.RGBA(0, 0, 0, 0.08))),
		s.Checked(s.Background(s.RGB(228, 228, 226)), s.TextColor(ink)),
		s.Disabled(s.Opacity(0.3)),
	)
	// openBtn: an icon button whose popover is open when checked, lighter
	// than a tool chosen.
	openBtn = s.Of(iconBtn, s.Checked(s.Background(s.RGB(240, 240, 238)), s.TextColor(ink)))
	rule    = s.Of(s.Width(20), s.Height(1), s.Margin(8, 0), s.Background(s.RGBA(0, 0, 0, 0.08)))
	tnum    = s.FontFeatures("tnum")
)

// iconButton is a button showing only icon, named name.
func iconButton(icon *ui.SVG, name string) ui.Element {
	return ui.Button("").Label(name).Tooltip(name).Style(iconBtn).Children(func() {
		ui.Icon(icon)
	})
}

// controls makes the tools' rail at one edge, at the right when
// toolsRight, and the actions at the other.
func (a *app) controls(toolsRight bool) {
	// A light theme, as the paper is, in the ink's color: the slider and
	// the focus ring take it.
	ui.Current().SetTheme(ui.LightTheme().WithAccent(ink))
	sizeOpen := a.sizeOpen

	// The tools, top to bottom; the size; undo and redo.
	railAt, actionsAt, sizeSide := s.Left(14), s.Right(14), ui.SideRight
	if toolsRight {
		railAt, actionsAt, sizeSide = s.Right(14), s.Left(14), ui.SideLeft
	}
	pagesOpen := ui.NewSignal(false)
	a.panel(ui.Column()).Style(s.Top(14), railAt).Children(func() {
		for _, t := range []struct {
			tool Tool
			icon *ui.SVG
			name func() string
		}{
			{ToolPencil, iconPencil, locales.ToolPencil},
			{ToolInk, iconPen, locales.ToolPen},
			{ToolEraser, iconEraser, locales.ToolEraser},
			{ToolFill, iconFill, locales.ToolFill},
			{ToolSelect, iconLasso, locales.ToolSelect},
		} {
			iconButton(t.icon, t.name()).
				Checked(func() bool { return Tool(a.tool.Get()) == t.tool }).
				OnClick(func() { a.stopPicking(); a.tool.Set(int(t.tool)) })
		}
		ui.Box().Style(rule)
		// In a box of its own, that the size shows beside it as it changes.
		var size ui.Element
		ui.Box().Style(s.Position(s.Relative)).Children(func() {
			size = ui.Button("").Label(locales.Size()).Tooltip(locales.SizeKey()).Style(openBtn).
				Checked(func() bool { return sizeOpen.Get() || a.pickOn.Get() }).
				OnClick(func() {
					if a.pickOn.Peek() {
						a.stopPicking()
						return
					}
					sizeOpen.Set(!sizeOpen.Peek())
				}).
				Children(func() {
					// The color drawn with, as a dot; the size shows in the
					// popover, and a moment as it changes (sizeFlash). The
					// eyedropper, while it waits for a press.
					ui.Icon(iconPipette).Hidden(func() bool { return !a.pickOn.Get() })
					ui.Box().Style(s.Width(14), s.Height(14), s.Radius(99),
						s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.15)),
						s.Dynamic(func() s.Attr { return s.Background(opaque(a.color.Get())) })).
						Hidden(a.pickOn)
				})
			a.sizeFlash(sizeSide, sizeOpen)
		})
		a.popover(size, sizeOpen, func(p ui.Element) {
			p.Style(s.Padding(12), s.Gap(10), s.Width(273), s.Overflow(s.Scroll))
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(locales.Size()).Style(s.TextColor(inkSoft), s.FontSize(13))
				ui.Slider(a.size, 0.5, 24).Label(locales.Size()).Style(s.Grow(1))
				ui.Textf("%.1f", a.size).Style(s.TextColor(ink), s.FontSize(13), tnum, s.Width(30), s.TextAlign(s.End))
			})
			// The eraser's own setting takes the place of the pencil's.
			erasing := func() bool { return Tool(a.tool.Get()) == ToolEraser }
			a.opacitySlider(a.opacity, locales.ColorOpacity(), opacityLeast, nil, a.pickOpacity)
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(locales.Pencil()).Style(s.TextColor(inkSoft), s.FontSize(13))
				ui.Segmented(a.pencilSmooth, locales.PencilGrain(), locales.PencilSmooth()).
					Label(locales.PencilTexture()).Style(s.Height(32), s.Grow(1))
			}).Hidden(erasing)
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(locales.Eraser()).Style(s.TextColor(inkSoft), s.FontSize(13))
				ui.Segmented(a.eraseParts, locales.EraserWhole(), locales.EraserPart()).
					Label(locales.EraserTakes()).Style(s.Height(32), s.Grow(1))
			}).Hidden(func() bool { return !erasing() })
			ui.Box().Style(rule, s.Width(s.Fill), s.Margin(0))
			a.colorPanel()
		}, ui.Placement{Side: sizeSide, Align: s.Center, Offset: 10})
		a.layersButton(sizeSide)
		if a.penControls() {
			// Fingers draw (lit), or pan with the pencil drawing.
			ui.Box().Style(rule)
			iconButton(iconPointer, locales.DrawWithFingers()).Style(openBtn).Checked(func() bool { return a.pencilOnly.Get() == 0 }).
				OnClick(func() { a.pencilOnly.Set(1 - a.pencilOnly.Peek()) })
		}
		ui.Box().Style(rule)
		iconButton(iconUndo, locales.UndoKey()).Disabled(func() bool { return !a.canUndo.Get() }).OnClick(a.undo)
		iconButton(iconRedo, locales.RedoKey()).Disabled(func() bool { return !a.canRedo.Get() }).OnClick(a.redo)
	})

	// The zoom, what acts on the selection or the drawing, and the rest. In a
	// narrow window (an iPhone, Split View) the two panels meet with a
	// selection: the pages go into the menu.
	size := ui.Current().Size()
	narrow := ui.NewMemo(func() bool { return size.Get().Width < narrowWidth })
	a.panel(ui.Row()).Style(s.Top(14), actionsAt).Children(func() {
		ui.Show(narrow,
			func() { a.actions(true, pagesOpen) },
			func() { a.actions(false, pagesOpen) })
	})
}

// narrowWidth is the width, in DIPs, under which the actions are fewer: the
// tools and all of the actions, side by side, and some air.
const narrowWidth = 480

// penControls reports whether the controls of the pencil show: on an iPad,
// and where a pencil has drawn.
func (a *app) penControls() bool { return a.touchscreen && (!a.phone || a.pencilSeen) }

// actions makes the buttons of the actions' panel, fewer when narrow.
func (a *app) actions(narrow bool, pagesOpen *ui.Signal[bool]) {
	// The gallery, once the app has a library (not in tests).
	iconButton(iconGrid, locales.DrawingsKey()).Hidden(func() bool { return a.docName.Get() == "" }).
		Tooltip(func() string { return locales.DrawingsOf(a.docName.Get()) }).OnClick(a.showGallery)
	ui.Button(func() string { return a.zoomText.Get() }).Label(locales.ResetView()).Tooltip(locales.ResetViewKey()).
		Style(iconBtn, s.Width(56), s.FontSize(13), tnum).
		OnClick(a.resetView)
	iconButton(iconTrash, locales.DeleteSelection()).Hidden(func() bool { return !a.hasSel.Get() }).OnClick(a.deleteSelection)
	if !narrow {
		iconButton(iconFrame, locales.Artboards()).Checked(a.boardMode).OnClick(func() {
			if a.boardMode.Peek() {
				a.stopBoards()
			} else {
				a.startBoards()
			}
		})
		pages := iconButton(iconPages, locales.Pages()).Style(openBtn).Checked(pagesOpen).OnClick(func() { pagesOpen.Set(!pagesOpen.Peek()) })
		a.pagesPanel(pages, pagesOpen, ui.SideBottom)
	}
	iconButton(iconDownload, locales.ExportPNG()).
		Disabled(func() bool { return a.exporting.Get() != "" }).
		Tooltip(func() string {
			if t := a.exporting.Get(); t != "" {
				return t
			}
			return locales.ExportPNG()
		}).
		Menu(func(m *ui.Menu) {
			m.Item(locales.ExportScreen()).OnClick(a.exportScreen)
			if a.sel.any() {
				m.Item(locales.ExportSelection()).Shortcut(ui.Cmd, ui.KeyE).OnClick(a.export)
			} else {
				m.Item(locales.ExportDrawing()).Shortcut(ui.Cmd, ui.KeyE).OnClick(a.export)
			}
			m.Item(locales.EditArtboardsMenu()).OnClick(a.startBoards)
			m.Separator()
			m.Item(locales.ExportAllPages(len(a.doc.Boards))).
				Disabled(len(a.doc.Boards) == 0).OnClick(a.exportPages)
			m.Item(locales.ExportPagesZip()).
				Disabled(len(a.doc.Boards) == 0).OnClick(a.exportPagesZip)
			if a.current != "" {
				m.Separator()
				m.Item(locales.ExportFile()).OnClick(func() { a.exportFile(a.current) })
			}
		})
	more := iconButton(iconMore, locales.More()).Menu(func(m *ui.Menu) {
		if a.current != "" {
			m.Item(locales.NewDrawing()).Shortcut(ui.Cmd, ui.KeyN).OnClick(a.newDrawing)
			m.Item(locales.Open()).Shortcut(ui.Cmd, ui.KeyO).OnClick(a.showGallery)
			m.Item(locales.RenameMenu()).OnClick(func() {
				a.renaming = a.current
				a.renameText.Set(a.docName.Peek())
				a.renameOpen.Set(true)
			})
			m.Item(locales.Duplicate()).OnClick(func() { a.duplicateDrawing(a.current) })
			m.Separator()
		}
		if narrow {
			m.Item(locales.EditArtboardsMenu()).OnClick(a.startBoards)
			m.Item(locales.Pages()).OnClick(func() { pagesOpen.Set(true) })
			m.Separator()
		}
		m.Item(locales.HideUI()).Shortcut(0, ui.KeyTab).OnClick(a.hideUI)
		m.Item(locales.SettingsMenu()).Shortcut(ui.Cmd, ui.KeyComma).OnClick(func() { a.settingsOpen.Set(true) })
		m.Separator()
		m.Item(locales.ClearAll()).Danger().OnClick(func() {
			a.restBoards()
			a.clearSelection()
			a.doc.Clear()
			a.afterChange()
		})
	})
	if narrow {
		a.pagesPanel(more, pagesOpen, ui.SideBottom)
	}
}

// sizeFlash shows the size a second beside the size's button as it
// changes with its popover closed (by [ and ]), at side.
func (a *app) sizeFlash(side ui.Side, open *ui.Signal[bool]) {
	shown := ui.NewSignal(false)
	ctx := ui.Current()
	var timer *time.Timer
	first := true
	ui.Watch(a.size.Get, func(_, _ float64) {
		if first || open.Peek() {
			first = false
			return
		}
		shown.Set(true)
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(time.Second, func() { ctx.Post(func() { shown.Set(false) }) })
	})
	at := s.Left(54)
	if side == ui.SideLeft {
		at = s.Right(54)
	}
	ui.Textf("%.1f", a.size).Hidden(func() bool { return !shown.Get() }).
		Style(surface, s.Position(s.Absolute), at, s.Top(9), s.Radius(8), s.Padding(4, 8),
			s.FontSize(13), tnum, s.TextColor(ink))
}
