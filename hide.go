package main

import (
	_ "embed"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"nanopaper/locales"
)

// The controls hide, all of them, for the drawing alone to show: by Tab, by
// four fingers tapping, or from the menu. The same bring them back. Where
// there may be no keyboard, a faint button stays in the corner the menu was
// in, for the four fingers are not to be guessed; on a Mac nothing does.

// toggleUI hides the controls, or shows them.
func (a *app) toggleUI() {
	if a.uiHidden.Peek() {
		a.showUI()
	} else {
		a.hideUI()
	}
}

func (a *app) hideUI() {
	// What is open goes with what opened it, and so do the modes whose way
	// out is a control.
	a.sizeOpen.Set(false)
	a.layersOpen.Set(false)
	a.stopPicking()
	if a.boardMode.Peek() {
		a.stopBoards()
	}
	a.uiHidden.Set(true)
	// The control pressed is gone: the keys are the canvas's.
	a.canvas.Focus()
}

func (a *app) showUI() { a.uiHidden.Set(false) }

// hiding makes what hides the controls by the keyboard, and the status bar
// with them.
func (a *app) hiding() {
	// Not while a popover is open, where Tab goes from field to field, as it
	// does in the dialogs, which hold the window's shortcuts.
	ui.Show(func() bool { return !a.sizeOpen.Get() && !a.layersOpen.Get() }, func() {
		ui.Shortcut(0, ui.KeyTab, a.toggleUI)
	})
	ui.Watch(a.uiHidden.Get, func(on, _ bool) {
		if a.touchscreen {
			mygo.SystemBars.SetHidden(on)
		}
	})
}

// showButton is what is left of the controls on a touchscreen: a button to
// bring them back.
func (a *app) showButton() {
	if !a.touchscreen {
		return
	}
	at := s.Right(18)
	if a.toolSide.Peek() == 1 {
		at = s.Left(18)
	}
	a.float(iconButton(iconEye, locales.ShowUI())).
		Style(s.Position(s.Absolute), s.Top(18), at, s.Opacity(0.35)).
		OnClick(a.showUI)
}
