package pata

import (
	"math"
	"math/bits"
	"simd"
)

// Extra estimated bits in the encoder search. A skipped tile already
// contains the previous picture. A blend samples both references.
const renderPrice, blendPrice = 1, 2

// Learn the joint symbol distribution and the two nonzero tails from
// the events already committed to this group. No extra encoding pass.
type histogram struct {
	axis         [28][14][2]int
	flags        [1200][2]int
	tokens       [len(book{})][8]int
	runs, levels [len(book{})][64]int
}

type prices struct {
	axis         [28][256]float32
	flags        [1200][2]float32
	tokens       [len(book{})][8]float32
	runs, levels [len(book{})][64]float32
}

func (h *histogram) observe(stream events) {
	for _, ev := range stream {
		if ev.id != coeff {
			if ev.flags == 0 {
				h.flags[ev.id][ev.val]++
			} else if ev.id >= 200 && ev.id < 200+28*16 {
				// Motion deltas use writer.mag with no skipped bits, then
				// the sign. Keyframe DC uses separate contexts at 700.
				row := &h.axis[(ev.id-200)/16]
				x := int(ev.val) + 1
				k := bits.Len(uint(x)) - 1
				for i := 0; i < k; i++ {
					row[i][1]++
				}
				row[k][0]++
				if k > 0 {
					row[9+min(3, k)][x>>(k-1)&1]++
					row[13][ev.flags&1]++
				}
			}
			continue
		}
		h.tokens[ev.ctx][ev.code()]++
		h.runs[ev.ctx][ev.gap]++
		h.levels[ev.f][min(63, ev.val)]++
	}
}

// Price one additional symbol by letting compactHeader choose its row
// again. A row with a zero slot cannot represent that symbol. Another
// row can still represent both the existing histogram and the new symbol.
func symbolPrices(out *[8]float32, h [8]int) {
	var plus [8]float64
	for j := range plus {
		plus[j] = math.Inf(1)
	}
	best := math.Inf(1)
	for _, costs := range prefixCosts {
		var base float64
		for j, n := range h {
			if n != 0 {
				base += float64(n) * costs[j]
			}
		}
		best = min(best, base)
		for j, c := range costs {
			plus[j] = min(plus[j], base+c)
		}
	}
	n := 0
	for _, count := range h {
		n += count
	}
	// Shrink sparse estimates toward the original four bits, including sign.
	for j, cost := range plus {
		out[j] = float32((16*4 + float64(n)*(1+cost-best)) / float64(n+16))
	}
}

// Estimate writer.mag's unary length and first suffix bit separately.
// Each remaining suffix bit is literal. As in the HD model, histogram
// slot 63 pools larger magnitudes and uses 63 as its representative.
func tailPrices(out *[64]float32, h *[64]int, id int) {
	var counts [13][2]int
	for v := 1; v < len(h); v++ {
		n := h[v]
		if n == 0 {
			continue
		}
		x := v + 1
		k := bits.Len(uint(x)) - 1
		for j := 1; j < k; j++ {
			counts[j][1] += n
		}
		counts[k][0] += n
		counts[9+min(3, k)][x>>(k-1)&1] += n
	}
	var price [13][2]float32
	for i, c := range counts {
		if i == 0 || i > 6 && i < 10 {
			continue
		}
		den := float64(c[0] + c[1] + 16)
		zero := 16 * float64(initial[id+i]) / total
		price[i][0] = float32(math.Log2(den / (zero + float64(c[0]))))
		price[i][1] = float32(math.Log2(den / (16 - zero + float64(c[1]))))
	}
	var unary float32
	for k := 1; k <= 6; k++ {
		for x := 1 << k; x < min(2<<k, 65); x++ {
			out[x-1] = unary + price[k][0] + price[9+min(3, k)][x>>(k-1)&1] + float32(k-1)
		}
		unary += price[k][1]
	}
}

