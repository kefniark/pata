package pata

import (
	"encoding/binary"
	"io"
	"math"
	"runtime"
	"sync"
)

const groupQuantizer = 26

func validDimensions(w, h int) bool {
	return validDimension(w, maxWidth, 16) && validDimension(h, maxHeight, 2)
}

// DefaultGroupFrames bounds input buffering for Encode.
const DefaultGroupFrames = 30

// Encode reads packed YUV420 until EOF and writes independent groups.
// It buffers at most DefaultGroupFrames input frames. A truncated frame
// returns io.ErrUnexpectedEOF. Earlier complete groups may already be written.
func Encode(dst io.Writer, src io.Reader, width, height int) error {
	if !validDimensions(width, height) {
		return ErrInvalid
	}
	frameSize := width * height * 3 / 2
	buf := make([]byte, frameSize*DefaultGroupFrames)
	var scratch groupScratch
	for {
		n, err := io.ReadFull(src, buf)
		if err == io.EOF {
			return nil
		}
		if err != nil && (err != io.ErrUnexpectedEOF || n == 0) {
			return err
		}
		if n%frameSize != 0 {
			return io.ErrUnexpectedEOF
		}
		group, e := scratch.encode(buf[:n], width, height)
		if e != nil {
			return e
		}
		if e := writePacket(dst, group); e != nil {
			return e
		}
		if err == io.ErrUnexpectedEOF {
			return nil
		}
	}
}

func writePacket(dst io.Writer, packet []byte) error {
	n, err := dst.Write(packet)
	if err == nil && n != len(packet) {
		return io.ErrShortWrite
	}
	return err
}

// EncodeGroup encodes 1 to MaxGroupFrames consecutive frames in display
// order. Each frame is packed Y, U, V. Width must be a multiple of 16 up
// to 1920. Height must be even and at most 1088. Use Encode for streams.
func EncodeGroup(pixels []byte, width, height int) ([]byte, error) {
	var scratch groupScratch
	return scratch.encode(pixels, width, height)
}

// Only reuse storage within one fixed-size stream. Start every group
// with fresh pictures, motion history and probability estimates.
type groupScratch struct {
	bands  []events
	writer writer
}

func (scratch *groupScratch) encode(pixels []byte, width, height int) ([]byte, error) {
	if !validDimensions(width, height) {
		return nil, ErrInvalid
	}
	frameSize := width * height * 3 / 2
	count := len(pixels) / frameSize
	if len(pixels)%frameSize != 0 || !within(count, 1, MaxGroupFrames) {
		return nil, ErrInvalid
	}
	const q = groupQuantizer
	var e encoder
	e.output = scratch.bands
	e.init(pixels, width, height, count)
	var jobs [MaxGroupFrames]scheduled
	e.plan(q, count, &jobs)
	for _, s := range jobs[:count] {
		e.frame(s)
	}
	out := append([]byte(magic), q, byte(count))
	out = binary.LittleEndian.AppendUint16(out, uint16(width))
	out = binary.LittleEndian.AppendUint16(out, uint16(height))
	out = binary.LittleEndian.AppendUint32(out, 0)
	scratch.bands = e.output
	w := &scratch.writer
	out = w.compactHeader(out, e.output)
	for _, p := range e.output {
		out = w.pack(out, p)
	}
	binary.LittleEndian.PutUint32(out[12:], uint32(len(out)))
	return out, nil
}

func (e *encoder) init(pixels []byte, width, height, count int) {
	h := paddedHeight(height)
	e.resize(width, h, min(4, count))
	e.pixelsIn = pixels
	e.height = height
	if e.output == nil {
		e.output = make([]events, bandCount(h))
	} else {
		for i := range e.output {
			e.output[i] = e.output[i][:0]
		}
	}
	e.source = picture{width: width, height: h}
	for c := range e.source.planes {
		size := width * h >> (2 * flag(c != 0))
		// The source guard allows a full SIMD load at the last tile.
		e.source.planes[c] = make([]byte, size, size+planeGuard)
	}
}

// Load one picture in coding order. Replicate the last visible row for
// the bottom tiles, keeping the visible dimensions in the group header.
func (e *encoder) loadSource(s scheduled) {
	w := e.source.width
	input := e.pixelsIn[s.index*w*e.height*3/2:]
	for c, p := range e.source.planes {
		shift := flag(c != 0)
		n, stride := w*e.height>>(2*shift), w>>shift
		copy(p, input[:n])
		input = input[n:]
		for i := n; i < len(p); i += stride {
			copy(p[i:i+stride], p[n-stride:n])
		}
		if s.past == nil {
			for i := range s.dst.planes[c] {
				s.dst.planes[c][i] = 128
			}
		}
	}
}

type encodingRow struct {
	tiles  [maxWidth / 16]tileInfo
	stream events
	done   chan struct{}
}

