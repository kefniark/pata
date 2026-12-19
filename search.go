package pata

import (
	"math"
	"math/bits"
	"simd"
)

// Sum of the binary lengths of the two vector deltas.
func vectorOrder(m, pred motion) int {
	return bits.Len(uint(abs(m.x-pred.x))) + bits.Len(uint(abs(m.y-pred.y)))
}

// Search sparse luma rows first, then rescore the finalists at full density.
func (t tile) search(src []byte, left, top, diag, pred, seed motion) (motion, int, [3]motion) {
	w := t.dst.width
	src = src[t.y*w+t.x:]
	best, mode := math.MaxInt, 0
	var pick motion
	var candidates [3]motion
	scores := [3]int{math.MaxInt, math.MaxInt, math.MaxInt}

	test := func(m motion, step int) {
		if abs(m.x) > 120 || abs(m.y) > 120 {
			return
		}
		a := t.ref(t.past, 0, m)
		var b reference
		bi := t.future != nil
		if bi {
			b = t.ref(t.future, 0, motion{-m.x * t.scale, -m.y * t.scale})
		}
		sad := predictionCost(src, w, step, a, b, bi)
		cost := 0
		if m != (motion{}) {
			// Vectors are coded as signed deltas from the median.
			cost = t.step * (1 + vectorOrder(m, pred))
		}
		for i := range 1 + 2*flag(bi) {
			loss := sad[i]*step + cost + flag(i == 2)*(t.step/2)
			if loss < scores[i] {
				scores[i], candidates[i] = loss, m
			}
			if loss < best {
				best, pick, mode = loss, m, i
			}
		}
	}
	test(motion{}, 4)
	if best > 3*t.step {
		for _, m := range []motion{left, top, diag, pred, seed} {
			if m != (motion{}) {
				test(m, 4)
			}
		}
		for n := 64; n >= 2 && best > 4*t.step; n /= 2 {
			c := pick
			for _, v := range [...]motion{{n, 0}, {-n, 0}, {0, n}, {0, -n}, {n, n}, {-n, n}, {-n, -n}, {n, -n}} {
				test(motion{c.x + v.x, c.y + v.y}, 4)
			}
		}
	}
	c := pick
	coarse := candidates
	scores = [3]int{math.MaxInt, math.MaxInt, math.MaxInt}
	best = math.MaxInt
	test(c, 1)
	if c != (motion{}) {
		test(motion{}, 1)
	}
	if pred != c && pred != (motion{}) {
		test(pred, 1)
	}
	if seed != c && seed != pred && seed != (motion{}) {
		test(seed, 1)
	}
	// Preserve alternative prediction directions from the sparse pass.
	if t.future != nil {
		for i, v := range coarse {
			if v == c || v == pred || v == seed || v == (motion{}) || i > 0 && v == coarse[0] || i == 2 && v == coarse[1] {
				continue
			}
			test(v, 1)
		}
	}
	if best > 4*t.step {
		c = pick
		for _, v := range [...]motion{{2, 0}, {-2, 0}, {0, 2}, {0, -2}, {2, 2}, {-2, 2}, {-2, -2}, {2, -2}} {
			test(motion{c.x + v.x, c.y + v.y}, 1)
		}
		c = pick
		for _, v := range [...]motion{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			test(motion{c.x + v.x, c.y + v.y}, 1)
		}
	}
	return pick, mode, candidates
}

// Sum adjacent absolute differences in 16-bit lanes. Only the first
// 16 pixels of each row belong to this tile.
func rowDiff(a, b simd.Uint8s) simd.Uint16s {
	diff := a.Max(b).Sub(a.Min(b)).ReshapeToUint16s()
	return diff.And(simd.BroadcastUint16s(255)).Add(diff.ShiftAllRight(8))
}

