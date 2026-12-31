package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// The drawing is saved as a log: a header, then records appended as the
// drawing changes, so a stroke drawn writes that stroke and nothing else.
// At start the log is read and written anew with only the strokes not
// erased (compact), on the saver's goroutine.
//
//	file    = "HPL1" record*
//	record  = kind:byte length:uvarint payload
//	stroke  ('S') brush:byte size:f32 color:3×f32 flow:f32 n:uvarint
//	              n × (dx:varint dy:varint pressure:byte)
//	erase   ('D') index:uvarint    the stroke at index is erased
//	restore ('U') index:uvarint    ... brought back
//	boards  ('A') n:uvarint n × (x y w h: 4×f32)   the pages from now on
//	layers  ('L') n:uvarint n × (id:uvarint flags:byte)  the layers from
//	              now on, bottom to top; flags 1: hidden. After them,
//	              if any is not opaque, n × opacity:byte, of 100
//
// A stroke's record may go on past its samples: layer:uvarint, the ID of
// its layer (else 0), and after it opacity:byte, of 100 (else opaque), and
// after that, for a piece of a stroke erased in part (cut.go), from:f32
// to:f32 place:uvarint: the part of the curve it is, and one more than the
// index of the stroke in whose place it draws (0: its own). Its brush 3 is a
// fill, its samples the corners.
// Versions before ignore what follows the samples and records of kinds
// they do not know.
//
// Positions are in 1/256 world units, each a delta from the one before
// (the first from 0), pressure in 1/255; indexes count the strokes from
// the log's start. A record cut short, as by a crash while writing, ends
// the log.
//
// The view is kept in a file of its own, written over as it changes.

const (
	logMagic   = "HPL1"
	logName    = "drawing.hpl"
	viewName   = "view"
	oldGobName = "drawing.gob"
	posQuantum = 256
)

func appendStrokeRecord(b []byte, s *Stroke) []byte {
	var p []byte
	p = append(p, byte(s.Brush))
	p = binary.LittleEndian.AppendUint32(p, math.Float32bits(s.Size))
	for _, c := range s.Color {
		p = binary.LittleEndian.AppendUint32(p, math.Float32bits(c))
	}
	p = binary.LittleEndian.AppendUint32(p, math.Float32bits(s.Flow))
	p = binary.AppendUvarint(p, uint64(len(s.Pts)))
	var qx, qy int64
	for _, pt := range s.Pts {
		x := int64(math.Round(float64(pt.X) * posQuantum))
		y := int64(math.Round(float64(pt.Y) * posQuantum))
		p = binary.AppendVarint(p, x-qx)
		p = binary.AppendVarint(p, y-qy)
		qx, qy = x, y
		p = append(p, byte(math.Round(float64(min(max(pt.Pressure, 0), 1))*255)))
	}
	cut := !s.Cut.whole()
	if s.Layer != 0 || s.Fade != 0 || cut {
		p = binary.AppendUvarint(p, uint64(s.Layer))
	}
	if s.Fade != 0 || cut {
		p = append(p, byte(percentOf(s.Fade)))
	}
	if cut {
		p = binary.LittleEndian.AppendUint32(p, math.Float32bits(s.Cut.From))
		p = binary.LittleEndian.AppendUint32(p, math.Float32bits(s.Cut.To))
		p = binary.AppendUvarint(p, uint64(s.place))
	}
	b = append(b, 'S')
	b = binary.AppendUvarint(b, uint64(len(p)))
	return append(b, p...)
}

