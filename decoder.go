// Package pata encodes and decodes video for games. An indexed .pata file
// contains independent video groups, optional lossless alpha and optional
// stereo Paku audio. Use trusted game assets.
//
// # Choosing a decoder
//
// Use [Open] for a resident file with seeking or audio synchronization.
// For video alone, [NewPlayer] and [NewBufferedPlayer] decode in the
// background. Call [Player.Poll] from the game loop.
//
// For synchronous decoding, create one [Decoder] with [New] and call
// [Decoder.DecodeGroup] for each group returned by [Reader.Next] or
// [VideoGroups]. [NewReader] accepts a sequential stream.
//
// Frame planes belong to the decoder. Upload or copy them inside the
// callback. Close the decoder or player when playback ends.
package pata

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"runtime"
	"slices"
	"sync"
)

const (
	magic = "PATA\x01\x00"

	// MaxGroupFrames is the raw group limit. Indexed files use [DefaultGroupFrames].
	MaxGroupFrames = 31
	// HeaderSize is the size in bytes of a video group header.
	HeaderSize = 16

	maxWidth   = 1920
	maxHeight  = 1088
	maxBands   = 4
	planeGuard = 64 // maximum SIMD width in bytes on Go 1.27
)

var (
	// ErrInvalid reports invalid group data, pixel buffers or a nil frame callback.
	ErrInvalid = errors.New("pata: invalid group")
	// ErrBusy reports concurrent or recursive use of a decoder or player.
	ErrBusy = errors.New("pata: decoder already in use")
	// ErrClosed reports an attempt to decode or poll after Close.
	ErrClosed = errors.New("pata: decoder closed")
	// ErrWorkers reports a worker count outside the range 1 to 4.
	ErrWorkers = errors.New("pata: expected 1 to 4 workers")
)

// Frame is a read-only 8-bit YUV 4:2:0 picture with no row padding.
// Y has Width bytes per row and Height rows. U and V each have half as
// many rows and half the stride. A is a lossless alpha plane the size
// of Y, or nil for an opaque group.
//
// The planes are borrowed until the callback returns. Copying the Frame
// value alone keeps references to the same storage. To retain pixels,
// copy each plane or convert into your own buffer with [Frame.PremultipliedRGBA].
// [NewBufferedDecoder] extends the lifetime of the color planes only.
type Frame struct {
	Width, Height int
	Y, U, V, A    []byte
}

// Decoder decodes complete video groups synchronously and reuses picture
// storage and worker goroutines between groups. Its zero value runs on
// the calling goroutine. Do not copy a Decoder after first use.
//
// Only one call to [Decoder.DecodeGroup] or [Decoder.Close] may run at a
// time. Overlapping calls return [ErrBusy] without waiting.
type Decoder struct {
	frameStore
	minPictures int
	alpha       []byte
	bands       []reader

	mu      sync.Mutex
	closed  bool
	workers sync.WaitGroup
	work    chan bandTask
	done    chan error
}

// New creates a decoder with 1 to 4 workers including the caller.
// One worker runs on the caller alone. Call Close when finished.
func New(workers int) (*Decoder, error) {
	return newDecoder(workers, 0)
}

// NewBufferedDecoder creates a synchronous decoder with a fifth picture
// slot. Y, U and V remain valid through the next two display callbacks,
// even across group boundaries. A expires when its own callback returns.
// After any decode or callback error, close this decoder before starting
// again with a new one.
//
// For background decoding and nonblocking polling, use [NewBufferedPlayer].
func NewBufferedDecoder(workers int) (*Decoder, error) {
	return newDecoder(workers, 5)
}

// Close joins any worker goroutines and releases buffers. It is idempotent.
// A concurrent call during DecodeGroup returns ErrBusy.
func (d *Decoder) Close() error {
	if !d.mu.TryLock() {
		return ErrBusy
	}
	defer d.mu.Unlock()
	if d.work != nil {
		close(d.work)
		d.workers.Wait()
		d.work, d.done = nil, nil
	}
	d.frameStore = frameStore{}
	d.alpha = nil
	d.bands = nil
	d.closed = true
	return nil
}

