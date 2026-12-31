package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"nanopaper/locales"
)

// A drawing as a file of its own, to keep a copy of or to take to another
// device, and to draw on again once read back: what iCloud holds of it
// (sync.go), a .nanopaper. It says all there is but what was erased. One read
// is always a new drawing, whatever is in the library already.

// drawingFile is the drawing id as such a file. withThumb draws its picture
// anew, as the one kept is of the drawing as it was last left.
func (l library) drawingFile(id string, withThumb bool) ([]byte, error) {
	c, err := l.content(id)
	if err != nil {
		return nil, err
	}
	strokes, boards, layers, _, err := readLog(c.log)
	if err != nil {
		return nil, err
	}
	// Without the strokes erased, which are not to go to others.
	kept := keptStrokes(strokes)
	var b bytes.Buffer
	if err := encodeLog(&b, kept, boards, layers); err != nil {
		return nil, err
	}
	c.log = b.Bytes()
	if withThumb {
		if t, err := thumbOf(kept, c.meta.Paper.valid(), layers); err == nil {
			c.thumb = t
		}
	}
	return c.pack()
}

// thumbOf is the thumbnail of strokes, nil for none.
func thumbOf(strokes []*Stroke, paper Paper, layers []Layer) ([]byte, error) {
	dir, err := os.MkdirTemp(tempDir(), "thumb-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, st := range strokes {
		st.build()
	}
	if err := writeThumb(dir, strokes, paper, layers...); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, thumbName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

// add makes c a new drawing, returning its id.
func (l library) add(c *content) (string, error) {
	id := l.newID()
	return id, l.put(id, c)
}

// exportFile has the user save the drawing id as a file, or on iPadOS share
// it.
func (a *app) exportFile(id string) {
	if id == "" || a.exporting.Peek() != "" {
		return
	}
	if id == a.current {
		a.save()
		a.saver.flush()
	}
	l, name := a.lib, fileName(a.lib.meta(id).Name, cloudExt)
	a.exportWork(func() error {
		b, err := l.drawingFile(id, true)
		if err != nil {
			return err
		}
		tmp := filepath.Join(tempDir(), name)
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			return err
		}
		return handOver(tmp, name)
	})
}

// handOver has the user save the file at tmp under name, or on iPadOS share
// it. Tests replace it.
var handOver = func(tmp, name string) error {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		// The sheet reads the file after Share returns: the system clears
		// the folder.
		return mygo.Share(mygo.ShareOptions{Files: []string{tmp}})
	}
	defer os.Remove(tmp)
	_, err := mygo.Dialog.SaveCopy(tmp, name)
	return err
}

// importFiles has the user choose files of drawings and adds them.
func (a *app) importFiles() {
	if a.current == "" || a.importing.Peek() {
		return
	}
	a.importing.Set(true)
	if a.picturesHeld {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: locales.ImportDrawings(), ButtonLabel: locales.ImportHere(), Multiple: true,
			Filters: []mygo.FileFilter{{Name: "nanopaper", Extensions: []string{cloudExt[1:]}}},
		})
		a.uictx.Post(func() { a.importing.Set(false) })
		if err != nil {
			mygo.Dialog.Error(locales.ImportFailed(), err.Error())
			return
		}
		a.readFiles(paths)
	}()
}

// openFiles adds the drawings of files the system opens with the app, once
// there is a library: they come before, when they start it. On the main
// thread.
func (a *app) openFiles(paths []string) {
	a.toOpen = append(a.toOpen, paths...)
	if a.uictx == nil || a.current == "" || len(a.toOpen) == 0 {
		return
	}
	paths, a.toOpen = a.toOpen, nil
	go a.readFiles(paths)
}

// readFiles reads the drawings in the files at paths, adds them and shows
// the last, and tells of those it cannot read. Not on the main thread.
func (a *app) readFiles(paths []string) {
	var read []*content
	var failed error
	for _, p := range paths {
		c, err := readDrawingFile(p)
		if err != nil {
			failed = errors.Join(failed, errors.New(importError(filepath.Base(p), err)))
			continue
		}
		read = append(read, c)
	}
	a.uictx.Post(func() {
		if err := a.addDrawings(read); err != nil {
			failed = errors.Join(failed, err)
		}
		if failed != nil {
			tell := failed.Error()
			go showImportError(tell)
		}
	})
}

// showImportError tells of files not read. Tests replace it.
var showImportError = func(what string) { mygo.Dialog.Error(locales.ImportFailed(), what) }

func readDrawingFile(path string) (*content, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return unpack(b)
}

// importError says why the file called name was not read.
func importError(name string, err error) string {
	var pe *os.PathError
	switch {
	case errors.Is(err, errLaterFormat):
		return locales.ImportLater(name)
	case errors.As(err, &pe):
		return err.Error()
	}
	return locales.ImportNotDrawing(name)
}

// addDrawings adds drawings to the library and shows the last of them.
func (a *app) addDrawings(cs []*content) error {
	var last string
	var failed error
	for _, c := range cs {
		id, err := a.lib.add(c)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		last = id
	}
	if last != "" {
		a.openDrawing(last)
		a.galleryOpen.Set(false)
		a.syncSoon()
	}
	return failed
}
