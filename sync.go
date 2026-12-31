package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"nanopaper/locales"
	"nanopaper/modules/cloud"
)

// Syncing the library with iCloud, once the user turns it on. The drawings
// on the device stay the ones the app works with; in iCloud each has a
// file of its own, a zip of its folder. For each drawing, sync.json keeps
// what it was when both sides last agreed (base), so a side that differs
// from it is one that changed:
//
//	only here     the file is written
//	only there    the drawing is replaced
//	both          both are kept, theirs as a drawing of its own
//
// Nothing is taken as deleted for being missing, as a drawing also is when
// the user signs out: deleting one leaves <id>.deleted in iCloud, saying
// what it was. A drawing deleted on another device moves to trash/ here,
// and only if it is as it was there; one changed since is written back.

const (
	// cloudReady shows the switch in the settings. It needs the app signed for
	// the container (scripts/sign-icloud.sh); without, it only says iCloud is
	// unavailable.
	cloudReady     = true
	cloudContainer = "iCloud.com.hashrock.nanopaper"
	syncName       = "sync.json"
	cloudExt       = ".nanopaper"
	deletedExt     = ".deleted"
	packInfoName   = "info.json"
	// packFormat is that of the files written; a file of a later one is
	// left alone.
	packFormat = 1
	// packMost bounds what a file unpacks to.
	packMost = 1 << 30
)

type packInfo struct {
	Format int `json:"format"`
	drawingMeta
}

// content is a drawing's content, as its files hold it.
type content struct {
	meta      drawingMeta
	log       []byte
	view      []byte
	thumb     []byte
	hash      string // of the strokes, pages, layers, name and paper
	logHash   string // ... without the name and the paper
	untouched bool   // nothing drawn
}

// newContent makes a content of a log, hashing what the log says and not
// its bytes, which compacting changes.
func newContent(log []byte, meta drawingMeta) (*content, error) {
	strokes, boards, layers, _, err := readLog(log)
	if err != nil {
		return nil, err
	}
	c := &content{meta: meta, log: log, untouched: len(boards) == 0 && len(layers) == 0}
	h := sha256.New()
	// In the order load has them, which a log written anew is in.
	kept := keptStrokes(strokes)
	c.untouched = c.untouched && len(kept) == 0
	var rec []byte
	for _, st := range kept {
		rec = appendStrokeRecord(rec[:0], st)
		h.Write(rec)
	}
	if len(boards) > 0 {
		h.Write(appendBoardsRecord(nil, boards))
	}
	if len(layers) > 0 {
		h.Write(appendLayersRecord(nil, layers))
	}
	c.logHash = hex.EncodeToString(h.Sum(nil))
	fmt.Fprintf(h, "%q %d", meta.Name, meta.Paper)
	c.hash = hex.EncodeToString(h.Sum(nil))
	return c, nil
}

// keptStrokes are the strokes of a log not erased, in the order they draw in.
func keptStrokes(strokes []*Stroke) []*Stroke {
	var kept []placed
	for i, s := range strokes {
		if !s.deleted {
			kept = append(kept, placeOf(s, i))
		}
	}
	inPlace(kept)
	out := make([]*Stroke, len(kept))
	for i, k := range kept {
		k.st.place = 0
		out[i] = k.st
	}
	return out
}

func (c *content) pack() ([]byte, error) {
	info, err := json.Marshal(packInfo{packFormat, c.meta})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, f := range []struct {
		name string
		data []byte
	}{{packInfoName, info}, {logName, c.log}, {viewName, c.view}, {thumbName, c.thumb}} {
		if f.data == nil {
			continue
		}
		w, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// errLaterFormat: a file of a later version of the app.
var errLaterFormat = errors.New("a drawing of a later format")

func unpack(data []byte) (*content, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		switch f.Name {
		case packInfoName, logName, viewName, thumbName:
		default:
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r, packMost+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		if len(b) > packMost {
			return nil, errors.New("too large a drawing")
		}
		files[f.Name] = b
	}
	var info packInfo
	if err := json.Unmarshal(files[packInfoName], &info); err != nil {
		return nil, err
	}
	if info.Format > packFormat {
		return nil, errLaterFormat
	}
	if info.Format != packFormat {
		return nil, fmt.Errorf("a drawing of format %d", info.Format)
	}
	c, err := newContent(files[logName], info.drawingMeta)
	if err != nil {
		return nil, err
	}
	c.view, c.thumb = files[viewName], files[thumbName]
	return c, nil
}

// stamp changes as the drawing id's log or meta.json does; "" for none.
func (l library) stamp(id string) string {
	if st, err := os.Stat(l.path(id)); err != nil || !st.IsDir() {
		return ""
	}
	s := "-"
	for _, n := range []string{logName, metaName} {
		if st, err := os.Stat(filepath.Join(l.path(id), n)); err == nil {
			s += fmt.Sprintf("%d.%d-", st.ModTime().UnixNano(), st.Size())
		}
	}
	return s
}

// content reads the drawing id. What cannot be read is an error, never an
// empty drawing.
func (l library) content(id string) (*content, error) {
	dir := l.path(id)
	log, err := os.ReadFile(filepath.Join(dir, logName))
	if os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join(dir, oldGobName)); !os.IsNotExist(err) {
			return nil, errors.New("a drawing of an earlier version, not opened yet")
		}
		log = []byte(logMagic)
	} else if err != nil {
		return nil, err
	}
	var m drawingMeta
	b, err := os.ReadFile(filepath.Join(dir, metaName))
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	c, err := newContent(log, m)
	if err != nil {
		return nil, err
	}
	c.view, _ = os.ReadFile(filepath.Join(dir, viewName))
	c.thumb, _ = os.ReadFile(filepath.Join(dir, thumbName))
	return c, nil
}