// GroupSize reads the declared byte size of a raw group, including its
// header, from the first [HeaderSize] bytes. It performs the same checks
// as [GroupInfo].
func GroupSize(header []byte) (int, error) {
	size, _, err := GroupInfo(header)
	return size, err
}

// GroupInfo returns the declared byte size and frame count of a raw
// video group. It checks the signature, version and byte size bounds.
// It does not require the payload or validate the dimensions or frame
// count. Pass the complete group to [Decoder.DecodeGroup] for those checks.
func GroupInfo(header []byte) (size, frames int, err error) {
	if len(header) < HeaderSize || string(header[:6]) != magic {
		return 0, 0, ErrInvalid
	}
	size = int(binary.LittleEndian.Uint32(header[12:]))
	// Each alpha span needs at most a literal opcode plus 32 bytes.
	const maxAlphaBytes = maxWidth * maxHeight / alphaSpan * (1 + alphaSpan) * MaxGroupFrames
	limit := 128<<20 + int(header[6]>>7)*maxAlphaBytes
	if !within(size, HeaderSize+selectorBytes+12, limit) {
		return 0, 0, ErrInvalid
	}
	return size, int(header[7]), nil
}

// DecodeGroup decodes exactly one raw video group. Keep data immutable
// until the call returns. For a complete file, obtain each group with
// [VideoGroups] or [Reader.Next].
//
// DecodeGroup calls emit on the calling goroutine in display order.
// The index starts at zero in each group. See [Frame] for plane lifetimes.
// Returning an error from emit stops decoding and returns that error.
// Panics from emit propagate to the caller.
//
// Check the return value even after the last frame. End-of-stream checks
// can still return [ErrInvalid]. A decoder created with [New] can be
// reused after an error. A [NewBufferedDecoder] must be closed instead.
func (d *Decoder) DecodeGroup(data []byte, emit func(int, Frame) error) (err error) {
	if !d.mu.TryLock() {
		return ErrBusy
	}
	defer func() {
		// Drop borrowed input on every exit, including callback errors.
		for i := range d.bands {
			d.bands[i].data = nil
		}
		d.mu.Unlock()
	}()
	if d.closed {
		return ErrClosed
	}
	defer catchInvalid(&err)
	require(emit != nil)
	q, h, count, alpha := d.open(data)
	var jobs [MaxGroupFrames]scheduled
	d.plan(q, count, &jobs)
	// The first callback needs only the key. To present frame 1 we may
	// first need references 4 and 2. Advance the coding frontier by one
	// job per callback after that initial burst, stopping at the tail.
	coded, limit := 0, 1
	for i, p := range d.slots[d.n : d.n+count] {
		for coded < limit {
			d.decode(jobs[coded].job)
			coded++
		}
		limit = min(count, i+4)
		v := p.visible(h)
		if len(d.alpha) != 0 {
			alpha = readAlpha(alpha, d.alpha)
			v.A = d.alpha[:len(d.alpha):len(d.alpha)]
		}
		if err = emit(i, v); err != nil {
			return err
		}
	}
	require(len(alpha) == 0)
	for i := range d.bands {
		r := &d.bands[i]
		require(len(r.data) == 0)
		require(r.coded == ansBase)
		require(r.literal == ansBase)
	}
	// The first count entries have been consumed. Carry the remaining
	// slots forward in reuse order so buffered frames expire on time.
	copy(d.slots[:d.n], d.slots[count:])
	return nil
}

type picture struct {
	planes        [3][]byte
	width, height int // height is padded to a multiple of 16
}

func (p *picture) visible(h int) Frame {
	y := p.width * h
	return Frame{p.width, h, p.planes[0][:y:y], p.planes[1][: y/4 : y/4], p.planes[2][: y/4 : y/4], nil}
}

// A job reconstructs one picture. A nil past marks the key picture.
// A non-nil future allows bidirectional prediction. step is the base
// quantization step and scale adjusts motion for an uneven final interval.
type job struct {
	dst, past, future *picture
	step, scale       int
}

// Four logical roles share one reference schedule. Buffered playback
// needs a fifth backing picture for frames still held by the game.
type frameStore struct {
	frames [5]picture
	// Start with the free pool. Append slots in display order as they become
	// reusable. Only the first n entries carry over to the next group.
	slots [5 + MaxGroupFrames]*picture
	n     int
}