func appendDeletedRecord(b []byte, idx int, del bool) []byte {
	kind := byte('U')
	if del {
		kind = 'D'
	}
	var p [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(p[:], uint64(idx))
	b = append(b, kind)
	b = binary.AppendUvarint(b, uint64(n))
	return append(b, p[:n]...)
}

func appendBoardsRecord(b []byte, boards []Board) []byte {
	p := binary.AppendUvarint(nil, uint64(len(boards)))
	for _, bd := range boards {
		for _, v := range [4]float32{bd.X, bd.Y, bd.W, bd.H} {
			p = binary.LittleEndian.AppendUint32(p, math.Float32bits(v))
		}
	}
	b = append(b, 'A')
	b = binary.AppendUvarint(b, uint64(len(p)))
	return append(b, p...)
}

func appendLayersRecord(b []byte, ls []Layer) []byte {
	p := binary.AppendUvarint(nil, uint64(len(ls)))
	for _, l := range ls {
		p = binary.AppendUvarint(p, uint64(l.ID))
		var flags byte
		if l.Hidden {
			flags |= 1
		}
		p = append(p, flags)
	}
	if slices.ContainsFunc(ls, func(l Layer) bool { return l.Fade != 0 }) {
		for _, l := range ls {
			p = append(p, byte(percentOf(l.Fade)))
		}
	}
	b = append(b, 'L')
	b = binary.AppendUvarint(b, uint64(len(p)))
	return append(b, p...)
}

func decodeLayers(p []byte) ([]Layer, error) {
	bad := errors.New("bad layers record")
	n, k := binary.Uvarint(p)
	if k <= 0 || n > uint64(len(p)) {
		return nil, bad
	}
	p = p[k:]
	ls := make([]Layer, 0, n)
	for range n {
		id, k := binary.Uvarint(p)
		if k <= 0 || k >= len(p) {
			return nil, bad
		}
		ls = append(ls, Layer{ID: int(id), Hidden: p[k]&1 != 0})
		p = p[k+1:]
	}
	if len(ls) == 0 {
		return nil, nil
	}
	if len(p) >= len(ls) {
		for i := range ls {
			ls[i].Fade = fadeOf(float64(p[i]))
		}
	}
	return ls, nil
}

func decodeBoards(p []byte) ([]Board, error) {
	n, k := binary.Uvarint(p)
	if k <= 0 || uint64(len(p)-k) != n*16 {
		return nil, errors.New("bad boards record")
	}
	p = p[k:]
	boards := make([]Board, n)
	f32 := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(p[o:])) }
	for i := range boards {
		boards[i] = Board{f32(16 * i), f32(16*i + 4), f32(16*i + 8), f32(16*i + 12)}
	}
	return boards, nil
}

func decodeStroke(p []byte) (*Stroke, error) {
	bad := errors.New("bad stroke record")
	if len(p) < 21 {
		return nil, bad
	}
	f32 := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(p[o:])) }
	s := &Stroke{Brush: Brush(p[0]), Size: f32(1), Color: [3]float32{f32(5), f32(9), f32(13)}, Flow: f32(17)}
	p = p[21:]
	n, k := binary.Uvarint(p)
	if k <= 0 || n > uint64(len(p)) {
		return nil, bad
	}
	p = p[k:]
	s.Pts = make([]Point, 0, n)
	var qx, qy int64
	for range n {
		dx, k1 := binary.Varint(p)
		if k1 <= 0 {
			return nil, bad
		}
		dy, k2 := binary.Varint(p[k1:])
		if k2 <= 0 || k1+k2 >= len(p) {
			return nil, bad
		}
		qx, qy = qx+dx, qy+dy
		pr := p[k1+k2]
		p = p[k1+k2+1:]
		s.Pts = append(s.Pts, Point{float32(qx) / posQuantum, float32(qy) / posQuantum, float32(pr) / 255})
	}
	if len(p) > 0 {
		if l, k := binary.Uvarint(p); k > 0 {
			s.Layer = int(l)
			if len(p) > k {
				s.Fade = fadeOf(float64(p[k]))
				p = p[k+1:]
				if c := (Cut{}); len(p) > 8 {
					c.From, c.To = f32(0), f32(4)
					if c.validFor(len(s.Pts)) {
						s.Cut = c
					}
					if at, k := binary.Uvarint(p[8:]); k > 0 {
						s.place = int(at)
					}
				}
			}
		}
	}
	return s, nil
}

