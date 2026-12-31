// Package pencil reads Apple Pencil input on iPadOS: pressure, tilt and
// the high-rate coalesced samples that MyGo's own pointer events do not
// carry. It observes the touches without taking them from the view, so
// fingers still reach MyGo as usual.
//
// On platforms without an implementation (macOS, where MyGo's pointer
// events already carry tablet pressure) NewTracker returns
// errors.ErrUnsupported.
package pencil

import "io"

// Phase is where in a stroke a sample is.
type Phase int

const (
	Began    Phase = 0
	Moved    Phase = 1
	Ended    Phase = 2
	Canceled Phase = 3
)

// Sample is one pencil sample.
type Sample struct {
	// X and Y are in points of the view the pencil touches (MyGo's
	// surface), which are the window's DIPs.
	X, Y float64
	// Pressure is the force, normalized from 0 to 1.
	Pressure float64
	// Altitude is the pencil's angle from the screen in radians (π/2 is
	// upright), and Azimuth its direction in the screen's plane.
	Altitude, Azimuth float64
	// Time is the system's timestamp in seconds.
	Time  float64
	Phase Phase
	// Predicted marks a sample UIKit predicts ahead of the pencil, for
	// lower latency; it is replaced by real samples as they arrive.
	Predicted bool
}

// Finger is a finger on the screen.
type Finger struct {
	// ID tells the finger from the others while it stays down.
	ID int
	// X and Y are in the window's DIPs, as a Sample's.
	X, Y float64
}

// PencilAction is what the user chose, in the system's settings, a
// double tap on the pencil (Apple Pencil 2) or a squeeze (Apple Pencil
// Pro) does.
type PencilAction int

const (
	ActionIgnore       PencilAction = 0
	ActionSwitchEraser PencilAction = 1 // between the eraser and the tool before
	ActionSwitchPrev   PencilAction = 2 // between this tool and the one before
	ActionShowPalette  PencilAction = 3 // the colors
	ActionShowInk      PencilAction = 4 // the tool's size and such
)

// Tracker watches the pencil.
//
//mygo:native
//mygo:mainthread
type Tracker interface {
	// Watch calls f with each batch of samples the pencil produces, in
	// order, until the subscription is closed.
	Watch(f func(samples []Sample)) io.Closer
	// WatchTaps calls f with how many fingers tapped the screen together:
	// two or more, put down and lifted soon, without moving. The fingers
	// still reach MyGo's view as they would.
	WatchTaps(f func(fingers int)) io.Closer
	// WatchFingers calls f with the fingers on the screen each time one
	// goes down, moves or lifts: none once the last lifted. MyGo tells a
	// pinch as steps, with the point between the fingers as one of them
	// moved; f has both where they are.
	WatchFingers(f func(fingers []Finger)) io.Closer
	// WatchPencilTaps calls f with what the user chose a double tap on the
	// pencil, or a squeeze, does, each time one happens.
	WatchPencilTaps(f func(action PencilAction)) io.Closer
	// OnPhone reports whether the device is an iPhone.
	OnPhone() bool
}