type bandTask struct {
	job
	r          *reader
	first, end int
}

func newDecoder(workers, minPictures int) (*Decoder, error) {
	if !within(workers, 1, maxBands) {
		return nil, ErrWorkers
	}
	d := &Decoder{minPictures: minPictures}
	if workers > 1 {
		d.work = make(chan bandTask, maxBands-1)
		d.done = make(chan error, maxBands-1)
		for range workers - 1 {
			d.workers.Go(func() {
				for task := range d.work {
					d.done <- task.decode()
				}
			})
		}
	}
	return d, nil
}

// The entropy reader can reject a stream several calls deep. Only this
// private signal is converted to a decoding error. Callback panics pass through.
type invalidStream struct{}

func require(ok bool) {
	if !ok {
		panic(invalidStream{})
	}
}

func catchInvalid(err *error) {
	switch x := recover().(type) {
	case nil:
	case invalidStream:
		*err = ErrInvalid
	default:
		panic(x)
	}
}

func within(v, low, high int) bool { return low <= v && v <= high }

func validDimension(size, limit, multiple int) bool {
	return within(size, multiple, limit) && size%multiple == 0
}

// packedValue reads a low-bit-first field with one byte of trailing padding.
func packedValue(data []byte, index, width int) byte {
	bit := index * width
	pair := binary.LittleEndian.Uint16(data[bit/8:])
	return byte(pair>>(bit%8)) & (1<<width - 1)
}

func paddedHeight(h int) int   { return (h + 15) &^ 15 }
func bandCount(padded int) int { return min(maxBands, padded/16) }

// Split whole tile rows evenly across independent bands.
func (p *picture) bandRows(lane, n int) (int, int) {
	rows := p.height / 16
	return 16 * (rows * lane / n), 16 * (rows * (lane + 1) / n)
}

// open splits the group into independently decodable horizontal bands.
// Each reader keeps its state across pictures. The optional alpha stream
// follows the bands and is consumed separately in display order.
func (d *Decoder) open(data []byte) (q, h, count int, alpha []byte) {
	size, count, err := GroupInfo(data)
	require(err == nil)
	require(size == len(data))

	w, h := int(binary.LittleEndian.Uint16(data[8:])), int(binary.LittleEndian.Uint16(data[10:]))
	hasAlpha := data[6]&alphaFlag != 0
	q = int(data[6] &^ alphaFlag)

	require(validDimension(w, maxWidth, 16))
	require(validDimension(h, maxHeight, 2))
	require(within(q, 1, 63))
	require(within(count, 1, MaxGroupFrames))

	padded := paddedHeight(h)
	n := bandCount(padded)
	var selectors book
	data = selectors.load(data[HeaderSize:])
	d.bands = slices.Grow(d.bands[:0], n)[:n]
	for i := range d.bands {
		require(len(data) >= 4)
		size := int(binary.LittleEndian.Uint32(data))
		data = data[4:]
		require(within(size, 8, len(data)))
		d.bands[i].book = selectors
		d.bands[i].start(data[:size])
		data = data[size:]
	}
	require(hasAlpha == (len(data) > 0))
	// Opaque groups can alternate with transparent groups in one clip.
	// Keep one mask at this resolution, and never copy it across groups.
	nAlpha := w * h * flag(hasAlpha)
	if !within(cap(d.alpha), nAlpha, w*h) {
		d.alpha = make([]byte, nAlpha)
	} else {
		d.alpha = d.alpha[:nAlpha]
		clear(d.alpha)
	}
	d.resize(w, padded, max(d.minPictures, min(4, count)))
	return q, h, count, data
}

// Each of the first four scheduled frames needs a distinct picture.
// Keep the pool for short tails and replay, but release it on resize.
func (s *frameStore) resize(w, padded, n int) {
	if last := &s.frames[n-1]; last.width == w && last.height == padded {
		return
	}

	// No pixels survive between groups. Allocate exactly the required
	// storage and leave a full SIMD load at the end of each plane.
	*s = frameStore{n: n}
	area := w * padded
	y, c := area+planeGuard, area/4+planeGuard
	size := y + 2*c
	b := make([]byte, n*size)
	for i := range n {
		planes := [3][]byte{b[:y:y], b[y : y+c : y+c], b[y+c : size : size]}
		s.frames[i] = picture{planes, w, padded}
		s.slots[i] = &s.frames[i]
		b = b[size:]
	}
}

