package main

import (
	_ "embed"
	"hashpaper/locales"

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
	ink     = s.RGB(38, 38, 42)
	inkSoft = s.RGBA(38, 38, 42, 0.55)
	panel   = s.Of(
		s.Position(s.Absolute), s.Gap(2), s.Padding(4), s.Align(s.Center),
		s.Background(s.RGBA(255, 255, 255, 0.82)), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.06)),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 6, Color: s.RGBA(0, 0, 0, 0.06)}),
	)
	iconBtn = s.Of(
		s.Width(34), s.Height(34), s.Padding(0), s.Radius(7),
		s.Justify(s.Center), s.Align(s.Center),
		s.Background(s.RGBA(0, 0, 0, 0)), s.BorderWidth(0),
		s.TextColor(inkSoft), s.FontSize(18),
		s.Hover(s.Background(s.RGBA(0, 0, 0, 0.05)), s.TextColor(ink)),
		s.Pressed(s.Background(s.RGBA(0, 0, 0, 0.09))),
		s.Checked(s.Background(s.RGBA(0, 0, 0, 0.08)), s.TextColor(ink)),
		s.Disabled(s.Opacity(0.3)),
	)
	rule = s.Of(s.Width(18), s.Height(1), s.Margin(4, 0), s.Background(s.RGBA(0, 0, 0, 0.08)))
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
	railAt, actionsAt, sizeSide, pagesSide := s.Left(14), s.Right(14), ui.SideRight, ui.SideBottom
	if toolsRight {
		railAt, actionsAt, sizeSide = s.Right(14), s.Left(14), ui.SideLeft
	}
	pagesOpen := ui.NewSignal(false)
	ui.Column().Style(panel, s.Top(14), railAt).Children(func() {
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
				OnClick(func() { a.tool.Set(int(t.tool)) })
		}
		ui.Box().Style(rule)
		size := ui.Button("").Label(locales.Size()).Tooltip(locales.SizeKey()).Style(iconBtn).
			Checked(sizeOpen).
			OnClick(func() { sizeOpen.Set(!sizeOpen.Peek()) }).
			Children(func() {
				// A dot as wide as the line, in its color, within the button.
				ui.Box().Style(s.Radius(99), s.Dynamic(func() s.Attr {
					d := float32(4 + a.size.Get()*0.7)
					return s.Of(s.Width(d), s.Height(d), s.Background(swatchColor(a.color.Get())),
						s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.18)))
				}))
			})
		ui.Popover(size, sizeOpen, func(p ui.Element) {
			p.Style(s.Padding(10, 12), s.Radius(10), s.Gap(10))
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Slider(a.size, 0.5, 24).Label(locales.Size()).Style(s.Width(140))
				ui.Textf("%.1f", a.size).Style(s.TextColor(inkSoft), s.FontSize(12), s.Width(26))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(locales.Pencil()).Style(s.TextColor(inkSoft), s.FontSize(12))
				ui.Segmented(a.pencilSmooth, locales.PencilGrain(), locales.PencilSmooth()).Label(locales.PencilTexture())
			})
			ui.Box().Style(rule, s.Width(s.Fill), s.Margin(0))
			a.paletteGrid()
		}, ui.Placement{Side: sizeSide, Align: s.Center, Offset: 10})
		a.layersButton(sizeSide)
		if a.touchscreen {
			// Fingers draw (lit), or pan with the pencil drawing.
			ui.Box().Style(rule)
			iconButton(iconPointer, locales.DrawWithFingers()).Checked(func() bool { return a.pencilOnly.Get() == 0 }).
				OnClick(func() { a.pencilOnly.Set(1 - a.pencilOnly.Peek()) })
		}
		ui.Box().Style(rule)
		iconButton(iconUndo, locales.UndoKey()).Disabled(func() bool { return !a.canUndo.Get() }).OnClick(a.undo)
		iconButton(iconRedo, locales.RedoKey()).Disabled(func() bool { return !a.canRedo.Get() }).OnClick(a.redo)
	})

	// The zoom, what acts on the selection or the drawing, and the rest.
	ui.Row().Style(panel, s.Top(14), actionsAt).Children(func() {
		// The gallery, once the app has a library (not in tests).
		iconButton(iconGrid, locales.DrawingsKey()).Hidden(func() bool { return a.docName.Get() == "" }).
			Tooltip(func() string { return locales.DrawingsOf(a.docName.Get()) }).OnClick(a.showGallery)
		ui.Button(func() string { return a.zoomText.Get() }).Label(locales.ResetView()).Tooltip(locales.ResetViewKey()).
			Style(iconBtn, s.Width(s.Auto), s.Padding(0, 8), s.FontSize(12)).
			OnClick(a.resetView)
		iconButton(iconTrash, locales.DeleteSelection()).Hidden(func() bool { return !a.hasSel.Get() }).OnClick(a.deleteSelection)
		iconButton(iconFrame, locales.Artboards()).Checked(a.boardMode).OnClick(func() {
			if a.boardMode.Peek() {
				a.stopBoards()
			} else {
				a.startBoards()
			}
		})
		pages := iconButton(iconPages, locales.Pages()).Checked(pagesOpen).OnClick(func() { pagesOpen.Set(!pagesOpen.Peek()) })
		a.pagesPanel(pages, pagesOpen, pagesSide)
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
			})
		iconButton(iconMore, locales.More()).Menu(func(m *ui.Menu) {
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
			m.Item(locales.SettingsMenu()).Shortcut(ui.Cmd, ui.KeyComma).OnClick(func() { a.settingsOpen.Set(true) })
			m.Separator()
			m.Item(locales.ClearAll()).Danger().OnClick(func() {
				a.clearSelection()
				a.doc.Clear()
				a.afterChange()
			})
		})
	})
}
