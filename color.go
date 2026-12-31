package main

import (
	_ "embed"
	"nanopaper/locales"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The colors to draw with, in the size's popover: a palette; any other, the
// user's own, made there (mixer.go) or taken from the drawing (pick.go); and
// those of them the user saved, one set for all drawings. The palette's first
// is the ink's black, a little lighter for the pencil, as before there were
// colors.

var (
	//go:embed icons/palette.svg
	mixSVG []byte
	//go:embed icons/pipette.svg
	pipetteSVG []byte

	iconMix     = ui.MustParseSVG(mixSVG)
	iconPipette = ui.MustParseSVG(pipetteSVG)
)

// ownColor is app.color while the color drawn with is none of the palette's
// but app.own.
const ownColor = -1

// savedMost is the most colors saved: four rows.
const savedMost = 32

var palette = [][3]uint8{
	{33, 33, 38}, {112, 112, 118}, {176, 176, 180}, {255, 255, 255},
	{214, 58, 48}, {238, 132, 44}, {242, 196, 48}, {96, 168, 72},
	{38, 140, 150}, {48, 98, 206}, {124, 78, 188}, {228, 112, 160},
	{132, 88, 56}, {238, 200, 168}, {150, 198, 238}, {34, 46, 96},
}

// colorOf returns the palette's color i, as a stroke's, for the brush b.
func colorOf(i int, b Brush) [3]float32 {
	if i <= 0 || i >= len(palette) {
		if is, _, _ := b.pencil(); is {
			return [3]float32{0.13, 0.13, 0.15}
		}
		return [3]float32{0.05, 0.05, 0.08}
	}
	c := palette[i]
	return [3]float32{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255}
}

// rgbOf is a stroke's color c, at alpha.
func rgbOf(c [3]float32, alpha float32) s.Color {
	b := func(v float32) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }
	return s.RGBA(b(c[0]), b(c[1]), b(c[2]), alpha)
}

// strokeColor is the color c as a stroke's.
func strokeColor(c [3]uint8) [3]float32 {
	return [3]float32{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255}
}

func opaque(c [3]uint8) s.Color { return s.RGB(c[0], c[1], c[2]) }

// colorFor is the color drawn with, as a stroke's of the brush b.
func (a *app) colorFor(b Brush) [3]float32 {
	if i := a.color.Peek(); i != ownColor {
		return colorOf(i, b)
	}
	return strokeColor(a.own.Peek())
}

// colorShown is the color drawn with, as it shows; it follows it.
func (a *app) colorShown() [3]uint8 {
	if i := a.color.Get(); i != ownColor {
		return palette[i]
	}
	return a.own.Get()
}

// swatch is a round button of the color c, named name.
func swatch(c [3]uint8, name string) ui.Element {
	bg := s.Background(opaque(c))
	return ui.Button("").Label(name).Style(
		s.Width(24), s.Height(24), s.Padding(0), s.Radius(99),
		bg, s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.12)),
		s.Hover(bg, s.BorderColor(s.RGBA(0, 0, 0, 0.3))),
		s.Pressed(bg),
		// Chosen: a white gap, then a thin dark ring.
		s.Checked(bg, s.BorderWidth(2), s.BorderColor(s.RGB(255, 255, 255)),
			s.Shadow(s.BoxShadow{Spread: 1.5, Color: ink})),
	)
}

// paletteGrid shows the palette, the color drawn with checked. Picking one
// with strokes selected colors them too.
func (a *app) paletteGrid() {
	ui.Column().Style(s.Gap(8)).Children(func() {
		for row := 0; row < len(palette); row += 8 {
			ui.Row().Style(s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
				for i := row; i < min(row+8, len(palette)); i++ {
					swatch(palette[i], locales.ColorN(i+1)).Checked(func() bool { return a.color.Get() == i }).
						OnClick(func() { a.pickColor(i) })
				}
			})
		}
	})
}