// readLog reads a log: the strokes in it, erased or not, the pages last
// set, and whether it erased any or set the pages more than once (which
// compacting would leave out).
func readLog(data []byte) (strokes []*Stroke, boards []Board, layers []Layer, stale bool, err error) {
	if !bytes.HasPrefix(data, []byte(logMagic)) {
		return nil, nil, nil, false, errors.New("not a drawing log")
	}
	nboards, nlayers := 0, 0
	p := data[len(logMagic):]
	for len(p) > 0 {
		kind := p[0]
		n, k := binary.Uvarint(p[1:])
		if k <= 0 || uint64(len(p)-1-k) < n {
			break // cut short
		}
		rec := p[1+k : 1+k+int(n)]
		p = p[1+k+int(n):]
		switch kind {
		case 'S':
			s, err := decodeStroke(rec)
			if err != nil {
				return strokes, boards, layers, stale, err
			}
			if s.place > len(strokes) || s.place < 0 {
				s.place = 0
			}
			strokes = append(strokes, s)
		case 'D', 'U':
			i, k := binary.Uvarint(rec)
			if k <= 0 || i >= uint64(len(strokes)) {
				return strokes, boards, layers, stale, errors.New("bad erase record")
			}
			strokes[i].deleted = kind == 'D'
			stale = true
		case 'A':
			b, err := decodeBoards(rec)
			if err != nil {
				return strokes, boards, layers, stale, err
			}
			boards = b
			nboards++
			stale = stale || nboards > 1
		case 'L':
			l, err := decodeLayers(rec)
			if err != nil {
				return strokes, boards, layers, stale, err
			}
			layers = l
			nlayers++
			stale = stale || nlayers > 1
		}
	}
	return strokes, boards, layers, stale, nil
}

