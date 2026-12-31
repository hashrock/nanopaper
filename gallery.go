package main

import (
	_ "embed"
	"image/png"
	"nanopaper/locales"
	"os"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The gallery: the drawings of the library (library.go), to open one,
// start a new one, name, copy or delete them.

var (
	//go:embed icons/layout-grid.svg
	gridSVG  []byte
	iconGrid = ui.MustParseSVG(gridSVG)
	//go:embed icons/import.svg
	importSVG  []byte
	iconImport = ui.MustParseSVG(importSVG)
)

// loadDrawing makes the drawing id the one shown, as saved, with nothing
// selected or under way.
func (a *app) loadDrawing(id string) {
	dir := a.lib.path(id)
	d, v, compact := load(dir)
	a.doc = d
	a.cur, a.predicted = nil, a.predicted[:0]
	a.panning = false
	a.bd = boardDrag{}
	a.two = twoFingers{}
	a.cache = cache{}
	a.angle, a.turnTo = 0, 0
	a.view = View{Zoom: 1}
	if v[2] > 0 {
		a.view = View{TX: v[0], TY: v[1], Zoom: v[2]}
	}
	a.saver = newSaver(dir)
	if compact {
		a.saver.Compact(slices.Clone(d.Strokes), d.Boards, d.Layers)
	}
	a.current = id
	m := a.lib.meta(id)
	a.docName.Set(m.Name)
	d.Paper = m.Paper.valid()
	a.paper.Set(int(d.Paper))
	a.pageCount.Set(len(d.Boards))
	ls := d.layerList()
	a.layer.Set(ls[len(ls)-1].ID)
	a.layersVer.Update(func(v int) int { return v + 1 })
	a.canUndo.Set(false)
	a.canRedo.Set(false)
	a.showZoom()
	if a.dataDir != "" {
		saveSettings(a.dataDir, a.settingsNow())
	}
}

// startDrawing is the drawing to show at start: the one open last, else
// the last changed, else a new one.
func (a *app) startDrawing(current string) string {
	l := a.lib.list()
	for _, d := range l {
		if d.ID == current {
			return current
		}
	}
	if len(l) > 0 {
		return l[0].ID
	}
	id, _ := a.lib.create(locales.Untitled())
	return id
}

// leaveDrawing saves the drawing shown and its thumbnail.
func (a *app) leaveDrawing() {
	if a.current == "" {
		return
	}
	a.clearSelection()
	a.save()
	a.saver.Close()
	a.saver = nil
	a.thumbnail(a.current)
	a.syncSoon()
}

// thumbnail writes the thumbnail of the drawing shown, as the drawing id,
// on a goroutine, and lists the drawings anew once it has.
func (a *app) thumbnail(id string) {
	if a.picturesHeld {
		return
	}
	shown := a.doc.ordered()
	strokes := make([]*Stroke, len(shown))
	for i, st := range shown {
		strokes[i] = &Stroke{Brush: st.Brush, Size: st.Size, Color: st.Color, Flow: st.Flow, Fade: st.Fade, Layer: st.Layer, Cut: st.Cut, Pts: st.Pts}
	}
	dir, paper := a.lib.path(id), a.doc.Paper
	layers := slices.Clone(a.doc.Layers)
	ctx := a.uictx
	a.thumbing.Add(1)
	draw := func() {
		defer a.thumbing.Done()
		for _, st := range strokes {
			st.build()
		}
		writeThumb(dir, strokes, paper, layers...)
		if ctx != nil {
			ctx.Post(a.listDrawings)
		}
	}
	if a.thumbsNow {
		// Tests: with no window, the renderer makes its frames on the
		// goroutine it runs on, beside the tester's.
		draw()
		return
	}
	go draw()
}

// openDrawing shows the drawing id in place of the one shown.
func (a *app) openDrawing(id string) {
	if id == a.current {
		return
	}
	a.leaveDrawing()
	a.stopBoards()
	a.loadDrawing(id)
	a.canvas.Repaint()
	a.listDrawings()
}

// newDrawing starts a drawing, empty.
func (a *app) newDrawing() {
	id, err := a.lib.create(locales.Untitled())
	if err != nil {
		return
	}
	a.openDrawing(id)
	a.galleryOpen.Set(false)
}

func (a *app) listDrawings() {
	a.drawings = a.lib.list()
	a.drawingsVer.Set(a.drawingsVer.Peek() + 1)
}

// showGallery opens the gallery, with the drawing shown as it is now.
func (a *app) showGallery() {
	if a.current == "" {
		return
	}
	a.save()
	a.thumbnail(a.current)
	a.listDrawings()
	a.galleryOpen.Set(true)
}

func (a *app) duplicateDrawing(id string) {
	if id == a.current {
		a.save()
		a.saver.flush()
	}
	if _, err := a.lib.duplicate(id); err == nil {
		a.listDrawings()
		a.syncSoon()
	}
}

func (a *app) renameDrawing(id, name string) {
	name = strings.TrimSpace(name)
	if name == "" || a.lib.rename(id, name) != nil {
		return
	}
	if id == a.current {
		a.docName.Set(name)
	}
	a.listDrawings()
	a.syncSoon()
}

// deleteDrawing moves the drawing id to the trash; the drawing shown, the
// last changed of the others shows in its place, or a new one.
func (a *app) deleteDrawing(id string) {
	if id == a.current {
		a.saver.Close()
		a.saver = nil
		a.current = ""
	}
	if a.lib.trash(id) != nil {
		return
	}
	if a.current == "" {
		next := ""
		if l := a.lib.list(); len(l) > 0 {
			next = l[0].ID
		} else if n, err := a.lib.create(locales.Untitled()); err == nil {
			next = n
		}
		if next != "" {
			a.stopBoards()
			a.loadDrawing(next)
			a.canvas.Repaint()
		}
	}
	a.listDrawings()
	a.syncSoon()
}

// thumbBitmap is the thumbnail of d, read once a version.
func (a *app) thumbBitmap(d drawingInfo) *ui.Bitmap {
	if d.Thumb == "" {
		return nil
	}
	key := d.Thumb + d.ThumbAt.String()
	if bm, ok := a.thumbs[key]; ok {
		return bm
	}
	f, err := os.Open(d.Thumb)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil
	}
	if a.thumbs == nil {
		a.thumbs = map[string]*ui.Bitmap{}
	}
	bm := ui.NewBitmap(img)
	a.thumbs[key] = bm
	return bm
}

