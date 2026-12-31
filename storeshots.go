//go:build storeshots

package main

// The scenes of the App Store's screenshots, only in a build with the tag
// storeshots: STORE_SCENE, 1 to 4, is the one the app opens with. They are
// not saved, and no drawing is read. On an iPhone's simulator:
//
//	GOFLAGS=-tags=storeshots go tool mygo dev -platform ios -device <name>
//	SIMCTL_CHILD_STORE_SCENE=2 xcrun simctl launch booted <id> -AppleLanguages "(ja)"
//	xcrun simctl io booted screenshot 2.png

import (
	"math"
	"math/rand"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
)

func init() {
	scene := os.Getenv("STORE_SCENE")
	if scene == "" {
		scene = "1"
	}
	staged = func(a *app) func() {
		return func() {
			a.layout()
			ctx := ui.Current()
			// Once the window has its size.
			time.AfterFunc(time.Second, func() { ctx.Post(func() { a.stage(scene) }) })
		}
	}
}

func (a *app) stage(scene string) {
	orange := [3]uint8{244, 170, 96}
	a.docName.Set("nanopaper")
	switch scene {
	case "1": // a sketch in pencil
		a.stageCat(false, 30)
	case "2": // colors
		a.stageCat(true, 180)
		a.color.Set(orange)
		a.sizeOpen.Set(true)
	case "3": // pages, one selected
		k := &sk{d: &Document{}, rng: rand.New(rand.NewSource(3))}
		var bs []Board
		for i := range 4 {
			x, y := float32(700-(i%2)*318), float32(120+(i/2)*460)
			k.page(x, y, 300, i)
			bs = append(bs, Board{x, y, 300, 300 * math.Sqrt2})
		}
		for _, st := range k.d.Strokes {
			a.doc.Add(st)
		}
		a.doc.SetBoards(bs)
		a.afterChange()
		a.view = View{TX: 76 - 382*0.56, TY: 155 - 120*0.56, Zoom: 0.56}
		a.pagePreview.Set(false)
		a.startBoards()
		a.boardSel.Set(1)
	case "4": // the feel of a finger's lines
		a.stageCat(true, 30)
		a.settingsTab.Set(1)
		a.settingsOpen.Set(true)
	}
	a.showZoom()
	a.canvas.Repaint()
}

// stageCat draws the cat, down by down.
func (a *app) stageCat(colored bool, down float32) {
	const x, y = 262, 400
	if colored {
		fillIn(a.doc, [3]uint8{244, 170, 96}, x, y, -62, -38, -68, -90, -56, -88, -26, -58, 26, -58, 56, -88, 68, -90, 62, -38, 80, -8, 72, 28, 46, 50, 66, 100, 84, 160, 88, 220, 70, 258, 0, 264, -70, 258, -88, 220, -84, 160, -66, 100, -46, 50, -72, 28, -80, -8)
	}
	k := &sk{d: &Document{}, rng: rand.New(rand.NewSource(5))}
	k.cat(x, y)
	k.plant(130, 616)
	for _, st := range k.d.Strokes {
		a.doc.Add(st)
	}
	a.afterChange()
	a.view = View{TY: down, Zoom: 1}
}
