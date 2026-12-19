package pata

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"
	"slices"
)

// Coefficient events are held until a group has selected its 112 tables.
type event struct {
	id                 uint16
	val                uint16
	ctx, f, gap, flags byte
}

const coeff = 65535

// A symbol has an interval within a power-of-two total.
// A zero frequency denotes bits coded by the uniform state.
type operation struct {
	freq, base uint16
	shift      uint8
}

type row struct{ freq, start [8]byte }
type writer struct {
	ops  []operation
	prob [len(initial)]uint16
	rows [len(book{})]row
}

// The joint symbol stores nonzero run, level above one and end of block.
func (e event) code() int { return 4*flag(e.gap != 0) + 2*flag(e.val != 0) + int(e.flags&1) }
func (w *writer) bit(id, v int) {
	p := int(w.prob[id])
	w.prob[id] = uint16(p + ((1-v)*total-p)/32)
	if v == 0 {
		w.ops = append(w.ops, operation{uint16(p), 0, probabilityBits})
	} else {
		w.ops = append(w.ops, operation{uint16(total - p), uint16(p), probabilityBits})
	}
}

func (w *writer) raw(n, v int) { w.ops = append(w.ops, operation{0, uint16(v), uint8(n)}) }
func (w *writer) mag(id, v, skip int) {
	x := v + 1
	k := bits.Len(uint(x)) - 1
	for i := skip; i < k; i++ {
		w.bit(id+min(i, 8), 1)
	}
	w.bit(id+min(k, 8), 0)
	if k == 0 {
		return
	}
	w.bit(id+9+min(3, k), x>>(k-1)&1)
	if k > 1 {
		w.raw(k-1, x&((1<<(k-1))-1))
	}
}

func (w *writer) emit(e event) {
	id, v := int(e.id), int(e.val)
	if id != coeff {
		if e.flags&4 != 0 {
			w.mag(id, v, 0)
			if v != 0 {
				w.bit(id+13, int(e.flags&1))
			}
		} else {
			w.bit(id, v)
		}
		return
	}
	ctx, f, g := int(e.ctx), int(e.f), int(e.gap)
	gid, lid := gapModel(ctx), levelModel(f)
	sign := int(e.flags >> 1 & 1)

	r := &w.rows[ctx]
	s := e.code()
	require(r.freq[s] > 0)
	w.ops = append(w.ops, operation{uint16(r.freq[s]), uint16(r.start[s]) | uint16(sign)<<7, 8})
	if g != 0 {
		w.mag(gid, g, 1)
	}
	if v != 0 {
		w.mag(lid, v, 1)
	}
}

func (w *writer) pack(dst []byte, r events) []byte {
	w.prob = initial
	// Every event emits at least one operation.
	w.ops = slices.Grow(w.ops[:0], len(r))
	for _, e := range r {
		w.emit(e)
	}
	start := len(dst)
	dst = append(dst, make([]byte, 12)...)
	a, b := uint32(ansBase), uint32(ansBase)
	words := len(dst)
	for i := len(w.ops) - 1; i >= 0; i-- {
		o := w.ops[i]
		if o.freq == 0 {
			if b >= 1<<(32-o.shift) {
				dst = binary.LittleEndian.AppendUint16(dst, uint16(b))
				b >>= 16
			}
			b = b<<o.shift | uint32(o.base)
		} else {
			f := uint32(o.freq)
			if uint64(a) >= uint64(f)<<(32-o.shift) {
				dst = binary.LittleEndian.AppendUint16(dst, uint16(a))
				a >>= 16
			}
			a = (a/f)<<o.shift + a%f + uint32(o.base)
		}
	}
	reverse(dst[words:])
	binary.LittleEndian.PutUint32(dst[start:], uint32(len(dst)-start-4))
	binary.LittleEndian.PutUint32(dst[start+4:], a)
	binary.LittleEndian.PutUint32(dst[start+8:], b)
	return dst
}

func reverse(dst []byte) {
	for i, j := 0, len(dst)-2; i < j; i, j = i+2, j-2 {
		dst[i], dst[j] = dst[j], dst[i]
		dst[i+1], dst[j+1] = dst[j+1], dst[i+1]
	}
}

type events []event

func (p *events) bit(id, v int) { *p = append(*p, event{id: uint16(id), val: uint16(v)}) }

func (p *events) delta(id, v int) {
	// Retain the magnitude as one event until rANS interval generation.
	*p = append(*p, event{id: uint16(id), val: uint16(abs(v)), flags: byte(4 + flag(v < 0))})
}

func (p *events) axis(x, y, z, ch, bi, v int) {
	pred := medianAxis(x, y, z)
	p.delta(axisModel(x, y, z, ch, bi), int(int8(v-pred)))
}

func (p *events) prediction(cur, l, u *tileInfo, diag motion, bi, active int) {
	h := motionContext(l, u, bi)
	skip := active == 0 && cur.mode == 0 && cur.mv == (motion{})
	p.bit(h, flag(skip))
	if !skip {
		p.bit(32+h, active)
		f := l.mode + 3*u.mode + 9*active
		if bi != 0 {
			p.bit(64+f, flag(cur.mode != 0))
			if cur.mode != 0 {
				p.bit(84+f, cur.mode-1)
			}
		}
		p.bit(104+h+32*active, flag(cur.mv != (motion{})))
		if cur.mv != (motion{}) {
			p.axis(l.mv.x, u.mv.x, diag.x, 0, bi, cur.mv.x)
			p.axis(l.mv.y, u.mv.y, diag.y, 1, bi, cur.mv.y)
		}
	}
}

