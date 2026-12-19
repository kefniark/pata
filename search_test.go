package pata

import (
	"bytes"
	"math"
	"math/rand/v2"
	"testing"
)

func TestDirectionFinalists(t *testing.T) {
	const w, h = 64, 32
	rng := rand.New(rand.NewPCG(7, 43))
	src := make([]byte, w*h+planeGuard)
	past, future := picture{width: w, height: h}, picture{width: w, height: h}
	for _, p := range []*picture{&past, &future} {
		p.planes[0] = make([]byte, len(src))
	}
	// Both references contain exact copies to the right. The future
	// direction uses the opposite displacement to reach that same spot.
	for y := range 16 {
		i := y*w + 16
		for x := range 16 {
			src[i+x] = byte(rng.Uint32())
		}
		copy(past.planes[0][i+8:i+24], src[i:i+16])
		copy(future.planes[0][i+8:i+24], src[i:i+16])
	}
	t0 := tile{&job{dst: &picture{width: w, height: h}, past: &past, future: &future, step: 26, scale: 1}, 16, 0}
	right, left := motion{16, 0}, motion{-16, 0}
	_, _, choices := t0.search(src, right, left, motion{}, motion{}, motion{})
	if choices[0] != right || choices[2] != left {
		t.Fatalf("lost per-direction matches %v", choices)
	}
}

func TestWrappedAxisPrices(t *testing.T) {
	var h histogram
	var p prices
	var stream events
	for range 32 {
		stream.axis(127, 127, 127, 0, 0, -127)
	}
	// The byte delta wraps from -254 to +2. The keyframe DC context
	// must leave the axis counts unchanged.
	stream.delta(700, -2)
	h.observe(stream)
	p.update(&h, false)
	if h.axis[0][13] != ([2]int{32, 0}) || p.axis[0][2] >= p.axis[0][254] {
		t.Fatal("axis sign or byte wrap mismatch")
	}
	for _, row := range p.axis {
		for _, price := range row {
			if price <= 0 || math.IsInf(float64(price), 0) || math.IsNaN(float64(price)) {
				t.Fatal("bad motion cost", price)
			}
		}
	}
}

// The SIMD loads can be wider than a tile. Include the final row of the
// smallest picture and compare all three modes against scalar pixel sums.
func TestPredictionCost(t *testing.T) {
	rng := rand.New(rand.NewPCG(116, 26))
	for _, w := range []int{16, 48} {
		src := make([]byte, w*16+planeGuard)
		a, b := make([]byte, w*16+planeGuard), make([]byte, w*16+planeGuard)
		for i := range src {
			src[i], a[i], b[i] = byte(rng.Uint32()), byte(rng.Uint32()), byte(rng.Uint32())
		}
		for _, step := range []int{1, 4} {
			for _, bi := range []bool{false, true} {
				var want [3]int
				for y := step / 2; y < 16; y += step {
					for x := range 16 {
						i := y*w + x
						s, p, f := int(src[i]), int(a[i]), int(b[i])
						want[0] += abs(s - p)
						if bi {
							want[1] += abs(s - (p+f+1)/2)
							want[2] += abs(s - f)
						}
					}
				}
				got := predictionCost(src[:16*w], w, step, reference{pixels: a}, reference{pixels: b}, bi)
				if got != want {
					t.Fatalf("stride %d step %d bidirectional %v got %v want %v", w, step, bi, got, want)
				}
			}
		}
	}
}

