// Package cloud keeps files in the app's folder in iCloud (iCloud
// Documents), which the system carries between the user's devices.
//
// On platforms without an implementation NewFolder returns
// errors.ErrUnsupported. Nothing here touches iCloud before Open.
package cloud

import (
	"context"
	"io"

	"github.com/egoist/mygo/native"
)

var (
	// ErrUnavailable: the user is not signed in to iCloud, has it off for the
	// app, or the app is not signed for it.
	ErrUnavailable = native.NewError("unavailable")
	// ErrChanged: the file is not as the caller last read it.
	ErrChanged = native.NewError("changed")
)

// File is a file in the folder.
type File struct {
	Name string
	// Stamp changes as the file does.
	Stamp string
	// Ready says the newest version is on this device; else Fetch it.
	Ready bool
	// Conflicted says there are versions the system could not choose between.
	Conflicted bool
}

// Version is a version of a file in conflict with the one Read returns.
type Version struct {
	ID   string
	Data []byte
}

// Folder is the app's folder in iCloud.
//
//mygo:native
type Folder interface {
	// Open finds the folder of the container, making it if there is none.
	Open(ctx context.Context, container string) error
	// List returns the files, those not on this device yet too.
	List(ctx context.Context) ([]File, error)
	// Fetch asks for the newest version of a file, without waiting for it.
	Fetch(ctx context.Context, name string) error
	Read(ctx context.Context, name string) ([]byte, error)
	// Write writes the file, if it holds was still: there is none, for
	// an empty was. Else it fails with ErrChanged.
	Write(ctx context.Context, name string, data, was []byte) error
	// Remove removes the file, if it holds was still.
	Remove(ctx context.Context, name string, was []byte) error
	// Conflicts returns the versions in conflict with the file.
	Conflicts(ctx context.Context, name string) ([]Version, error)
	// Resolve drops the versions named by their IDs.
	Resolve(ctx context.Context, name string, ids []string) error
	// Watch calls f as files change, here or on another device.
	Watch(f func()) io.Closer
	// Awake keeps the app running a little after it leaves the screen,
	// until closed.
	Awake() io.Closer
}