// The encoder also uses the display indices of the two references.
type scheduled struct {
	job
	index, a, b int
}

// Take pictures in coding order, return them in display order. For example,
// 0,4,2,1,3 takes four slots and reuses 0 for 3. A fifth slot keeps the
// last two presented pictures alive during buffered playback.
func (s *frameStore) plan(q, count int, jobs *[MaxGroupFrames]scheduled) {
	display := s.slots[s.n:]
	take := func(coded, show int) *picture {
		dst := s.slots[coded]
		display[show] = dst
		return dst
	}
	jobs[0] = scheduled{job{dst: take(0, 0), step: (7*q + 5) / 10}, 0, -1, -1}
	fine := (11*q + 5) / 10
	for a := 0; a < count-1; a += 4 {
		b := min(count-1, a+4)
		m := (a + b) / 2
		jobs[a+1] = scheduled{job{dst: take(a+1, b), past: display[a], step: (8*q + 5) / 10}, b, a, -1}
		if m > a {
			jobs[a+2] = scheduled{job{take(a+2, m), display[a], display[b], q, (b - m) / (m - a)}, m, a, b}
		}
		if m > a+1 {
			jobs[a+3] = scheduled{job{take(a+3, a+1), display[a], display[m], fine, 1}, a + 1, a, m}
		}
		if b > m+1 {
			jobs[b] = scheduled{job{take(b, b-1), display[m], display[b], fine, 1}, b - 1, m, b}
		}
	}
}

// decode finishes all bands before a picture can become a reference.
func (d *Decoder) decode(j job) {
	n := len(d.bands)
	task := func(i int) bandTask {
		first, end := j.dst.bandRows(i, n)
		return bandTask{j, &d.bands[i], first, end}
	}
	if d.work == nil {
		for i := range n {
			require(task(i).decode() == nil)
			// On one Go processor, let a waiting game tick run between bands.
			if runtime.GOMAXPROCS(0) == 1 {
				runtime.Gosched()
			}
		}
		return
	}
	for i := 1; i < n; i++ {
		d.work <- task(i)
	}
	err := task(0).decode()
	// Each remaining band is either still queued or owned by a worker.
	// Help with queued work and join every writer, even after a bad band.
	for range n - 1 {
		select {
		case b := <-d.work:
			err = cmp.Or(err, b.decode())
		case result := <-d.done:
			err = cmp.Or(err, result)
		}
	}
	require(err == nil)
}

// Each band starts with a neutral key or a copy of the past picture.
var neutralRow = bytes.Repeat([]byte{128}, 16*maxWidth)

type tile struct {
	*job
	x, y int
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

func abs(x int) int  { return max(x, -x) }
func band(x int) int { return scanBand[min(x, len(scanBand)-1)] }

// Prediction starts with a neutral key frame or a copy of the past frame.
// The rolling row of tile information is local to this horizontal band.
func (b bandTask) decode() (err error) {
	defer catchInvalid(&err)
	// Overwrite each top neighbor after use. Entries to the left
	// belong to this row, and the rest still describe the previous row.
	var above [maxWidth / 16]tileInfo
	cols := b.dst.width / 16
	for y := b.first; y < b.end; y += 16 {
		// Work one tile row at a time to keep freshly predicted pixels hot.
		for c, plane := range b.dst.planes {
			shift := 2 * flag(c != 0)
			start, end := y*b.dst.width>>shift, (y+16)*b.dst.width>>shift
			rows := plane[start:end]
			if b.past == nil {
				copy(rows, neutralRow)
			} else {
				copy(rows, b.past.planes[c][start:end])
			}
		}
		var edge tileInfo
		left := &edge
		for col := range cols {
			var cur tileInfo
			top := &above[col]
			t := tile{&b.job, 16 * col, y}
			diag := left.mv
			if y != b.first {
				diag = above[min(col+1, cols-1)].mv
			}
			if t.past == nil || t.predict(b.r, &cur, left, top, diag) {
				t.residual(b.r, &cur, left, top)
			}
			*top = cur
			left = top
		}
	}
	return nil
}