// put makes c the drawing id. A new one is written apart first, to come
// into the library whole.
func (l library) put(id string, c *content) error {
	dir := l.path(id)
	_, err := os.Stat(dir)
	fresh := os.IsNotExist(err)
	if fresh {
		dir = filepath.Join(l.dir, "incoming", id)
		os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	info, err := json.MarshalIndent(c.meta, "", "  ")
	if err != nil {
		return err
	}
	write := func(name string, b []byte) error {
		if b == nil {
			return nil
		}
		return writeFileAtomic(filepath.Join(dir, name), func(w io.Writer) error {
			_, err := w.Write(b)
			return err
		})
	}
	if err := errors.Join(write(logName, c.log), write(metaName, info), write(thumbName, c.thumb)); err != nil {
		return err
	}
	if !fresh {
		return nil // where the user was looking stays
	}
	if err := write(viewName, c.view); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(l.dir, libName), 0o755); err != nil {
		return err
	}
	return os.Rename(dir, l.path(id))
}

func (l library) inTrash(id string) bool {
	_, err := os.Stat(filepath.Join(l.dir, trashName, id))
	return err == nil
}

// syncEntry is what is known of a drawing. The stamps save reading what
// has not changed.
type syncEntry struct {
	Base       string `json:"base,omitempty"`
	LocalStamp string `json:"localStamp,omitempty"`
	LocalHash  string `json:"localHash,omitempty"`
	CloudStamp string `json:"cloudStamp,omitempty"`
	CloudHash  string `json:"cloudHash,omitempty"`
}

// syncer syncs the library. Its run is on a goroutine of its own, one at a
// time; what it changes here it changes on the main thread, so the app
// never opens a drawing half replaced.
type syncer struct {
	lib    library
	folder cloud.Folder
	// onMain runs f on the main thread and waits for it, or for ctx.
	onMain func(ctx context.Context, f func()) error
	// replace runs write, which replaces or removes the drawing id, with
	// the drawing not open meanwhile; false when that must wait. On the main
	// thread.
	replace func(id string, gone bool, write func() error) (bool, error)

	entries map[string]*syncEntry
	waiting bool // something is left for a later run
	changed bool // the library is not as it was
}

func (sy *syncer) loadState() error {
	sy.entries = map[string]*syncEntry{}
	b, err := os.ReadFile(filepath.Join(sy.lib.dir, syncName))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(b, &sy.entries) != nil || sy.entries == nil {
		// Without a base, what differs is kept twice; nothing is lost.
		sy.entries = map[string]*syncEntry{}
	}
	return nil
}

func (sy *syncer) saveState() error {
	b, err := json.MarshalIndent(sy.entries, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(sy.lib.dir, syncName), func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	})
}