// If a losing trial leaves any prediction pixels behind, later pictures
// drift even though an ordinary round trip can still decode the stream.
// Compare every reference pixel with a separate run of the real decoder.
func TestEncoderReferences(t *testing.T) {
	const width, height, padded, count = 80, 70, 80, 12
	raw := make([]byte, width*height*3/2*count)
	rng := rand.New(rand.NewPCG(26, 12))
	for i := range raw {
		raw[i] = byte(rng.Uint32())
	}
	// Include stationary pictures as well as completely new content.
	size := len(raw) / count
	copy(raw[2*size:4*size], raw[:2*size])
	copy(raw[5*size:6*size], raw[4*size:5*size])
	data, err := EncodeGroup(raw, width, height)
	if err != nil {
		t.Fatal(err)
	}
	var e encoder
	e.init(raw, width, height, count)
	d := player(t, 1)
	q, _, _, _ := d.open(data)
	var encode, decode [MaxGroupFrames]scheduled
	e.plan(q, count, &encode)
	d.plan(q, count, &decode)
	for i, s := range encode[:count] {
		e.frame(s)
		d.decode(decode[i].job)
		for c, p := range s.dst.planes {
			n := width * padded >> (2 * flag(c != 0))
			if !bytes.Equal(p[:n], decode[i].dst.planes[c][:n]) {
				t.Fatalf("prediction drift in frame %d plane %d", s.index, c)
			}
		}
	}
}

// Every supported combination of run, magnitude and end flag must be
// encodable, even when a candidate table assigns it zero probability.
func TestRebuildTables(t *testing.T) {
	var band events
	for ctx := range 112 {
		for sym := range 8 {
			band = append(band, event{id: coeff, ctx: byte(ctx), gap: byte(sym >> 2), val: uint16(sym >> 1 & 1), flags: byte(sym & 1)})
		}
	}
	var w writer
	var selectors book
	selectors.load(w.compactHeader(nil, []events{band}))
	for ctx, id := range selectors {
		if id >= 32 || intervals[id] != w.rows[ctx] {
			t.Fatal("selector", id)
		}
		r := w.rows[ctx]
		total := 0
		for i, n := range r.freq[:8] {
			if n == 0 || int(r.start[i]) != total {
				t.Fatalf("context %d symbol %d", ctx, i)
			}
			total += int(n)
		}
		if total != 128 {
			t.Fatal("total", total)
		}
	}
}

// Check the reduced grid, including a partial SIMD batch at the edge.
func TestReducedSearch(t *testing.T) {
	const w, h = 160, 160
	rng := rand.New(rand.NewPCG(8, 127))
	past := picture{width: w, height: h}
	past.planes[0] = make([]byte, w*h+planeGuard)
	for i := range past.planes[0] {
		past.planes[0][i] = byte(rng.Uint32())
	}
	var e encoder
	e.source.planes[0] = make([]byte, w*h+planeGuard)
	e.pastQ.reduce(past.planes[0], w, h)
	for y := 0; y <= h-4; y += grid {
		for x := 0; x <= w-4; x += grid {
			sum := 8
			for j := range 4 {
				for i := range 4 {
					sum += int(past.planes[0][(y+j)*w+x+i])
				}
			}
			if int(e.pastQ[(y/grid)*(w/grid)+x/grid]) != sum/16 {
				t.Fatal("bad 4x4 mean", x, y)
			}
		}
	}
	job := job{dst: &picture{width: w, height: h}, past: &past, step: 21}
	for _, tc := range []struct {
		x, y int
		v    motion
	}{
		{64, 64, motion{112, -112}}, {64, 64, motion{-112, 112}}, {0, 0, motion{120, 120}}, {144, 144, motion{-120, -120}}, {0, 0, motion{}}, {64, 64, motion{2 * grid, 4 * grid}},
	} {
		for y := range 16 {
			dst := (tc.y+y)*w + tc.x
			off := dst + tc.v.x/2 + tc.v.y/2*w
			copy(e.source.planes[0][dst:dst+16], past.planes[0][off:off+16])
		}
		e.inputQ.reduce(e.source.planes[0], w, h)
		if got, _ := e.hierarchical(tile{&job, tc.x, tc.y}, motion{}, false); got != tc.v {
			t.Fatalf("want %v got %v", tc.v, got)
		}
	}
}