// Precompute a cost for each possible wrapped byte displacement. Both
// axes encode a magnitude even when only one axis has moved.
func (p *prices) updateAxes(h *histogram) {
	for i := range h.axis {
		var price [14][2]float32
		for j, n := range h.axis[i] {
			if j == 8 || j == 9 {
				continue
			}
			den := float64(n[0] + n[1] + 16)
			base := 16 * float64(initial[200+16*i+j]) / total
			price[j][0] = float32(math.Log2(den / (float64(n[0]) + base)))
			price[j][1] = float32(math.Log2(den / (float64(n[1]) + 16 - base)))
		}
		row := &p.axis[i]
		row[0] = price[0][0]
		unary := price[0][1]
		for k := 1; k <= 7; k++ {
			prefix := unary + price[k][0] + float32(k-1)
			for x := 1 << k; x < min(2<<k, 130); x++ {
				v := x - 1
				mag := prefix + price[9+min(3, k)][x>>(k-1)&1]
				row[v] = mag + price[13][0]
				row[256-v] = mag + price[13][1]
			}
			unary += price[k][1]
		}
	}
}

func (p *prices) update(h *histogram, key bool) {
	if !key {
		p.updateAxes(h)
	}
	for i, n := range h.flags {
		if i >= 168 && i < 1000 {
			continue
		}
		size := float64(n[0] + n[1] + 16)
		prior := 16 * float64(initial[i]) / total
		p.flags[i][0] = float32(math.Log2(size / (float64(n[0]) + prior)))
		p.flags[i][1] = float32(math.Log2(size / (float64(n[1]) + 16 - prior)))
	}
	lo, hi := 0, 56
	if key {
		lo, hi = 56, 112
	}
	for i := lo; i < hi; i++ {
		symbolPrices(&p.tokens[i], h.tokens[i])
		tailPrices(&p.runs[i], &h.runs[i], gapModel(i))
		tailPrices(&p.levels[i], &h.levels[i], levelModel(i))
	}
}

// For each possible last nonzero, retain its cheapest path and the
// separate cost of stopping there. Limit predecessor trials to the
// three most recent survivors plus the empty path.
func (p *prices) choose(a *block, out *levels, q, key, kind, density int, lambda, start float32) (int, float32) {
	// Each path stores one position and a link to its predecessor.
	// Positions and counts are at most 64, contexts are below 112.
	type path struct {
		cost                     float32
		level                    int16
		next, parent, ctx, count uint8
	}
	var paths [65]path
	paths[0] = path{cost: start * lambda, next: uint8(key), ctx: uint8((kind+key)*4 + min(3, density))}
	best := float32(0)
	var win path
	n := 0
	inv := 1 / float32(q)
	for j := key; j < 64; j++ {
		i := zigzag[j]
		v := a[i/8][i%8] * inv
		x := float32(math.Abs(float64(v)))
		if x < .5 {
			continue
		}
		z := int(x + .5)
		sign := 1 - 2*flag(v < 0)
		next := path{cost: math.MaxFloat32, next: uint8(j + 1)}
		for m := n; m >= 0; m-- {
			if m < n-2 {
				m = 0
			}
			prev := &paths[m]
			gap := j - int(prev.next)
			prefix := prev.cost + lambda*p.runs[prev.ctx][gap]
			costs := &p.tokens[prev.ctx]
			token := flag(gap != 0) * 4
			for u := z; u >= max(1, z-1); u-- {
				code, loss := token, prefix
				if u != 1 {
					code += 2
					f := levelContext(kind, j, gap, max(0, abs(int(prev.level))-1))
					loss += lambda * p.levels[f][min(63, u-1)]
				}
				loss -= float32(u) * (2*x - float32(u))
				if cost := loss + lambda*costs[code+1]; cost < best {
					best = cost
					win = path{next: uint8(j + 1), parent: uint8(m), level: int16(u * sign)}
				}
				if cost := loss + lambda*costs[code]; cost < next.cost {
					next.cost, next.parent, next.level = cost, uint8(m), int16(u*sign)
				}
			}
		}
		// Only the cheapest continuation needs a context for the next symbol.
		next.count = paths[next.parent].count + 1
		next.ctx = uint8((kind+band(j+1))*4 + scanDensity(int(next.count), j+1))
		n++
		paths[n] = next
	}
	last := int(win.next) - 1
	for win.level != 0 {
		out[win.next-1] = win.level
		win = paths[win.parent]
	}
	return last, best * float32(q*q)
}