// run syncs every drawing once. waiting says to run again before long;
// the error is the first of those met, after which the others still sync.
func (sy *syncer) run(ctx context.Context) (waiting, changed bool, err error) {
	sy.waiting, sy.changed = false, false
	if sy.entries == nil {
		if err := sy.loadState(); err != nil {
			return false, false, err
		}
	}
	files, err := sy.folder.List(ctx)
	if err != nil {
		return false, false, err
	}
	there, tombs := map[string]*cloud.File{}, map[string]*cloud.File{}
	ids := map[string]bool{}
	for i := range files {
		f := &files[i]
		if id, ok := strings.CutSuffix(f.Name, cloudExt); ok && plainID(id) {
			there[id], ids[id] = f, true
		} else if id, ok := strings.CutSuffix(f.Name, deletedExt); ok && plainID(id) {
			tombs[id] = f
		}
	}
	ents, err := os.ReadDir(filepath.Join(sy.lib.dir, libName))
	if err != nil {
		return false, false, err
	}
	for _, e := range ents {
		if e.IsDir() && plainID(e.Name()) {
			ids[e.Name()] = true
		}
	}
	for id := range sy.entries {
		ids[id] = true
	}
	order := make([]string, 0, len(ids))
	for id := range ids {
		order = append(order, id)
	}
	slices.Sort(order)
	var first error
	for _, id := range order {
		if ctx.Err() != nil {
			return sy.waiting, sy.changed, ctx.Err()
		}
		e := sy.entries[id]
		if e == nil {
			e = &syncEntry{}
		}
		before := *e
		err := sy.drawing(ctx, id, e, there[id], tombs[id])
		if errors.Is(err, cloud.ErrChanged) {
			err, sy.waiting = nil, true
		}
		if err != nil && first == nil {
			first = fmt.Errorf("%s: %w", id, err)
		}
		if *e == (syncEntry{}) {
			delete(sy.entries, id)
		} else {
			sy.entries[id] = e
		}
		if *e != before {
			if err := sy.saveState(); err != nil {
				return sy.waiting, sy.changed, err
			}
		}
	}
	return sy.waiting, sy.changed, first
}

// plainID says id is a name to use as a folder's: those in iCloud are
// not all of the app's making.
func plainID(id string) bool {
	return id != "" && id[0] != '.' && !strings.ContainsAny(id, "/\\:")
}

// drawing syncs the drawing id, f its file in iCloud and tomb what says it
// was deleted, nil for none.
func (sy *syncer) drawing(ctx context.Context, id string, e *syncEntry, f, tomb *cloud.File) error {
	stamp := sy.lib.stamp(id)
	here := stamp != ""
	var local *content
	if here && (e.LocalStamp != stamp || e.LocalHash == "") {
		c, err := sy.lib.content(id)
		if err != nil {
			return err
		}
		local = c
		e.LocalStamp, e.LocalHash = stamp, c.hash
	}

	if f == nil {
		if !here {
			*e = syncEntry{}
			return nil
		}
		return sy.missing(ctx, id, e, local, stamp, tomb)
	}
	if !f.Ready {
		sy.waiting = true
		return sy.folder.Fetch(ctx, f.Name)
	}
	if f.Conflicted {
		if err := sy.settle(ctx, id, f.Name); err != nil {
			return err
		}
	}
	if here && e.CloudStamp == f.Stamp && e.CloudHash == e.LocalHash {
		e.Base = e.LocalHash
		return nil
	}

	// What follows changes a side, so it goes by the file as it is now.
	data, err := sy.folder.Read(ctx, f.Name)
	if err != nil {
		return err
	}
	c, err := unpack(data)
	if err != nil {
		return err
	}
	e.CloudStamp, e.CloudHash = f.Stamp, c.hash
	if !here {
		if e.Base != "" && e.Base == c.hash && sy.lib.inTrash(id) {
			return sy.bury(ctx, id, f.Name, data, c.hash, tomb)
		}
		return sy.take(ctx, id, e, c, "")
	}
	if e.LocalHash == c.hash {
		e.Base = c.hash
		return nil
	}
	if local == nil {
		if local, err = sy.lib.content(id); err != nil {
			return err
		}
	}
	switch {
	case e.LocalHash == e.Base, local.logHash == c.logHash && e.Base != c.hash:
		return sy.take(ctx, id, e, c, stamp)
	case e.Base == c.hash:
		return sy.give(ctx, id, e, data)
	}
	if err := sy.keepBoth(ctx, id, c); err != nil {
		return err
	}
	return sy.give(ctx, id, e, data)
}

// missing syncs a drawing here with no file in iCloud.
func (sy *syncer) missing(ctx context.Context, id string, e *syncEntry, local *content, stamp string, tomb *cloud.File) error {
	e.CloudStamp, e.CloudHash = "", ""
	var was []byte
	if tomb != nil {
		if !tomb.Ready {
			sy.waiting = true
			return sy.folder.Fetch(ctx, tomb.Name)
		}
		var err error
		if was, err = sy.folder.Read(ctx, tomb.Name); err != nil {
			return err
		}
		if string(was) == e.LocalHash {
			return sy.change(ctx, id, stamp, true, func() error { return sy.lib.trash(id) }, func() { *e = syncEntry{} })
		}
	}
	if e.Base == "" {
		if local == nil {
			var err error
			if local, err = sy.lib.content(id); err != nil {
				return err
			}
		}
		if local.untouched {
			return nil // as the app makes one to start with
		}
	}
	if err := sy.give(ctx, id, e, nil); err != nil {
		return err
	}
	if tomb != nil {
		return sy.folder.Remove(ctx, tomb.Name, was)
	}
	return nil
}