func predictionCost(src []byte, w, step int, a, b reference, bi bool) (sad [3]int) {
	src = src[:cap(src)]
	var past, blend, future simd.Uint16s
	for i := (step / 2) * w; i < 16*w; i += step * w {
		s := simd.LoadUint8s(src[i:])
		p := sampleRow(a, i)
		past = past.Add(rowDiff(s, p))
		if bi {
			f := sampleRow(b, i)
			blend = blend.Add(rowDiff(s, p.Average(f)))
			future = future.Add(rowDiff(s, f))
		}
	}
	sad[0] = sumTile(past)
	if bi {
		sad[1] = sumTile(blend)
		sad[2] = sumTile(future)
	}
	return
}

// Only the first eight pairs are inside the tile. The largest possible
// sum is 16*16*255, which still fits in uint16.
func sumTile(x simd.Uint16s) int {
	var v [32]uint16
	x.Store(v[:])
	return int(v[0] + v[1] + v[2] + v[3] + v[4] + v[5] + v[6] + v[7])
}

// One unsigned 4×4 luma mean per grid point. A 16×16 tile thus
// contributes 16 samples to the first search.
const grid = 4

func (e *encoder) hierarchical(t tile, pred motion, reverse bool) (motion, int) {
	const radius = 60 / grid
	var seed motion
	if reverse {
		b := match(e.futureQ, e.inputQ, t, radius, motion{-pred.x, -pred.y})
		// Motion is transmitted in the past reference's coordinate system.
		seed = motion{-b.x / t.scale, -b.y / t.scale}
	} else {
		seed = match(e.pastQ, e.inputQ, t, radius, pred)
	}
	return t.wideSearch(e.source.planes[0], pred, seed, 0)
}

// Each sample represents the average of a 4x4 luma block. The trailing
// guard permits a vector load at the last candidate in a row.
type reducedLuma []uint16

func (p *reducedLuma) reduce(src []byte, w, h int) {
	if *p == nil {
		*p = make(reducedLuma, w*h/(grid*grid)+32)
	}
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			i := y*w + x
			sum := 8
			for j := i; j < i+4*w; j += w {
				row := src[j : j+4]
				sum += int(row[0]) + int(row[1]) + int(row[2]) + int(row[3])
			}
			(*p)[(y/4)*(w/4)+x/4] = uint16(sum / 16)
		}
	}
}

// Compare multiple horizontal offsets per SIMD operation. Narrow the
// last batch to positions whose full 16x16 reference fits.
func match(p, src reducedLuma, t tile, r int, pred motion) motion {
	w, h := t.dst.width/grid, t.dst.height/grid
	x, y := t.x/grid, t.y/grid
	var block [16]simd.Uint16s
	for j := range 4 {
		for i := range 4 {
			block[4*j+i] = simd.BroadcastUint16s(src[(y+j)*w+x+i])
		}
	}
	var costs [32]uint16
	var best motion
	score := math.MaxInt
	for dy := max(-y, -r); dy <= min(r, h-y-16/grid); dy++ {
		stop := min(r, w-x-16/grid)
		for dx := max(-x, -r); dx <= stop; dx += (simd.Uint16s{}).Len() {
			var sum simd.Uint16s
			for j := range 4 {
				off := (y+dy+j)*w + x + dx
				for i := range 4 {
					a, b := block[4*j+i], simd.LoadUint16s(p[off+i:])
					sum = sum.Add(a.Max(b).Sub(a.Min(b)))
				}
			}
			sum.Store(costs[:])
			for i := range min(sum.Len(), stop-dx+1) {
				m := motion{2 * grid * (dx + i), 2 * grid * dy}
				d := 16 * int(costs[i])
				if d >= score {
					continue
				}
				if m != (motion{}) {
					d += t.step * (1 + vectorOrder(m, pred))
				}
				if d < score {
					score, best = d, m
				}
			}
		}
	}
	return best
}