type levels [64]int16 // zigzag order

func (p *events) residual(t tile, cur, l, u *tileInfo, blocks *[6]levels, last [6]int) {
	key := flag(t.past == nil)
	for k, z := range layout {
		a, b := z.neighbors(l, u, cur)
		ln, tn := int(a.count), int(b.count)
		info := &cur.blocks[k]
		c := flag(z.plane != 0)
		if key != 0 {
			pred, id := dcModel(a, b, c)
			info.dc = blocks[k][0]
			p.delta(id, int(info.dc)-pred)
		}
		p.bit(blockContext(key, k, ln, tn, cur.coded), flag(last[k] >= key))
		if last[k] < key {
			continue
		}
		cur.coded++
		j, prev, dense := key, 0, min(3, band(ln+tn))
		kind := (key*2 + c) * 7
		for i := key; i <= last[k]; i++ {
			v := int(blocks[k][i])
			if v == 0 {
				continue
			}
			ctx := (kind+band(j))*4 + dense
			gap := i - j
			f := levelContext(kind, i, gap, prev)
			prev = abs(v) - 1
			*p = append(*p, event{coeff, uint16(prev), byte(ctx), byte(f), byte(gap), byte(flag(i == last[k]) + 2*flag(v < 0))})
			info.count++
			j = i + 1
			dense = scanDensity(int(info.count), j)
		}
	}
}

// Restrict the encoder to tables with one-bit run and magnitude prefixes.
// All 32 candidates use the same tails. The histogram of the eight joint
// symbols is sufficient to price a table without simulating the tails.
func (w *writer) compactHeader(dst []byte, bands []events) []byte {
	var counts [len(book{})][8]int
	for _, band := range bands {
		for _, ev := range band {
			if ev.id == coeff {
				counts[ev.ctx][ev.code()]++
			}
		}
	}
	var packed [selectorBytes + 1]byte
	for ctx, h := range counts {
		best := math.Inf(1)
		selector := 0
		for id, costs := range prefixCosts {
			total := 0.
			for j, n := range h {
				if n != 0 {
					total += float64(n) * costs[j]
				}
			}
			if total < best {
				best, selector = total, id
			}
		}
		bit := 5 * ctx
		value := uint16(selector) << (bit % 8)
		packed[bit/8] |= byte(value)
		packed[bit/8+1] |= byte(value >> 8)
		w.rows[ctx] = intervals[selector]
	}
	return append(dst, packed[:selectorBytes]...)
}

// Invert each decoder table once. All slots of a token have the same
// frequency and start. A missing token keeps its zero frequency.
var intervals = func() (rows [32]row) {
	for table := range rows {
		for slot := range 128 {
			freq, offset, token := lookup(table, slot)
			rows[table].freq[token] = freq
			rows[table].start[token] = byte(slot) - offset
		}
	}
	return rows
}()

var prefixCosts = func() (costs [len(intervals)][8]float64) {
	for i := range costs {
		row := intervals[i].freq
		for j := range costs[i] {
			costs[i][j] = 7 - math.Log2(float64(row[j]))
		}
	}
	return
}()

// Encode the mask in display order independently of the color prediction
// graph. Only the encoder needs to compare two planes.
func appendAlpha(dst, cur, prev []byte) []byte {
	run := -1
	for len(cur) > 0 {
		p := cur[:alphaSpan]
		same := bytes.Equal(p, prev[:alphaSpan])
		var mask uint32
		var diffs [alphaSpan]byte
		var used byte
		binaryMask := true
		runs := 1
		if !same {
			last := p[0]
			for i, v := range p {
				if v != last {
					runs++
				}
				if v == 255 {
					mask |= 1 << i
				} else if v != 0 {
					binaryMask = false
				}
				d := int8(v - last)
				diffs[i] = byte((d << 1) ^ (d >> 7))
				used |= diffs[i]
				last = v
			}
		}
		switch {
		case same || runs == 1:
			op := byte(alphaFill)
			if same {
				op = alphaSkip
			}
			if run >= 0 && dst[run] == op && (same || dst[run+3] == p[0]) {
				count := dst[run+1:]
				binary.LittleEndian.PutUint16(count, binary.LittleEndian.Uint16(count)+1)
			} else {
				run = len(dst)
				dst = append(dst, op, 1, 0)
				if !same {
					dst = append(dst, p[0])
				}
			}
		case binaryMask:
			run = -1
			dst = binary.LittleEndian.AppendUint32(append(dst, alphaMask), mask)
		case 2*runs < min(1+alphaSpan, 2+4*bits.Len8(used)):
			// Pack runs within a span to avoid a literal block for a soft edge.
			run = -1
			start := 0
			for i := 1; i <= alphaSpan; i++ {
				if i == alphaSpan || p[i] != p[start] {
					dst = append(dst, alphaShort+byte(i-start-1), p[start])
					start = i
				}
			}
		case used >= 128:
			run = -1
			dst = append(dst, alphaRaw)
			dst = append(dst, p...)
		default:
			run = -1
			k := uint8(bits.Len8(used))
			dst = append(dst, alphaRaw+k, p[0])
			var acc uint16
			var have uint8
			for _, v := range diffs {
				acc |= uint16(v) << have
				have += k
				if have >= 8 {
					dst = append(dst, byte(acc))
					acc >>= 8
					have -= 8
				}
			}
		}
		cur, prev = cur[alphaSpan:], prev[alphaSpan:]
	}
	return dst
}