// Each tile needs the left, top and top-right neighbors. After column
// one, each completed tile releases one tile of the next row. The last
// two tiles share the same top-right neighbor, so the last needs no wait.
func (e *encoder) encodeRow(s scheduled, y, first, end int, top, row *encodingRow) {
	var left tileInfo
	cols := s.dst.width / 16
	for col := range cols {
		if top.done != nil && col+1 < cols {
			<-top.done
		}
		t := tile{&s.job, col * 16, y}
		diag := left.mv
		if y != first {
			diag = top.tiles[min(col+1, cols-1)].mv
		}
		left = e.encodeTile(t, &row.stream, &left, &top.tiles[col], diag)
		row.tiles[col] = left
		if row.done != nil && y+16 < end && col > 0 {
			row.done <- struct{}{}
		}
	}
}

type encoder struct {
	frameStore
	pixelsIn []byte
	height   int
	source   picture

	output []events
	// Seed each search from the most recent forward anchor at this location.
	vectors                []motion
	inputQ, pastQ, futureQ reducedLuma

	rows   []encodingRow
	hist   histogram
	prices prices
}

func (e *encoder) frame(s scheduled) {
	w := e.source.width
	e.loadSource(s)

	if s.past != nil {
		e.inputQ.reduce(e.source.planes[0], w, e.source.height)
		e.pastQ.reduce(s.past.planes[0], w, e.source.height)
		if s.future != nil {
			e.futureQ.reduce(s.future.planes[0], w, e.source.height)
		}
	}
	if e.vectors == nil {
		e.vectors = make([]motion, w/16*(e.source.height/16))
	}
	for lane := range e.output {
		e.prices.update(&e.hist, s.past == nil)
		start := len(e.output[lane])
		e.writeBand(s, lane)
		e.hist.observe(e.output[lane][start:])
	}
}

// A band's prices depend on earlier bands. Inside a band each worker
// takes every nth row and follows the worker above it by one tile.
func (e *encoder) writeBand(s scheduled, lane int) {
	first, end := s.dst.bandRows(lane, len(e.output))
	count := (end - first) / 16
	workers := min(4, runtime.GOMAXPROCS(0), count)
	if workers == 1 || s.dst.width < 256 {
		// Reuse the previous row in place when serial.
		row := encodingRow{stream: e.output[lane]}
		for y := first; y < end; y += 16 {
			e.encodeRow(s, y, first, end, &row, &row)
		}
		e.output[lane] = row.stream
		return
	}
	if e.rows == nil {
		// Reserve row zero as a permanently empty top edge.
		height := (s.dst.height/16 + len(e.output) - 1) / len(e.output)
		e.rows = make([]encodingRow, height+1)
		for i := 1; i < height; i++ {
			e.rows[i].done = make(chan struct{}, s.dst.width/16-1)
		}
	}
	work := func(i int) {
		for ; i <= count; i += workers {
			row := &e.rows[i]
			row.stream = row.stream[:0]
			e.encodeRow(s, first+16*(i-1), first, end, &e.rows[i-1], row)
		}
	}
	var wg sync.WaitGroup
	for i := 2; i <= workers; i++ {
		wg.Go(func() { work(i) })
	}
	work(1)
	wg.Wait()
	// Join in scan order before updating the probability estimates.
	for i := 1; i <= count; i++ {
		e.output[lane] = append(e.output[lane], e.rows[i].stream...)
	}
}

// One prediction for the entire tile, including chroma. Keep the chosen
// levels so the final render needs neither a second search nor a forward DCT.
type candidate struct {
	mv     motion
	mode   int
	blocks [6]levels
	last   [6]int
	active int
}