// A translated tile with random high-frequency texture has only one
// exact match in the frame. Exercise both ends of the coarse search.
func TestWideAnchor(t *testing.T) {
	const w, h = 160, 160
	rng := rand.New(rand.NewPCG(8, 127))
	field := make([]byte, w*h+planeGuard)
	for i := range field {
		field[i] = byte(rng.Uint32())
	}
	past := picture{width: w, height: h}
	past.planes[0] = field[:w*h]
	tile := tile{&job{dst: &picture{width: w, height: h}, past: &past, step: 21}, 64, 64}
	src := make([]byte, w*h+planeGuard)
	for _, v := range []motion{{112, -112}, {-112, 112}, {0, 0}, {16, 32}} {
		for y := range 16 {
			dst := (64+y)*w + 64
			off := dst + v.x/2 + v.y/2*w
			copy(src[dst:dst+16], field[off:off+16])
		}
		if got, _ := tile.wideSearch(src, motion{}, motion{}, 112); got != v {
			t.Fatalf("want %v, got %v", v, got)
		}
	}
}

// Short tails can have a future reference twice as far away as the past.
// Search up to the far edge, then convert back to the sign and scale of
// the one transmitted vector.
func TestFutureMatch(t *testing.T) {
	const w, h = 144, 32
	rng := rand.New(rand.NewPCG(135, 74))
	past, future := picture{width: w, height: h}, picture{width: w, height: h}
	var e encoder
	for _, p := range []*picture{&past, &future, &e.source} {
		p.planes[0] = make([]byte, w*h+planeGuard)
		for i := range p.planes[0] {
			p.planes[0][i] = byte(rng.Uint32())
		}
	}
	for y := range 16 {
		i := y*w + 64
		copy(e.source.planes[0][i:i+16], future.planes[0][i+60:i+76])
	}
	e.inputQ.reduce(e.source.planes[0], w, h)
	e.futureQ.reduce(future.planes[0], w, h)
	for _, scale := range []int{1, 2} {
		j := job{dst: &picture{width: w, height: h}, past: &past, future: &future, step: 26, scale: scale}
		v, mode := e.hierarchical(tile{&j, 64, 0}, motion{}, true)
		if v != (motion{-120 / scale, 0}) || mode != 2 {
			t.Fatalf("scale %d got %v mode %d", scale, v, mode)
		}
	}
}

// Scalar matrix multiplication checks the packed butterflies, including
// rounding of bidirectional predictions and the last SIMD load in a tile.
func TestSATD16(t *testing.T) {
	rng := rand.New(rand.NewPCG(726, 38))
	h := [4][4]int{{1, 1, 1, 1}, {1, -1, 1, -1}, {1, 1, -1, -1}, {1, -1, -1, 1}}
	for _, w := range []int{16, 48} {
		src := make([]byte, 16*w+planeGuard)
		p, f := make([]byte, len(src)), make([]byte, len(src))
		for pattern := range 12 {
			for i := range src {
				src[i], p[i], f[i] = byte(rng.Uint32()), byte(rng.Uint32()), byte(rng.Uint32())
				if pattern == 0 { // high-contrast checkerboard
					src[i] = byte((i+i/w)&1) * 255
					p[i], f[i] = 255-src[i], src[i]
				}
			}
			for mode := range 3 {
				var want int
				for y := 0; y < 16; y += 4 {
					for x := 0; x < 16; x += 4 {
						for _, u := range h {
							for _, v := range h {
								sum := 0
								for j := range 4 {
									for i := range 4 {
										n := (y+j)*w + x + i
										a, b := int(p[n]), int(f[n])
										prediction := [3]int{a, (a + b + 1) / 2, b}[mode]
										sum += u[j] * v[i] * (int(src[n]) - prediction)
									}
								}
								want += abs(sum)
							}
						}
					}
				}
				got := satd16(src[:16*w], w, reference{pixels: p}, reference{pixels: f}, mode)
				if got != want/2 {
					t.Fatalf("stride %d mode %d got %d want %d", w, mode, got, want/2)
				}
			}
		}
	}
}