// give writes the drawing id to iCloud, over a file holding was.
func (sy *syncer) give(ctx context.Context, id string, e *syncEntry, was []byte) error {
	stamp := sy.lib.stamp(id)
	c, err := sy.lib.content(id)
	if err != nil {
		return err
	}
	data, err := c.pack()
	if err != nil {
		return err
	}
	if err := sy.folder.Write(ctx, id+cloudExt, data, was); err != nil {
		return err
	}
	*e = syncEntry{Base: c.hash, LocalStamp: stamp, LocalHash: c.hash}
	return nil
}

// take makes c the drawing id here, if it is still as stamp says.
func (sy *syncer) take(ctx context.Context, id string, e *syncEntry, c *content, stamp string) error {
	return sy.change(ctx, id, stamp, false, func() error { return sy.lib.put(id, c) }, func() {
		e.Base, e.LocalHash, e.LocalStamp = c.hash, c.hash, sy.lib.stamp(id)
	})
}

// change runs write, which changes the drawing id here, on the main
// thread, if the drawing is still as stamp says; else it waits for a later
// run. done runs once it has.
func (sy *syncer) change(ctx context.Context, id, stamp string, gone bool, write func() error, done func()) error {
	var ok bool
	var err error
	if e := sy.onMain(ctx, func() {
		ok, err = sy.replace(id, gone, func() error {
			if sy.lib.stamp(id) != stamp {
				return cloud.ErrChanged
			}
			return write()
		})
	}); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	if !ok {
		sy.waiting = true
		return nil
	}
	sy.changed = true
	done()
	return nil
}

// bury says in iCloud that the drawing id, deleted here, is, and removes
// its file.
func (sy *syncer) bury(ctx context.Context, id, name string, data []byte, hash string, tomb *cloud.File) error {
	var was []byte
	if tomb != nil {
		if !tomb.Ready {
			sy.waiting = true
			return sy.folder.Fetch(ctx, tomb.Name)
		}
		var err error
		if was, err = sy.folder.Read(ctx, tomb.Name); err != nil {
			return err
		}
	}
	if string(was) != hash {
		if err := sy.folder.Write(ctx, id+deletedExt, []byte(hash), was); err != nil {
			return err
		}
	}
	return sy.folder.Remove(ctx, name, data)
}

// keepBoth keeps c, another version of the drawing id, as a drawing of its
// own, with an ID that every device gives it. It syncs in a later run.
func (sy *syncer) keepBoth(ctx context.Context, id string, c *content) error {
	other := id + "-" + c.hash[:8]
	if sy.lib.stamp(other) != "" || sy.lib.inTrash(other) {
		return nil
	}
	cp := *c
	sy.waiting = true
	return sy.change(ctx, other, "", false, func() error {
		cp.meta.Name = locales.ConflictName(cp.meta.Name)
		return sy.lib.put(other, &cp)
	}, func() {})
}

// settle keeps the versions of a file that iCloud could not choose
// between, but those that are the same as one of the drawings.
func (sy *syncer) settle(ctx context.Context, id, name string) error {
	vs, err := sy.folder.Conflicts(ctx, name)
	if err != nil {
		return err
	}
	data, err := sy.folder.Read(ctx, name)
	if err != nil {
		return err
	}
	now, err := unpack(data)
	if err != nil {
		return err
	}
	var done []string
	for _, v := range vs {
		c, err := unpack(v.Data)
		if err != nil {
			return err
		}
		if c.hash != now.hash {
			if err := sy.keepBoth(ctx, id, c); err != nil {
				return err
			}
		}
		done = append(done, v.ID)
	}
	return sy.folder.Resolve(ctx, name, done)
}

// syncLoop is the app's syncing while it is on.
type syncLoop struct {
	stop context.CancelFunc
	kick chan struct{}
	mu   sync.Mutex
	last time.Time // the last change, which waits for more
}

const (
	// syncIdle is how long after the last change to a drawing it is sent.
	syncIdle = 20 * time.Second
	// syncAgain is when to try what had to wait.
	syncAgain = 5 * time.Second
	// syncRetry is when to try after an error.
	syncRetry = time.Minute
)

