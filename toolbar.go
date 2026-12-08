package main

import (
	_ "embed"
	"fmt"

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
			name string
		}{
			{ToolPencil, iconPencil, "鉛筆 (P)"},
			{ToolInk, iconPen, "ペン (B)"},
			{ToolEraser, iconEraser, "消しゴム (E)"},
			{ToolSelect, iconLasso, "選択 (V)"},
		} {
			iconButton(t.icon, t.name).
				Checked(func() bool { return Tool(a.tool.Get()) == t.tool }).
				OnClick(func() { a.tool.Set(int(t.tool)) })
		}
		ui.Box().Style(rule)
		size := ui.Button("").Label("太さ").Tooltip("太さ ([ ])").Style(iconBtn).
			Checked(sizeOpen).
			OnClick(func() { sizeOpen.Set(!sizeOpen.Peek()) }).
			Children(func() {
				// A dot as wide as the line, within the button.
				ui.Box().Style(s.Radius(99), s.Background(ink), s.Dynamic(func() s.Attr {
					d := float32(4 + a.size.Get()*0.7)
					return s.Of(s.Width(d), s.Height(d))
				}))
			})
		ui.Popover(size, sizeOpen, func(p ui.Element) {
			p.Style(s.Padding(10, 12), s.Radius(10), s.Gap(10))
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Slider(a.size, 0.5, 24).Label("太さ").Style(s.Width(140))
				ui.Textf("%.1f", a.size).Style(s.TextColor(inkSoft), s.FontSize(12), s.Width(26))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text("鉛筆").Style(s.TextColor(inkSoft), s.FontSize(12))
				ui.Segmented(a.pencilSmooth, "紙目あり", "なめらか").Label("鉛筆の質感")
			})
		}, ui.Placement{Side: sizeSide, Align: s.Center, Offset: 10})
		if a.touchscreen {
			// Fingers draw (lit), or pan with the pencil drawing.
			ui.Box().Style(rule)
			iconButton(iconPointer, "指で描く").Checked(func() bool { return a.pencilOnly.Get() == 0 }).
				OnClick(func() { a.pencilOnly.Set(1 - a.pencilOnly.Peek()) })
		}
		ui.Box().Style(rule)
		iconButton(iconUndo, "取り消す (⌘Z)").Disabled(func() bool { return !a.canUndo.Get() }).OnClick(a.undo)
		iconButton(iconRedo, "やり直す (⇧⌘Z)").Disabled(func() bool { return !a.canRedo.Get() }).OnClick(a.redo)
	})

	// The zoom, what acts on the selection or the drawing, and the rest.
	ui.Row().Style(panel, s.Top(14), actionsAt).Children(func() {
		// The gallery, once the app has a library (not in tests).
		iconButton(iconGrid, "絵の一覧 (⌘O)").Hidden(func() bool { return a.docName.Get() == "" }).
			Tooltip(func() string { return "絵の一覧 (⌘O) — " + a.docName.Get() }).OnClick(a.showGallery)
		ui.Button(func() string { return a.zoomText.Get() }).Label("100%・回転なしに戻す").Tooltip("100%・回転なしに戻す (⌘0)").
			Style(iconBtn, s.Width(s.Auto), s.Padding(0, 8), s.FontSize(12)).
			OnClick(a.resetView)
		iconButton(iconTrash, "選択を削除 (Delete)").Hidden(func() bool { return !a.hasSel.Get() }).OnClick(a.deleteSelection)
		iconButton(iconFrame, "アートボード (F)").Checked(a.boardMode).OnClick(func() {
			if a.boardMode.Peek() {
				a.stopBoards()
			} else {
				a.startBoards()
			}
		})
		pages := iconButton(iconPages, "ページ").Checked(pagesOpen).OnClick(func() { pagesOpen.Set(!pagesOpen.Peek()) })
		a.pagesPanel(pages, pagesOpen, pagesSide)
		iconButton(iconDownload, "PNG で書き出し").
			Disabled(func() bool { return a.exporting.Get() != "" }).
			Tooltip(func() string {
				if t := a.exporting.Get(); t != "" {
					return t
				}
				return "PNG で書き出し"
			}).
			Menu(func(m *ui.Menu) {
				m.Item("画面を書き出し").OnClick(a.exportScreen)
				if a.sel.any() {
					m.Item("選択を書き出し").Shortcut(ui.Cmd, ui.KeyE).OnClick(a.export)
				} else {
					m.Item("絵全体を書き出し").Shortcut(ui.Cmd, ui.KeyE).OnClick(a.export)
				}
				m.Item("アートボードを編集…").OnClick(a.startBoards)
				m.Separator()
				m.Item(fmt.Sprintf("ページをすべて書き出し（%d枚）", len(a.doc.Boards))).
					Disabled(len(a.doc.Boards) == 0).OnClick(a.exportPages)
			})
		iconButton(iconMore, "その他").Menu(func(m *ui.Menu) {
			if a.current != "" {
				m.Item("新規作成").Shortcut(ui.Cmd, ui.KeyN).OnClick(a.newDrawing)
				m.Item("開く…").Shortcut(ui.Cmd, ui.KeyO).OnClick(a.showGallery)
				m.Item("名前を変更…").OnClick(func() {
					a.renaming = a.current
					a.renameText.Set(a.docName.Peek())
					a.renameOpen.Set(true)
				})
				m.Item("複製").OnClick(func() { a.duplicateDrawing(a.current) })
				m.Separator()
			}
			m.Item("設定…").Shortcut(ui.Cmd, ui.KeyComma).OnClick(func() { a.settingsOpen.Set(true) })
			m.Separator()
			m.Item("すべて消去").Danger().OnClick(func() {
				a.clearSelection()
				a.doc.Clear()
				a.afterChange()
			})
		})
	})
}