// A positive radius requests an initial search on every fourth row
// at eight-pixel intervals. With radius zero the reduced image already
// supplied the starting point. Refine both down to half-pixel precision.
func (t tile) wideSearch(src []byte, pred, pick motion, radius int) (motion, int) {
	bi := t.future != nil
	direction := 0
	w := t.dst.width
	src = src[t.y*w+t.x:]
	best := math.MaxInt
	test := func(m motion, stride int) {
		if abs(m.x) > 127 || abs(m.y) > 127 {
			return
		}
		var b reference
		if bi {
			b = t.ref(t.future, 0, motion{-m.x * t.scale, -m.y * t.scale})
		}
		costs := predictionCost(src, w, stride, t.ref(t.past, 0, m), b, bi)
		mode := 0
		if bi {
			if costs[1] < costs[mode] {
				mode = 1
			}
			if costs[2] < costs[mode] {
				mode = 2
			}
		}
		sad := costs[mode] * stride
		if m != (motion{}) {
			sad += t.step * (1 + vectorOrder(m, pred))
		}
		if sad < best {
			best, pick, direction = sad, m, mode
		}
	}
	step := grid
	if radius > 0 {
		step = 8
		for y := -radius; y <= radius; y += 16 {
			for x := -radius; x <= radius; x += 16 {
				test(motion{x, y}, 4)
			}
		}
		best = math.MaxInt
	}
	test(pick, 1)
	for ; step > 0; step /= 2 {
		c := pick
		for _, d := range [...]motion{{-step, 0}, {step, 0}, {0, -step}, {0, step}, {-step, -step}, {step, -step}, {step, step}, {-step, step}} {
			test(motion{c.x + d.x, c.y + d.y}, 1)
		}
	}
	return pick, direction
}

// Sum 4x4 luma Hadamard costs. Each lane holds one horizontal
// pixel pair after the first butterfly.
func satd16(src []byte, w int, a, b reference, mode int) int {
	if mode == 2 {
		a = b
	}
	src = src[:cap(src)]
	row := func(i int) (simd.Int16s, simd.Int16s) {
		v := sampleRow(a, i)
		if mode == 1 {
			v = v.Average(sampleRow(b, i))
		}
		s, p := simd.LoadUint8s(src[i:]).ReshapeToUint16s(), v.ReshapeToUint16s()
		mask := simd.BroadcastUint16s(255)
		l := s.And(mask).Sub(p.And(mask)).ConvertToInt16()
		r := s.ShiftAllRight(8).Sub(p.ShiftAllRight(8)).ConvertToInt16()
		return l.Add(r), l.Sub(r)
	}
	var sum simd.Int16s
	for i := 0; i < 16*w; i += 4 * w {
		a0, a1 := row(i)
		b0, b1 := row(i + w)
		c0, c1 := row(i + 2*w)
		d0, d1 := row(i + 3*w)
		sum = sum.Add(satdColumns(a0, b0, c0, d0)).Add(satdColumns(a1, b1, c1, d1))
	}
	var lanes [8]int16
	sum.StorePart(lanes[:])
	return int(lanes[0]) + int(lanes[2]) + int(lanes[4]) + int(lanes[6])
}

// The final horizontal butterfly costs (|x+y|+|x-y|)/2 = max(|x|,|y|).
// Swapping each lane pair lets us compute both copies together.
func pairCost(v simd.Int16s) simd.Int16s {
	x := v.Abs()
	y := x.ConvertToUint16().ReshapeToUint32s().RotateAllLeft(16).ReshapeToUint16s().ConvertToInt16()
	return x.Max(y)
}
func satdColumns(a, b, c, d simd.Int16s) simd.Int16s {
	p, q, r, s := a.Add(b), a.Sub(b), c.Add(d), c.Sub(d)
	return pairCost(p.Add(r)).Add(pairCost(p.Sub(r))).Add(pairCost(q.Add(s))).Add(pairCost(q.Sub(s)))
}