var (
	cardW    = float32(208)
	cardImgH = float32(156)
	paperBg  = s.RGB(250, 248, 243)
)

// gallery is the gallery's dialog, and those it opens.
func (a *app) gallery() {
	a.dialog(a.galleryOpen, func(panel ui.Element) {
		// Most of the window, the drawings scrolling under the title.
		panel.Label(locales.Drawings()).Style(s.Width(s.Percent(92)), s.MaxWidth(1200), s.Height(s.Percent(88)),
			s.Padding(20), s.Gap(14), s.Radius(14))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(locales.Drawings()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.TextColor(ink), s.Shrink(0))
			ui.Spacer()
			// Its words do not fit an iPhone, beside the others.
			size := ui.Current().Size()
			ui.Show(func() bool { return size.Get().Width < narrowWidth },
				func() { iconButton(iconImport, locales.Import()).Disabled(a.importing.Get).OnClick(a.importFiles) },
				func() { ui.Button(locales.Import()).Disabled(a.importing.Get).OnClick(a.importFiles) })
			ui.PrimaryButton(locales.NewDrawing()).OnClick(a.newDrawing)
			iconButton(iconX, locales.CloseKey()).OnClick(func() { a.galleryOpen.Set(false) })
		})
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Box().Style(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(16)).Children(func() {
				// Made anew as the drawings change: the dialog's content is
				// made once as it opens.
				ui.Dynamic(func() {
					a.drawingsVer.Get()
					for _, d := range a.drawings {
						a.galleryCard(d)
					}
				})
			})
		})
	})

	a.dialog(a.renameOpen, func(panel ui.Element) {
		panel.Label(locales.Rename()).Style(s.Width(s.Percent(92)), s.MaxWidth(380), s.Padding(20), s.Gap(14), s.Radius(14))
		ui.Text(locales.Rename()).Style(s.FontWeight(s.Bold), s.FontSize(15), s.TextColor(ink))
		done := func() {
			a.renameDrawing(a.renaming, a.renameText.Peek())
			a.renameOpen.Set(false)
		}
		ui.TextInput(a.renameText).OnSubmit(done).Label(locales.Name())
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(locales.Cancel()).OnClick(func() { a.renameOpen.Set(false) })
			ui.PrimaryButton(locales.RenameDone()).OnClick(done)
		})
	})

	a.alert(a.deleteOpen, func() string { return locales.DeleteDrawing(a.deleteName.Get()) },
		locales.DeleteDrawingNote(),
		ui.AlertButton{Label: locales.Cancel()},
		ui.AlertButton{Label: locales.Delete(), Destructive: true, OnClick: func() { a.deleteDrawing(a.deleting) }})
}

// galleryCard is a drawing in the gallery: its picture opens it.
func (a *app) galleryCard(d drawingInfo) {
	ui.Column().Style(s.Width(cardW), s.Gap(6)).Children(func() {
		open := ui.Button("").Label(locales.OpenDrawing(d.Name)).Style(s.Width(cardW), s.Height(cardImgH), s.Padding(6),
			s.Radius(10), s.Background(paperBg), s.BorderWidth(1), s.BorderColor(s.RGBA(38, 38, 42, 0.12)))
		if d.ID == a.current {
			open.Style(s.BorderWidth(2), s.BorderColor(ink))
		}
		open.OnClick(func() {
			a.openDrawing(d.ID)
			a.galleryOpen.Set(false)
		}).Children(func() {
			if bm := a.thumbBitmap(d); bm != nil {
				ui.Image(bm).Style(s.Width(s.Fill), s.Height(s.Fill))
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				ui.Text(d.Name).Style(s.FontSize(13), s.TextColor(ink))
				ui.Text(d.Modified.Format("2006/01/02 15:04")).Style(s.FontSize(11), s.TextColor(inkSoft))
			})
			iconButton(iconMore, locales.DrawingActions(d.Name)).Style(s.Width(28)).Menu(func(m *ui.Menu) {
				m.Item(locales.RenameMenu()).OnClick(func() {
					a.renaming = d.ID
					a.renameText.Set(d.Name)
					a.renameOpen.Set(true)
				})
				m.Item(locales.Duplicate()).OnClick(func() { a.duplicateDrawing(d.ID) })
				m.Item(locales.ExportFile()).Disabled(a.exporting.Peek() != "").OnClick(func() { a.exportFile(d.ID) })
				m.Separator()
				m.Item(locales.DeleteMenu()).Danger().OnClick(func() {
					a.deleting = d.ID
					a.deleteName.Set(d.Name)
					a.deleteOpen.Set(true)
				})
			})
		})
	})
}