func (e *encoder) encodeTile(t tile, p *events, left, top *tileInfo, diag motion) tileInfo {
	key := flag(t.past == nil)
	bi := flag(t.future != nil)
	var win candidate
	best := float32(math.MaxFloat32)
	pred := motion{medianAxis(left.mv.x, top.mv.x, diag.x), medianAxis(left.mv.y, top.mv.y, diag.y)}
	h, f := motionContext(left, top, bi), left.mode+3*top.mode
	ax := (axisModel(left.mv.x, top.mv.x, diag.x, 0, bi) - 200) / 16
	ay := (axisModel(left.mv.y, top.mv.y, diag.y, 1, bi) - 200) / 16
	// Express all plane costs in squared sample units per estimated bit.
	penalty := float32(.117) * float32(t.step*t.step)
	trial := func(m motion, mode int) {
		var cost, uncoded float32
		r := candidate{mv: m, mode: mode}
		coded := 0
		var local tileInfo
		for k, z := range layout {
			stride, off, q := z.position(t)
			if key == 0 && z.dx == 0 && z.dy == 0 {
				t.render(z.plane, m, mode)
			}
			l, u := z.neighbors(left, top, &local)
			ln, tn := int(l.count), int(u.count)
			bits := e.prices.flags[blockContext(key, k, ln, tn, coded)]
			kind := (key*2 + flag(z.plane != 0)) * 7
			src, dst := e.source.planes[z.plane][off:], t.dst.planes[z.plane][off:]
			last, loss, energy := e.prices.fit8(src, dst, stride, q, key, kind, band(ln+tn), penalty/float32(q*q), bits[1]-bits[0], &r.blocks[k])
			if last >= key {
				coded++
				for _, v := range r.blocks[k][key : last+1] {
					local.blocks[k].count += uint8(flag(v != 0))
				}
			}
			uncoded += energy
			cost += loss + bits[0]*penalty
			if cost >= best && uncoded >= best {
				return
			}
			r.last[k] = last
			if last >= 0 {
				r.active = 1
			}
		}
		// The no-residual path pays for motion alone and omits all six flags.
		if key == 0 {
			uncoded += penalty * e.prices.prediction(h, f, bi, 0, mode, m, pred, ax, ay)
			cost += penalty * e.prices.prediction(h, f, bi, 1, mode, m, pred, ax, ay)
			if coded == 0 || uncoded <= cost {
				cost = uncoded
				r.active = 0
				r.last = [6]int{-1, -1, -1, -1, -1, -1}
			}
		}
		if cost < best {
			best, win = cost, r
		}
	}
	if key != 0 {
		trial(motion{}, 0)
	} else {
		i := t.y/16*(t.dst.width/16) + t.x/16
		seed := e.vectors[i]
		// The midpoint and leaf usually span half and a quarter of the
		// anchor interval. For a short tail this is only a search hint.
		if bi != 0 {
			div := 2
			if t.step > groupQuantizer {
				div = 4
			}
			seed = motion{seed.x / div, seed.y / div}
		}
		m, mode, candidates := t.search(e.source.planes[0], left.mv, top.mv, diag, pred, seed)
		// Compare the search winner with the two cheapest vectors to signal.
		for k, v := range [...]motion{m, {}, pred} {
			if k > 0 && v == m || k == 2 && v == (motion{}) {
				continue
			}
			for j := range 1 + 2*bi {
				direction := (mode + j) % 3
				trial(v, direction)
			}
		}
		// Each direction can have its own best motion, even on the same tile.
		if bi != 0 && best > 40*penalty {
			for direction, v := range candidates {
				if v != m && v != pred && v != (motion{}) {
					trial(v, direction)
				}
			}
		}
		// Test the wide match first. If the tile still costs enough, refine
		// each reduced-image match independently, including the future one.
		limit := float32(40+40*bi) * penalty
		if best > limit {
			tryMatch := func(v motion, direction int) {
				if v != m && v != pred && v != (motion{}) && (v != win.mv || direction != win.mode) {
					trial(v, direction)
				}
			}
			tryMatch(t.wideSearch(e.source.planes[0], pred, motion{}, 112-48*bi))
			if best > limit {
				tryMatch(e.hierarchical(t, pred, false))
				if bi != 0 {
					tryMatch(e.hierarchical(t, pred, true))
				}
			}
		}
		// Rank the neighboring vectors with the luma Hadamard cost.
		// Re-evaluate only the two best with full motion and residual costs.
		if best > 40*penalty {
			center, direction := win.mv, win.mode
			var shortlist [2]motion
			scores := [2]int{math.MaxInt, math.MaxInt}
			w := t.dst.width
			src := e.source.planes[0][t.y*w+t.x:]
			for _, delta := range [...]motion{{-1, 0}, {1, 0}, {0, 1}, {0, -1}, {-1, 1}, {1, 1}, {-1, -1}, {1, -1}} {
				v := motion{center.x + delta.x, center.y + delta.y}
				// A refined neighbor can itself become a predictor. Keep
				// the result representable as a signed eight-bit motion.
				if v != pred && v != (motion{}) && v != m && abs(v.x) <= 127 && abs(v.y) <= 127 {
					a := t.ref(t.past, 0, v)
					var b reference
					if bi != 0 {
						b = t.ref(t.future, 0, motion{-v.x * t.scale, -v.y * t.scale})
					}
					score := satd16(src, w, a, b, direction) + t.step*(1+vectorOrder(v, pred))
					if score < scores[1] {
						k := 1
						if score < scores[0] {
							scores[1], shortlist[1] = scores[0], shortlist[0]
							k = 0
						}
						scores[k], shortlist[k] = score, v
					}
				}
			}
			for i, v := range shortlist {
				if scores[i] != math.MaxInt {
					trial(v, direction)
				}
			}
		}
		if bi == 0 {
			e.vectors[i] = win.mv
		}
		for c := range 3 {
			t.render(c, win.mv, win.mode)
		}
	}
	cur := tileInfo{mv: win.mv, mode: win.mode}
	if key == 0 {
		p.prediction(&cur, left, top, diag, bi, win.active)
	}
	if key != 0 || win.active != 0 {
		p.residual(t, &cur, left, top, &win.blocks, win.last)
	}
	for k, z := range layout {
		if win.last[k] < 0 {
			continue
		}
		stride, off, q := z.position(t)
		reconstruct8(t.dst.planes[z.plane][off:], stride, q, &win.blocks[k], win.last[k])
	}
	return cur
}