// Price the same decisions as events.prediction using the per-axis
// contexts shared by the coded and uncoded residual alternatives.
func (p *prices) prediction(h, f, bi, active, mode int, m, pred motion, ax, ay int) float32 {
	if active == 0 && mode == 0 && m == (motion{}) {
		return p.flags[h][1]
	}
	cost := p.flags[h][0] + p.flags[32+h][active]
	if bi != 0 {
		f += 9 * active
		cost += p.flags[64+f][flag(mode != 0)]
		if mode != 0 {
			cost += p.flags[84+f][mode-1]
		}
	}
	cost += p.flags[104+h+32*active][flag(m != (motion{}))]
	if m != (motion{}) {
		cost += p.axis[ax][uint8(m.x-pred.x)] + p.axis[ay][uint8(m.y-pred.y)]
	}
	return cost + renderPrice + blendPrice*float32(flag(mode == 1))
}

var forwardBasis = func() (a [8][8]float32) {
	for k := range 8 {
		for i := range 8 {
			a[k][i] = float32(.5 * math.Cos(math.Pi*float64((2*i+1)*k)/16))
			if k == 0 {
				a[k][i] = weights[0]
			}
		}
	}
	return
}()

// Keep all eight rows of a column batch in registers while evaluating
// the eight frequencies. Accumulate in the original order for bit identity.
func forward(src, dst *block) {
	for j := 0; j < 8; j += (simd.Float32s{}).Len() {
		load := func(i int) simd.Float32s { return simd.LoadFloat32s(src[i][j:]) }
		x0, x1, x2, x3 := load(0), load(1), load(2), load(3)
		x4, x5, x6, x7 := load(4), load(5), load(6), load(7)
		for k := range forwardBasis {
			c := &forwardBasis[k]
			sum := x0.Mul(simd.BroadcastFloat32s(c[0]))
			sum = sum.Add(x1.Mul(simd.BroadcastFloat32s(c[1])))
			sum = sum.Add(x2.Mul(simd.BroadcastFloat32s(c[2])))
			sum = sum.Add(x3.Mul(simd.BroadcastFloat32s(c[3])))
			sum = sum.Add(x4.Mul(simd.BroadcastFloat32s(c[4])))
			sum = sum.Add(x5.Mul(simd.BroadcastFloat32s(c[5])))
			sum = sum.Add(x6.Mul(simd.BroadcastFloat32s(c[6])))
			sum = sum.Add(x7.Mul(simd.BroadcastFloat32s(c[7])))
			var out [16]float32
			sum.Store(out[:])
			for i := range min(sum.Len(), 8-j) {
				dst[j+i][k] = out[i]
			}
		}
	}
}

// fit8 measures distortion and estimates the cost of the actual levels
// retained for reconstruction. A block with no AC on a keyframe still
// carries its predicted DC. The caller supplies zeroed output.
func (p *prices) fit8(src, dst []byte, stride, q, key, kind, density int, lambda, start float32, out *levels) (int, float32, float32) {
	var a, tmp block
	energy := 0
	for y := range 8 {
		for x := range 8 {
			i := y*stride + x
			diff := int(src[i]) - int(dst[i])
			energy += diff * diff
			a[y][x] = float32(diff)
		}
	}
	if energy*4 < q*q {
		return -1, float32(energy), float32(energy)
	}
	forward(&a, &tmp)
	forward(&tmp, &a)
	step := float32(q)
	last, delta := p.choose(&a, out, q, key, kind, density, lambda, start)
	if key != 0 {
		out[0] = int16(math.Round(float64(a[0][0] / step)))
		if out[0] != 0 {
			last = max(0, last)
		}
	}
	return last, float32(energy) + delta, float32(energy)
}

// Only the winning candidate has to be reconstructed. Use the same
// inverse transform as the decoder so future references agree exactly.
func reconstruct8(dst []byte, stride, q int, b *levels, last int) {
	var rec block
	for j := 0; j <= last; j++ {
		i := zigzag[j]
		rec[i/8][i%8] = float32(q * int(b[j]))
	}
	add8(dst, stride, &rec, last == 0)
}
