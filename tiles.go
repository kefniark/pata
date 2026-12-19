package pata

import (
	"encoding/binary"
	"simd"
)

type motion struct{ x, y int }

// A tile retains only the statistics needed by its neighbors.
type tileInfo struct {
	mv          motion
	mode, coded int
	blocks      [6]blockInfo
}

// A block has at most 64 nonzero coefficients. The key-frame DC is
// range-checked before storing it for prediction by the next block.
type blockInfo struct {
	dc    int16
	count uint8
}

func medianAxis(x, y, z int) int { return min(max(z, min(x, y)), max(x, y)) }

func axisModel(x, y, z, ch, bi int) int {
	cls := band(abs(x-y) + abs(z-y))
	return 200 + 16*(cls+7*ch+14*bi)
}

func (r *reader) axis(x, y, z, ch, bi int) int {
	return int(int8(medianAxis(x, y, z) + r.delta(axisModel(x, y, z, ch, bi))))
}

func motionContext(left, top *tileInfo, bi int) int {
	return bi*16 + flag(left.coded != 0)*8 + flag(top.coded != 0)*4 +
		flag(left.mv != (motion{}))*2 + flag(top.mv != (motion{}))
}

// One motion vector predicts the entire tile, including chroma. The context
// offsets in this file index the fixed probability table in tables.go.
// A skipped tile already contains the past pixels. Otherwise render the
// prediction and report whether the caller must also decode a residual.
func (t tile) predict(r *reader, cur, left, top *tileInfo, diag motion) bool {
	bi := flag(t.future != nil)
	h := motionContext(left, top, bi)
	active := 0
	if r.bit(h) == 0 {
		active = r.bit(32 + h)
		f := left.mode + 3*top.mode + 9*active
		if bi != 0 && r.bit(64+f) != 0 {
			cur.mode = 1 + r.bit(84+f)
		}
		if r.bit(104+h+32*active) != 0 {
			cur.mv.x = r.axis(left.mv.x, top.mv.x, diag.x, 0, bi)
			cur.mv.y = r.axis(left.mv.y, top.mv.y, diag.y, 1, bi)
		}
		for c := range t.dst.planes {
			t.render(c, cur.mv, cur.mode)
		}
	}
	return active != 0
}

// Read zero runs and signed nonzero levels in zigzag order. A key frame
// starts at index one because its DC coefficient was predicted separately.
func (r *reader) coefficients(b *block, q, key, chroma, density int) (last int, count uint8) {
	j, prev, kind := key, 0, (key*2+chroma)*7
	dense := min(3, density)
	for {
		ctx := (kind+band(j))*4 + dense
		// Bits 2 and 1 signal a gap and a magnitude above one. Bit 0
		// ends the block after this coefficient.
		token, sign := r.symbol(ctx)
		gap, level := 0, 0
		if token&4 != 0 {
			gap = r.nonzero(gapModel(ctx))
		}
		j += gap
		require(j < 64)
		if token&2 != 0 {
			f := levelContext(kind, j, gap, prev)
			level = r.nonzero(levelModel(f))
		}

		// Scale only the coefficients that were present in the stream.
		idx := zigzag[j]
		value := (level + 1) * (1 - 2*sign)
		b[idx/8][idx%8] = float32(q * value)
		count++
		if token&1 != 0 {
			return j, count
		}
		j++
		require(j < 64)
		prev = level
		dense = scanDensity(int(count), j)
	}
}

func gapModel(ctx int) int   { return 1300 + ctx*16 }
func levelModel(ctx int) int { return 3200 + ctx*16 }

func levelContext(kind, scan, gap, prev int) int {
	return (kind+band(scan))*4 + flag(gap == 0)*(1+min(2, prev))
}

// min(3, 5*count/(next+1)) without a division in the decoder.
func scanDensity(count, next int) int {
	n, d := count*5, next+1
	return flag(n >= d) + flag(n >= 2*d) + flag(n >= 3*d)
}

func dcModel(a, b blockInfo, chroma int) (int, int) {
	left, top := int(a.dc), int(b.dc)
	pred := (left + top + 1) >> 1
	ctx := band(abs(left-top)) + 7*chroma
	return pred, 700 + 16*ctx
}

func (r *reader) keyDC(left, top blockInfo, chroma int) int16 {
	pred, id := dcModel(left, top, chroma)
	dc := pred + r.delta(id)
	require(int(int16(dc)) == dc)
	return int16(dc)
}

// Four luma quadrants, then U and V. Left and top identify the adjacent
// 8x8 blocks. A nonzero offset places that neighbor inside the same tile.
type blockSpec struct{ plane, dx, dy, left, top int }

var layout = [6]blockSpec{
	{0, 0, 0, 1, 2}, {0, 8, 0, 0, 3}, {0, 0, 8, 3, 0}, {0, 8, 8, 2, 1},
	{1, 0, 0, 4, 4}, {2, 0, 0, 5, 5},
}

