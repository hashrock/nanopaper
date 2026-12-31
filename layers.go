package main

import (
	_ "embed"
	"nanopaper/locales"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Layers: each stroke is on one (Stroke.Layer, the layer's ID), and the
// layers draw bottom to top, a stroke over those before it on its own.
// A layer hidden draws nothing. The pen draws on the layer chosen; the
// eraser and the lasso take only its strokes.
//
// A drawing that never had layers set has one, ID 0.

// Layer is one layer of the drawing.
type Layer struct {
	ID     int
	Hidden bool
	// Fade is how much of it its opacity takes away, of 1 (opacity.go).
	Fade float32
}

// layerList returns the layers, bottom to top.
func (d *Document) layerList() []Layer {
	if len(d.Layers) == 0 {
		return []Layer{{ID: 0}}
	}
	return d.Layers
}

// layerAt returns where the layer id is in layerList, or -1.
func (d *Document) layerAt(id int) int {
	return slices.IndexFunc(d.layerList(), func(l Layer) bool { return l.ID == id })
}

// shown reports whether s is drawn: not erased, on a layer not hidden.
func (d *Document) shown(s *Stroke) bool {
	if s.deleted {
		return false
	}
	ls := d.layerList()
	i := slices.IndexFunc(ls, func(l Layer) bool { return l.ID == s.Layer })
	if i < 0 {
		i = 0 // a layer since taken away: the first
	}
	return !ls[i].Hidden
}

// ordered returns the strokes shown, in the order they draw: by layer,
// and on a layer as they were drawn, the pieces of one erased in part where
// it was. Made again only as the drawing
// changes.
func (d *Document) ordered() []*Stroke {
	if d.order != nil && d.orderVer == d.version {
		return d.order
	}
	ls := d.layerList()
	pos := make(map[int]int, len(ls))
	for i, l := range ls {
		if !l.Hidden {
			pos[l.ID] = i
		}
	}
	first := !ls[0].Hidden
	buckets := make([][]placed, len(ls))
	for n, st := range d.Strokes {
		if st.deleted {
			continue
		}
		i, ok := pos[st.Layer]
		if !ok {
			if d.layerAt(st.Layer) >= 0 || !first {
				continue // hidden
			}
			i = 0
		}
		buckets[i] = append(buckets[i], placeOf(st, n))
	}
	out := d.order[:0]
	for _, b := range buckets {
		inPlace(b)
		for _, p := range b {
			if p.st.cutting {
				out = append(out, p.st.pieces...)
				continue
			}
			out = append(out, p.st)
		}
	}
	d.order, d.orderVer = out, d.version
	return out
}

// SetLayers makes ls the layers, and erases the strokes erased, as one
// undoable change.
func (d *Document) SetLayers(ls []Layer, erased []int) {
	for _, i := range erased {
		d.setDeleted(d.Strokes[i], true)
	}
	d.push(action{layers: &[2][]Layer{slices.Clone(d.layerList()), ls}, erased: erased})
	d.setLayers(ls)
}

func (d *Document) setLayers(ls []Layer) {
	d.showLayers(ls)
	d.journal = appendLayersRecord(d.journal, ls)
}

// showLayers shows the layers as ls, with nothing to undo or save.
func (d *Document) showLayers(ls []Layer) {
	d.Layers = ls
	// What shows changes everywhere a layer's strokes are.
	d.version++
	d.dirty, d.dirtyAll = nil, true
}

// --- The layer drawn on ------------------------------------------------------

// activeLayer returns the layer the pen draws on: the one chosen, or the
// top one if that is gone (undone, say).
func (a *app) activeLayer() int {
	id := a.layer.Peek()
	if a.doc.layerAt(id) < 0 {
		ls := a.doc.layerList()
		id = ls[len(ls)-1].ID
		a.layer.Set(id)
	}
	return id
}

// onActive reports whether st is on the layer drawn on, and shown.
func (a *app) onActive(st *Stroke) bool {
	return a.onLayer(st, a.activeLayer()) && a.doc.shown(st)
}

// showActiveLayer shows the layer drawn on, hidden, as the pen draws on it.
func (a *app) showActiveLayer() {
	id := a.activeLayer()
	if i := a.doc.layerAt(id); i >= 0 && a.doc.layerList()[i].Hidden {
		a.toggleLayer(id)
	}
}

// changeLayers sets the layers, undoably, and shows them.
func (a *app) changeLayers(ls []Layer, erased []int) {
	a.settleFade()
	a.restBoards()
	a.clearSelection()
	a.doc.SetLayers(ls, erased)
	a.afterChange()
}

// addLayer adds a layer above the one drawn on, and draws on it.
func (a *app) addLayer() {
	ls := slices.Clone(a.doc.layerList())
	id := 0
	for _, l := range ls {
		id = max(id, l.ID+1)
	}
	at := a.doc.layerAt(a.activeLayer()) + 1
	ls = slices.Insert(ls, at, Layer{ID: id})
	a.layer.Set(id)
	a.changeLayers(ls, nil)
}

// deleteLayer takes the layer drawn on away, and its strokes, and draws
// on the one below (or above, the first taken away).
func (a *app) deleteLayer() {
	ls := slices.Clone(a.doc.layerList())
	if len(ls) < 2 {
		return
	}
	id := a.activeLayer()
	at := a.doc.layerAt(id)
	var erased []int
	for i, st := range a.doc.Strokes {
		if !st.deleted && a.onLayer(st, id) {
			erased = append(erased, i)
		}
	}
	ls = slices.Delete(ls, at, at+1)
	a.layer.Set(ls[max(at-1, 0)].ID)
	a.changeLayers(ls, erased)
}

// onLayer reports whether st is on the layer id (a stroke on a layer
// since taken away is on the first).
func (a *app) onLayer(st *Stroke, id int) bool {
	if st.Layer == id {
		return true
	}
	return a.doc.layerAt(st.Layer) < 0 && a.doc.layerList()[0].ID == id
}

// moveLayer moves the layer drawn on by by places, up (+1) or down.
func (a *app) moveLayer(by int) {
	ls := slices.Clone(a.doc.layerList())
	at := a.doc.layerAt(a.activeLayer())
	to := at + by
	if to < 0 || to >= len(ls) {
		return
	}
	ls[at], ls[to] = ls[to], ls[at]
	a.changeLayers(ls, nil)
}

// toggleLayer hides the layer id, or shows it.
func (a *app) toggleLayer(id int) {
	ls := slices.Clone(a.doc.layerList())
	if i := a.doc.layerAt(id); i >= 0 {
		ls[i].Hidden = !ls[i].Hidden
		a.changeLayers(ls, nil)
	}
}

// --- The layers' popover -------------------------------------------------------

var (
	//go:embed icons/layers.svg
	layersSVG []byte
	//go:embed icons/eye.svg
	eyeSVG []byte
	//go:embed icons/eye-off.svg
	eyeOffSVG []byte
	//go:embed icons/plus.svg
	plusSVG []byte

	iconLayers = ui.MustParseSVG(layersSVG)
	iconEye    = ui.MustParseSVG(eyeSVG)
	iconEyeOff = ui.MustParseSVG(eyeOffSVG)
	iconPlus   = ui.MustParseSVG(plusSVG)
)

// layersButton is the rail's button of the layers, with their list in a
// popover at side.
func (a *app) layersButton(side ui.Side) {
	open := a.layersOpen
	btn := ui.Button("").Label(locales.Layers()).Tooltip(locales.Layers()).Style(openBtn).
		Checked(open).OnClick(func() { open.Set(!open.Peek()) }).
		Children(func() {
			ui.Icon(iconLayers)
			// How many, when more than one.
			ui.Text(func() string {
				a.layersVer.Get()
				return strconv.Itoa(len(a.doc.layerList()))
			}).Hidden(func() bool {
				a.layersVer.Get()
				return len(a.doc.layerList()) < 2
			}).Style(s.Position(s.Absolute), s.Right(5), s.Top(5), s.MinWidth(14), s.Height(14), s.Radius(7),
				s.Padding(0, 3), s.Background(ink), s.TextColor(s.RGB(255, 255, 255)),
				s.FontSize(10), s.FontWeight(s.Bold), s.TextAlign(s.Center), tnum)
		})
	a.popover(btn, open, func(p ui.Element) {
		p.Style(s.Padding(8), s.Gap(2), s.Width(228))
		ui.Dynamic(func() {
			a.layersVer.Get()
			active := a.layer.Get()
			ls := a.doc.layerList()
			for i := len(ls) - 1; i >= 0; i-- {
				l := ls[i]
				ui.Row().Style(s.Align(s.Center), s.Gap(0), s.Height(44), s.Radius(10), s.Padding(0, 8, 0, 0), s.Dynamic(func() s.Attr {
					if l.ID == active {
						return s.Background(s.RGB(236, 236, 234))
					}
					return s.Of()
				})).Children(func() {
					eye, label := iconEye, locales.HideLayer()
					if l.Hidden {
						eye, label = iconEyeOff, locales.ShowLayer()
					}
					iconButton(eye, label).Style(s.FontSize(18), s.Hover(s.Background(s.RGBA(0, 0, 0, 0)))).
						OnClick(func() { a.toggleLayer(l.ID) })
					ui.Button(locales.LayerN(l.ID+1)).Style(iconBtn, s.Width(s.Auto), s.Grow(1),
						s.Justify(s.Start), s.Padding(0, 4), s.FontSize(14), s.TextColor(ink),
						s.Hover(s.Background(s.RGBA(0, 0, 0, 0))), s.Pressed(s.Background(s.RGBA(0, 0, 0, 0))),
						s.Dynamic(func() s.Attr {
							if l.Hidden {
								return s.TextColor(inkSoft)
							}
							return s.Of()
						})).
						AccessSelected(l.ID == active).
						OnClick(func() { a.layer.Set(l.ID) })
					a.layerSwatches(l.ID)
				})
			}
			ui.Box().Style(rule, s.Width(s.Fill))
			ui.Row().Style(s.Gap(0), s.Justify(s.SpaceBetween)).Children(func() {
				at := a.doc.layerAt(active)
				iconButton(iconPlus, locales.AddLayer()).OnClick(a.addLayer)
				iconButton(iconUp, locales.LayerUp()).Disabled(at < 0 || at == len(ls)-1).OnClick(func() { a.moveLayer(1) })
				iconButton(iconDown, locales.LayerDown()).Disabled(at <= 0).OnClick(func() { a.moveLayer(-1) })
				iconButton(iconTrash, locales.DeleteLayer()).Disabled(len(ls) < 2).OnClick(a.deleteLayer)
			})
		})
		ui.Box().Style(rule, s.Width(s.Fill))
		ui.Effect(func() {
			a.layersVer.Get()
			a.layer.Get()
			a.layerOpacity.Set(percentOf(layerFade(a.doc.Layers, a.activeLayer())))
		})
		a.opacitySlider(a.layerOpacity, locales.LayerOpacity(), 0,
			func() { a.fadeLayer(a.layerOpacity.Peek()) }, a.settleFade).Style(s.Padding(4, 8))
	}, ui.Placement{Side: side, Align: s.Center, Offset: 10})
}

// layerSwatches shows up to three of the colors the layer id has.
func (a *app) layerSwatches(id int) {
	var cols [][3]float32
	for i := len(a.doc.Strokes) - 1; i >= 0 && len(cols) < 3; i-- {
		st := a.doc.Strokes[i]
		if st.deleted || !a.onLayer(st, id) || slices.Contains(cols, st.Color) {
			continue
		}
		cols = append(cols, st.Color)
	}
	// At the row's end, as wide whatever their number.
	ui.Row().Style(s.Gap(0), s.Width(26), s.Justify(s.End)).Children(func() {
		for _, c := range cols {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(9), s.Margin(0, -1),
				s.BorderWidth(1), s.BorderColor(s.RGB(255, 255, 255)), s.Background(rgbOf(c, 1)))
		}
	})
}