// load reads the drawing in dir: its log, or else the gob file of earlier
// versions. compact says the log should be written anew with doc's
// strokes, as it holds erased strokes or is not a log yet.
func load(dir string) (doc *Document, view [3]float32, compact bool) {
	doc = &Document{}
	if b, err := os.ReadFile(filepath.Join(dir, viewName)); err == nil && len(b) == 12 {
		for i := range view {
			view[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		}
	}
	var strokes []*Stroke
	if data, err := os.ReadFile(filepath.Join(dir, logName)); err == nil {
		strokes, doc.Boards, doc.Layers, compact, _ = readLog(data)
	} else if old, v, ok := loadGob(filepath.Join(dir, oldGobName)); ok {
		strokes, compact = old, true
		if view[2] == 0 {
			view = v
		}
	}
	var kept []placed
	for i, s := range strokes {
		if !s.deleted {
			kept = append(kept, placeOf(s, i))
		}
	}
	// The pieces of strokes erased in part go where those were, and the log
	// is written so.
	inPlace(kept)
	for _, k := range kept {
		s := k.st
		if s.place > 0 {
			s.place, compact = 0, true
		}
		s.unbuilt = true
		s.roughBounds()
		s.idx = len(doc.Strokes)
		doc.Strokes = append(doc.Strokes, s)
	}
	return doc, view, compact
}

// saver writes the drawing's changes on a goroutine of its own.
type saver struct {
	dir    string
	mu     sync.Mutex
	recs   []byte      // records to append
	full   []*Stroke   // to write the log anew with, first
	boards []Board     // ... and its pages
	layers []Layer     // ... and layers
	view   *[3]float32 // to write
	f      *os.File    // the log, open to append
	wake   chan struct{}
	// wmu is held while writing; closed once Close wrote the last.
	wmu    sync.Mutex
	closed bool
}

func newSaver(dir string) *saver {
	sv := &saver{dir: dir, wake: make(chan struct{}, 1)}
	go sv.loop()
	return sv
}

// Append appends log records.
func (sv *saver) Append(recs []byte, view [3]float32) {
	if sv == nil || (len(recs) == 0 && sv.viewSame(view)) {
		return
	}
	sv.mu.Lock()
	sv.recs = append(sv.recs, recs...)
	sv.view = &view
	sv.mu.Unlock()
	sv.kick()
}

func (sv *saver) viewSame(v [3]float32) bool {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.view != nil && *sv.view == v
}

// Compact writes the log anew with strokes and boards, before the records
// appended after.
func (sv *saver) Compact(strokes []*Stroke, boards []Board, layers []Layer) {
	sv.mu.Lock()
	sv.full, sv.boards, sv.layers = strokes, boards, layers
	sv.recs = nil
	sv.mu.Unlock()
	sv.kick()
}

func (sv *saver) kick() {
	select {
	case sv.wake <- struct{}{}:
	default:
	}
}

func (sv *saver) loop() {
	for range sv.wake {
		// Gather bursts of changes.
		time.Sleep(300 * time.Millisecond)
		sv.flush()
	}
}

// Close writes what is waiting and closes the log: another drawing opens.
func (sv *saver) Close() {
	if sv == nil {
		return
	}
	sv.flush()
	sv.wmu.Lock()
	defer sv.wmu.Unlock()
	if sv.f != nil {
		sv.f.Close()
		sv.f = nil
	}
	sv.closed = true
}

// flush writes what is waiting.
func (sv *saver) flush() {
	sv.wmu.Lock()
	defer sv.wmu.Unlock()
	if sv.closed {
		return
	}
	sv.mu.Lock()
	recs, full, boards, layers, view := sv.recs, sv.full, sv.boards, sv.layers, sv.view
	sv.recs, sv.full = nil, nil
	sv.mu.Unlock()
	if err := os.MkdirAll(sv.dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(sv.dir, logName)
	if full != nil {
		if sv.f != nil {
			sv.f.Close()
			sv.f = nil
		}
		if err := writeLog(path, full, boards, layers); err == nil {
			// The gob file of earlier versions is kept, out of the way.
			old := filepath.Join(sv.dir, oldGobName)
			if _, err := os.Stat(old); err == nil {
				os.Rename(old, old+".bak")
			}
		}
	}
	if len(recs) > 0 {
		if sv.f == nil {
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
			if err != nil {
				return
			}
			if st, err := f.Stat(); err == nil && st.Size() == 0 {
				f.Write([]byte(logMagic))
			}
			sv.f = f
		}
		sv.f.Write(recs)
	}
	if view != nil {
		var b []byte
		for _, v := range view {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		writeFileAtomic(filepath.Join(sv.dir, viewName), func(w io.Writer) error {
			_, err := w.Write(b)
			return err
		})
	}
}

// writeLog writes a log of strokes and boards, in place of the one at path.
func writeLog(path string, strokes []*Stroke, boards []Board, layers []Layer) error {
	return writeFileAtomic(path, func(w io.Writer) error { return encodeLog(w, strokes, boards, layers) })
}

func encodeLog(w io.Writer, strokes []*Stroke, boards []Board, layers []Layer) error {
	bw := bufio.NewWriterSize(w, 1<<20)
	bw.WriteString(logMagic)
	var rec []byte
	for _, s := range strokes {
		rec = appendStrokeRecord(rec[:0], s)
		bw.Write(rec)
	}
	if len(boards) > 0 {
		bw.Write(appendBoardsRecord(nil, boards))
	}
	if len(layers) > 0 {
		bw.Write(appendLayersRecord(nil, layers))
	}
	return bw.Flush()
}

// writeFileAtomic writes a file beside path and renames it over path, so
// path holds the old file or the new one, never part of one.
func writeFileAtomic(path string, write func(io.Writer) error) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// The gob file of earlier versions.

type savedStroke struct {
	Brush Brush
	Size  float32
	Color [3]float32
	Flow  float32
	Pts   []Point
}

type savedDoc struct {
	Version int
	Strokes []savedStroke
	View    [3]float32
}

func loadGob(path string) ([]*Stroke, [3]float32, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, [3]float32{}, false
	}
	var sd savedDoc
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&sd); err != nil {
		return nil, [3]float32{}, false
	}
	var out []*Stroke
	for _, ss := range sd.Strokes {
		out = append(out, &Stroke{Brush: ss.Brush, Size: ss.Size, Color: ss.Color, Flow: ss.Flow, Pts: ss.Pts})
	}
	return out, sd.View, true
}