func (z blockSpec) neighbors(left, top, cur *tileInfo) (blockInfo, blockInfo) {
	// The second column/row reads a block already coded within cur.
	left = [2]*tileInfo{left, cur}[z.dx/8]
	top = [2]*tileInfo{top, cur}[z.dy/8]
	return left.blocks[z.left], top.blocks[z.top]
}

// Prediction, quantization and reconstruction use the same coordinates.
func (z blockSpec) position(t tile) (stride, offset, step int) {
	c := flag(z.plane != 0)
	stride = t.dst.width >> c
	offset = ((t.y+z.dy)>>c)*stride + ((t.x + z.dx) >> c)
	step = [2]int{t.step, (6*t.step + 2) / 5}[c]
	return
}

func blockContext(key, k, ln, tn, coded int) int {
	return 1000 + ((key*6+k)*4+flag(ln != 0)+2*flag(tn != 0))*4 + min(3, coded)
}

func (t tile) residual(r *reader, cur, left, top *tileInfo) {
	key := flag(t.past == nil)
	for k, z := range layout {
		l, u := z.neighbors(left, top, cur)
		ln, tn := int(l.count), int(u.count)
		info := &cur.blocks[k]
		c := flag(z.plane != 0)
		w, pos, q := z.position(t)
		var b block
		if key != 0 {
			info.dc = r.keyDC(l, u, c)
			b[0][0] = float32(q * int(info.dc))
		}
		ctx := blockContext(key, k, ln, tn, cur.coded)
		last := 0
		if r.bit(ctx) != 0 {
			cur.coded++
			last, info.count = r.coefficients(&b, q, key, c, band(ln+tn))
		} else if info.dc == 0 {
			continue
		}
		add8(t.dst.planes[z.plane][pos:], w, &b, last == 0)
	}
}

func (t tile) ref(p *picture, c int, m motion) reference {
	shift := flag(c != 0)
	w := p.width >> shift
	// Chroma motion rounds odd values away from zero.
	m.x = (m.x + shift*flag(m.x > 0)) >> shift
	m.y = (m.y + shift*flag(m.y > 0)) >> shift
	x := min(max(0, 2*(t.x>>shift)+m.x), 2*((p.width-16)>>shift))
	y := min(max(0, 2*(t.y>>shift)+m.y), 2*((p.height-16)>>shift))
	return reference{p.planes[c][(y/2)*w+x/2:], x & 1, (y & 1) * w}
}

func (t tile) render(c int, m motion, mode int) {
	shift := flag(c != 0)
	w := t.dst.width >> shift
	pos := (t.y>>shift)*w + (t.x >> shift)
	// Mode 0 uses the past, 1 averages both references, 2 uses the future.
	var a, b reference
	if mode != 0 {
		b = t.ref(t.future, c, motion{-m.x * t.scale, -m.y * t.scale})
	}
	if mode == 2 {
		a = b
	} else {
		a = t.ref(t.past, c, m)
	}
	predictPixels(t.dst.planes[c][pos:], w, 16>>shift, a, b, mode == 1)
}

// Eight coefficients per row, padded for a full SIMD load.
type block [8][16]float32

// Half-pel offsets select two horizontal and two vertical taps.
type reference struct {
	pixels []byte
	dx, dy int
}

var weights = [8]float32{
	.353553390593, .4903926402, .461939766, .415734806,
	0, .2777851165, .191341716, .097545161,
}

// The bitstream depends on the order of the float32 operations.
// Each lane transforms one column.
func inverse8(src, dst *block) {
	weight := func(k int) simd.Float32s { return simd.BroadcastFloat32s(weights[k]) }
	c0, c2, c6 := weight(0), weight(2), weight(6)
	r, s, t, u := weight(1), weight(3), weight(5), weight(7)
	for i := 0; i < 8; i += (simd.Float32s{}).Len() {
		load := func(row int) simd.Float32s { return simd.LoadFloat32s(src[row][i:]) }
		x0, x1, x2, x3 := load(0), load(1), load(2), load(3)
		x4, x5, x6, x7 := load(4), load(5), load(6), load(7)

		a := x1.Mul(r).Add(x3.Mul(s)).Add(x5.Mul(t).Add(x7.Mul(u)))
		b := x1.Mul(s).Sub(x3.Mul(u)).Sub(x5.Mul(r).Add(x7.Mul(t)))
		d := x1.Mul(t).Sub(x3.Mul(r)).Add(x5.Mul(u).Add(x7.Mul(s)))
		e := x1.Mul(u).Sub(x3.Mul(t)).Add(x5.Mul(s).Sub(x7.Mul(r)))
		z, y := x0.Add(x4).Mul(c0), x0.Sub(x4).Mul(c0)
		j := x2.Mul(c2).Add(x6.Mul(c6))
		k := x2.Mul(c6).Sub(x6.Mul(c2))

		store := func(row int, v simd.Float32s) { v.Store(dst[row][i:]) }
		store(0, z.Add(j).Add(a))
		store(1, y.Add(k).Add(b))
		store(2, y.Sub(k).Add(d))
		store(3, z.Sub(j).Add(e))
		store(4, z.Sub(j).Sub(e))
		store(5, y.Sub(k).Sub(d))
		store(6, y.Add(k).Sub(b))
		store(7, z.Add(j).Sub(a))
	}
}