// startSync turns syncing on; stopSync off, leaving the drawings on both
// sides as they are. On the main thread.
func (a *app) startSync() {
	if a.syncing != nil || a.newFolder == nil || a.dataDir == "" || a.uictx == nil {
		return
	}
	folder, err := a.newFolder()
	if err != nil {
		a.syncText.Set(locales.ICloudUnavailable())
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	l := &syncLoop{stop: stop, kick: make(chan struct{}, 1)}
	a.syncing = l
	a.syncText.Set(locales.ICloudSyncing())
	sy := &syncer{lib: a.lib, folder: folder, replace: a.replaceDrawing, onMain: a.onMain}
	go a.syncLoop(ctx, l, sy)
}

func (a *app) stopSync() {
	if a.syncing != nil {
		a.syncing.stop()
		a.syncing = nil
	}
	a.syncText.Set("")
}

// syncSoon syncs once the drawing has not changed for a while, syncNow at
// once.
func (a *app) syncSoon() {
	if l := a.syncing; l != nil {
		l.mu.Lock()
		first := l.last.IsZero()
		l.last = time.Now()
		l.mu.Unlock()
		if first {
			go l.wait()
		}
	}
}

func (a *app) syncNow() {
	if a.syncing != nil {
		a.syncing.poke()
	}
}

func (l *syncLoop) wait() {
	for {
		l.mu.Lock()
		d := time.Until(l.last.Add(syncIdle))
		if d <= 0 {
			l.last = time.Time{}
			l.mu.Unlock()
			l.poke()
			return
		}
		l.mu.Unlock()
		time.Sleep(d)
	}
}

func (l *syncLoop) poke() {
	select {
	case l.kick <- struct{}{}:
	default:
	}
}

func (a *app) syncLoop(ctx context.Context, l *syncLoop, sy *syncer) {
	// One turned off and on again waits for the last to have stopped.
	a.syncAlone.Lock()
	defer a.syncAlone.Unlock()
	watch := sy.folder.Watch(l.poke)
	defer watch.Close()
	open := false
	for {
		again := time.Duration(0)
		awake := sy.folder.Awake()
		var err error
		if !open {
			err = sy.folder.Open(ctx, cloudContainer)
			open = err == nil
		}
		if open {
			var waiting, changed bool
			waiting, changed, err = sy.run(ctx)
			if waiting {
				again = syncAgain
			}
			if changed {
				a.uictx.Post(a.listDrawings)
			}
		}
		awake.Close()
		if ctx.Err() != nil {
			return
		}
		at := time.Now()
		a.uictx.Post(func() {
			if a.syncing != l {
				return
			}
			switch {
			case errors.Is(err, cloud.ErrUnavailable):
				a.syncText.Set(locales.ICloudUnavailable())
			case err != nil:
				a.syncText.Set(locales.ICloudFailed())
			case again > 0:
				a.syncText.Set(locales.ICloudSyncing())
			default:
				a.syncText.Set(locales.ICloudSynced(at.Format("15:04")))
			}
		})
		if err != nil {
			again = syncRetry
		}
		var timer <-chan time.Time
		if again > 0 {
			timer = time.After(again)
		}
		select {
		case <-ctx.Done():
			return
		case <-l.kick:
			// iCloud tells of changes in bursts, this app's own among them.
			time.Sleep(time.Second)
		case <-timer:
		}
	}
}

// onMain runs f on the main thread and waits for it, or for ctx: f does
// not run after.
func (a *app) onMain(ctx context.Context, f func()) error {
	done := make(chan error, 1)
	a.uictx.Post(func() {
		err := ctx.Err()
		if err == nil {
			f()
		}
		done <- err
	})
	return <-done
}

// replaceDrawing runs write, which changes the drawing id's files, or for
// gone removes them. The one shown is closed for it and shown anew, unless
// the user is at it, which waits.
func (a *app) replaceDrawing(id string, gone bool, write func() error) (bool, error) {
	if id != a.current {
		return true, write()
	}
	if gone || a.busy() {
		return false, nil
	}
	view, angle, turn := a.view, a.angle, a.turnTo
	a.save()
	a.saver.Close()
	a.saver = nil
	err := write()
	a.loadDrawing(id)
	a.view, a.angle, a.turnTo = view, angle, turn
	a.showZoom()
	a.canvas.Repaint()
	return err == nil, err
}

// busy says the user is in the middle of something with the drawing shown.
func (a *app) busy() bool {
	return a.cur != nil || a.erasing != nil || len(a.filling) > 0 || a.fadeFrom != nil ||
		a.penDown || a.fingersDown > 0 || a.panning || a.hasSel.Peek() || a.boardMode.Peek() ||
		a.exporting.Peek() != ""
}