// colorPanel is the colors: the palette, what makes any other, and those
// saved.
func (a *app) colorPanel() {
	a.paletteGrid()
	ui.Row().Style(s.Gap(8)).Children(func() {
		look := s.Of(s.Grow(1), s.Basis(0), s.Height(36), s.Padding(0, 6), s.Gap(6), s.FontSize(13),
			s.Checked(s.Background(s.RGB(228, 228, 226)), s.TextColor(ink)))
		ui.Button("").Label(locales.MixColor()).Style(look).Checked(a.mixOpen).
			OnClick(func() { a.mixOpen.Set(!a.mixOpen.Peek()) }).
			Children(func() { ui.Icon(iconMix); ui.Text(locales.MixColor()) })
		ui.Button("").Label(locales.PickColorKey()).Tooltip(locales.PickColorKey()).Style(look).
			OnClick(a.startPicking).
			Children(func() { ui.Icon(iconPipette); ui.Text(locales.PickColor()) })
	})
	ui.Show(a.mixOpen.Get, a.mixer)
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Text(locales.SavedColors()).Style(s.TextColor(inkSoft), s.FontSize(13), s.Grow(1))
		small := s.Of(s.Width(36), s.Height(36), s.FontSize(18))
		iconButton(iconPlus, locales.SaveColor()).Style(small).
			Disabled(func() bool { return !a.canSaveColor() }).OnClick(a.saveColor)
		iconButton(iconTrash, locales.UnsaveColor()).Style(small).
			Disabled(func() bool { return a.savedAt() < 0 }).OnClick(a.unsaveColor)
	})
	ui.Dynamic(func() {
		saved := a.saved.Get()
		if len(saved) == 0 {
			ui.Text(locales.NoSavedColors()).Style(s.TextColor(inkSoft), s.FontSize(12))
			return
		}
		// As the palette's, whose rows are spread over the width.
		ui.Column().Style(s.Gap(8)).Children(func() {
			for from := 0; from < len(saved); from += 8 {
				ui.Row().Style(s.Gap(8), s.Justify(s.SpaceBetween)).Children(func() {
					for i := from; i < from+8; i++ {
						if i >= len(saved) {
							ui.Box().Style(s.Width(24))
							continue
						}
						c := saved[i]
						swatch(c, locales.SavedColorN(i+1)).
							Checked(func() bool { return a.color.Get() == ownColor && a.own.Get() == c }).
							OnClick(func() { a.pickOwn(c) })
					}
				})
			}
		})
	})
}

// savedAt is where the color drawn with is among those saved, or -1; it
// follows both.
func (a *app) savedAt() int {
	saved, c := a.saved.Get(), a.own.Get()
	if a.color.Get() != ownColor {
		return -1
	}
	return slices.Index(saved, c)
}

// canSaveColor reports whether the color drawn with is the user's own, not
// saved yet, with room for it.
func (a *app) canSaveColor() bool {
	return a.savedAt() < 0 && a.color.Get() == ownColor && len(a.saved.Get()) < savedMost
}

// saveColor saves the color drawn with, after the others.
func (a *app) saveColor() {
	if a.canSaveColor() {
		a.saved.Set(append(slices.Clone(a.saved.Peek()), a.own.Peek()))
		a.keepSettings()
	}
}

// unsaveColor takes the color drawn with out of those saved. It is drawn
// with still, and so can be saved again.
func (a *app) unsaveColor() {
	if i := a.savedAt(); i >= 0 {
		a.saved.Set(slices.Delete(slices.Clone(a.saved.Peek()), i, i+1))
		a.keepSettings()
	}
}

// pickColor draws with the palette's color i, and colors the strokes
// selected with it, undoably.
func (a *app) pickColor(i int) {
	a.color.Set(i)
	a.colorPicked()
}

// pickOwn is pickColor with any color.
func (a *app) pickOwn(c [3]uint8) {
	a.showOwn(c)
	a.colorPicked()
}

// showOwn draws with c, as it is being chosen: colorPicked once it is.
func (a *app) showOwn(c [3]uint8) {
	a.own.Set(c)
	a.color.Set(ownColor)
}

// colorPicked keeps the color drawn with, and colors the selection.
func (a *app) colorPicked() {
	a.keepSettings()
	a.restyleSelection(func(st *Stroke) bool {
		c := a.colorFor(st.Brush)
		if st.Color == c {
			return false
		}
		st.Color = c
		return true
	})
}

// keepSettings saves the settings, once the app has a folder for them.
func (a *app) keepSettings() {
	if a.dataDir != "" {
		saveSettings(a.dataDir, a.settingsNow())
	}
}