// add8 adds a block to its prediction. DC alone produces a uniform
// correction. For AC, transpose between the two 1-D inverse transforms
// so both passes can use the same column kernel.
func add8(dst []byte, w int, b *block, dc bool) {
	if dc {
		// One correction applies to the entire block. Keep the signed
		// 16-bit addition and clip each corrected pixel to a byte.
		bias := simd.BroadcastInt16s(int16((int(b[0][0]) + 4) >> 3))
		mask := simd.BroadcastUint16s(255)
		add := func(v simd.Uint16s) simd.Uint16s {
			return v.BitsToInt16().Add(bias).Max(simd.Int16s{}).Min(simd.BroadcastInt16s(255)).ToBits()
		}
		// Two 8-byte rows fit in the narrowest vector. Separate the
		// low and high bytes of each pair before adding the correction.
		var rows [planeGuard]byte
		for i := 0; i < 8*w; i += 2 * w {
			first, second := dst[i:i+8], dst[i+w:i+w+8]
			copy(rows[:8], first)
			copy(rows[8:16], second)
			v := simd.LoadUint8s(rows[:]).ReshapeToUint16s()
			lo, hi := add(v.And(mask)), add(v.ShiftAllRight(8))
			lo.Or(hi.ShiftAllLeft(8)).ReshapeToUint8s().Store(rows[:])
			copy(first, rows[:8])
			copy(second, rows[8:16])
		}
		return
	}
	var tmp block
	inverse8(b, &tmp)
	// Transpose between the two column passes.
	for i := range 8 {
		b[i][0], b[i][1], b[i][2], b[i][3] = tmp[0][i], tmp[1][i], tmp[2][i], tmp[3][i]
		b[i][4], b[i][5], b[i][6], b[i][7] = tmp[4][i], tmp[5][i], tmp[6][i], tmp[7][i]
	}
	inverse8(b, &tmp)

	// Each SIMD lane covers one row. Gather four pixels per row to
	// match the transposed output of the second inverse transform.
	for x := 0; x < 8; x += 4 {
		var rows [16]uint32 // eight rows plus padding for a 512-bit load
		for y := range 8 {
			rows[y] = binary.LittleEndian.Uint32(dst[y*w+x:])
		}
		for y := 0; y < 8; y += (simd.Float32s{}).Len() {
			p := simd.LoadUint32s(rows[y:])
			r0 := addColumn(p, tmp[x][y:])
			r1 := addColumn(p.ShiftAllRight(8), tmp[x+1][y:])
			r2 := addColumn(p.ShiftAllRight(16), tmp[x+2][y:])
			r3 := addColumn(p.ShiftAllRight(24), tmp[x+3][y:])
			out := r0.Or(r1.ShiftAllLeft(8)).Or(r2.ShiftAllLeft(16)).Or(r3.ShiftAllLeft(24))
			out.Store(rows[y:])
		}
		for y := range 8 {
			binary.LittleEndian.PutUint32(dst[y*w+x:], rows[y])
		}
	}
}

// addColumn takes the low byte of each row and adds its residual.
// At 2^23 the float32 spacing is one. Adding this offset after clipping
// rounds to nearest with ties to even, leaving the pixel in the low byte.
func addColumn(p simd.Uint32s, residual []float32) simd.Uint32s {
	mask := simd.BroadcastUint32s(255)
	v := p.And(mask).BitsToInt32().ConvertToFloat32()
	v = v.Add(simd.LoadFloat32s(residual)).Max(simd.Float32s{}).Min(simd.BroadcastFloat32s(255))
	return v.Add(simd.BroadcastFloat32s(1 << 23)).ToBits().And(mask)
}

// All motion rows are 8 or 16 bytes, so they fit in one vector on every target.
func sampleRow(r reference, i int) simd.Uint8s {
	p, dx, dy := r.pixels[i:], r.dx, r.dy
	a := simd.LoadUint8s(p)
	if dx|dy == 0 {
		return a
	}
	b := simd.LoadUint8s(p[dx:])
	c := simd.LoadUint8s(p[dy:])
	d := simd.LoadUint8s(p[dy+dx:])
	return a.Average(b).Average(c.Average(d))
}

func predictPixels(dst []byte, w, n int, a, b reference, blend bool) {
	// Store the full vector locally. Only the 8 or 16 visible bytes may
	// reach the output, including on machines with wider vectors.
	var row [planeGuard]byte
	for i := 0; i < w*n; i += w {
		v := sampleRow(a, i)
		if blend {
			v = v.Average(sampleRow(b, i))
		}
		v.Store(row[:])
		if n == 16 {
			copy(dst[i:i+16], row[:16])
		} else {
			copy(dst[i:i+8], row[:8])
		}
	}
}
