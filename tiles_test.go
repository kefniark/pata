package pata

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand/v2"
	"simd"
	"testing"
)

func addPixel(v byte, f float32) byte {
	return byte(min(255, max(0, int(math.RoundToEven(float64(float32(v)+f))))))
}

type refBlock [64]int16

// The order of the rounded averages is part of the format.
func refSample(p []byte, i, dx, dy int) int {
	a := (int(p[i]) + int(p[i+dx]) + 1) >> 1
	b := (int(p[i+dy]) + int(p[i+dy+dx]) + 1) >> 1
	return (a + b + 1) >> 1
}

func predictGo(dst, a, b []byte, w, n, ax, ay, bx, by int, blend bool) {
	for y := 0; y < n; y++ {
		for i := y * w; i < y*w+n; i++ {
			v := refSample(a, i, ax, ay)
			if blend {
				v = (v + refSample(b, i, bx, by) + 1) >> 1
			}
			dst[i] = byte(v)
		}
	}
}

// Keep intermediate products rounded to float32 even on FMA-capable targets.
func product(x, y float32) float32 { return float32(x * y) }
func refInverse(x [8]float32) [8]float32 {
	c := weights
	r, s, t, u := x[1], x[3], x[5], x[7]
	a := (product(r, c[1]) + product(s, c[3])) + (product(t, c[5]) + product(u, c[7]))
	b := (product(r, c[3]) - product(s, c[7])) - (product(t, c[1]) + product(u, c[5]))
	d := (product(r, c[5]) - product(s, c[1])) + (product(t, c[7]) + product(u, c[3]))
	e := (product(r, c[7]) - product(s, c[5])) + (product(t, c[3]) - product(u, c[1]))
	z, y := product(x[0]+x[4], c[0]), product(x[0]-x[4], c[0])
	j, k := product(x[2], c[2])+product(x[6], c[6]), product(x[2], c[6])-product(x[6], c[2])
	return [8]float32{z + j + a, y + k + b, y - k + d, z - j + e, z - j - e, y - k - d, y + k - b, z + j - a}
}
func add8Go(dst []byte, w, q int, b *refBlock, dc bool) {
	if dc {
		bias := int16((q*int(b[0]) + 4) >> 3)
		for y := 0; y < 8; y++ {
			for i := y * w; i < y*w+8; i++ {
				dst[i] = byte(min(255, max(0, int16(dst[i])+bias)))
			}
		}
		return
	}
	var tmp [8][8]float32
	for i := 0; i < 8; i++ {
		var col [8]float32
		for j := range col {
			col[j] = float32(int(b[8*j+i]) * q)
		}
		for j, v := range refInverse(col) {
			tmp[j][i] = v
		}
	}
	for y := range tmp {
		for x, v := range refInverse(tmp[y]) {
			i := y*w + x
			dst[i] = addPixel(dst[i], v)
		}
	}
}

// Exercise both sides of every rounding boundary as well as clipping.
// The upper bytes represent adjacent pixels and must not affect the result.
func TestColumnRounding(t *testing.T) {
	for _, base := range []byte{0, 1, 127, 128, 254, 255} {
		for n := -1; n <= 255; n++ {
			half := float32(n-int(base)) + 0.5
			for _, delta := range []float32{math.Nextafter32(half, -1000), half, math.Nextafter32(half, 1000)} {
				got := columnPixel(base, delta)
				if want := addPixel(base, delta); got != uint32(want) {
					t.Fatalf("pixel %d residual %g got %d want %d", base, delta, got, want)
				}
			}
		}
	}
}

func columnPixel(base byte, delta float32) uint32 {
	var residual [16]float32
	var got [16]uint32
	residual[0] = delta
	p := simd.BroadcastUint32s(0xffffff00 | uint32(base))
	addColumn(p, residual[:]).Store(got[:])
	return got[0]
}

// Check the signed DC addition at both clipping boundaries and across
// the entire int16 bias range. Bytes outside the eight short rows stay put.
func TestDCReconstruction(t *testing.T) {
	const stride = 13
	var input [7*stride + 8]byte
	for i := range input {
		input[i] = byte(37 * i)
	}
	for bias := -32768; bias <= 32767; bias++ {
		var b block
		b[0][0] = float32(bias * 8)
		got, want := input, input
		add8(got[:], stride, &b, true)
		for y := range 8 {
			for x := range 8 {
				i := y*stride + x
				v := int16(input[i]) + int16(bias)
				want[i] = byte(min(255, max(0, v)))
			}
		}
		if got != want {
			t.Fatalf("DC mismatch at bias %d", bias)
		}
	}
}

// Exercise the bottom-right prediction taps of the smallest legal picture.
// Poison the private tail twice. Its values must never reach a visible sample.
func TestPredictionEdges(t *testing.T) {
	d := player(t, 1)
	d.resize(16, 16, 1)
	p := &d.frames[0]
	f := p.visible(16)
	for c, visible := range [][]byte{f.Y, f.U, f.V} {
		n := 16
		if c != 0 {
			n = 8
		}
		if len(visible) != n*n || cap(visible) != len(visible) {
			t.Fatal("visible plane exposes padding", c)
		}
		for i := range visible {
			visible[i] = byte(i * 7)
		}
		src := p.planes[c]
		for _, v := range []byte{0, 255} {
			for i := len(visible); i < len(src); i++ {
				src[i] = v
			}
			dst := make([]byte, n*n)
			predictPixels(dst, n, n, reference{pixels: src}, reference{}, false)
			if !bytes.Equal(visible, dst) {
				t.Fatal("guard affected output", c, v)
			}
		}
	}
}

// A stream can change dimensions between groups. Reuse the same player
// across every band count, including a partial last row and uneven splits.
func TestBandResize(t *testing.T) {
	var single Decoder
	defer single.Close()
	pool := player(t, 4)
	for _, h := range []int{1080, 2, 34, 18, 70, 16} {
		const w = 32
		raw := make([]byte, w*h*3/2*3)
		for i := range raw {
			raw[i] = byte(i/w + 7*i)
		}
		packet, err := EncodeGroup(raw, w, h)
		if err != nil {
			t.Fatal(err)
		}
		decode := func(d *Decoder) []byte {
			var out []byte
			err := d.DecodeGroup(packet, func(_ int, f Frame) error {
				out = append(out, f.Y...)
				out = append(out, f.U...)
				out = append(out, f.V...)
				return nil
			})
			if err != nil || len(out) != len(raw) {
				t.Fatalf("height %d, decoded %d bytes, error %v", h, len(out), err)
			}
			return out
		}
		if !bytes.Equal(decode(&single), decode(pool)) {
			t.Fatalf("worker disagreement at height %d", h)
		}
	}
}

// Grow only to the number of live pictures, then reuse them for short tails.
func TestDecoderStorage(t *testing.T) {
	d := player(t, 4)
	const w, h = 64, 66
	var tail []byte
	for count := 1; count <= 4; count++ {
		p, err := EncodeGroupRGBA(make([]byte, count*w*h*4), w, h)
		if err != nil {
			t.Fatal(err)
		}
		if count == 1 {
			tail = p
		}
		if err := d.DecodeGroup(p, discard); err != nil {
			t.Fatal(err)
		}
		for i, pic := range d.frames {
			if (pic.planes[0] != nil) != (i < count) {
				t.Fatalf("%d frames, unexpected storage at slot %d", count, i)
			}
		}
	}
	first := &d.frames[0].planes[0][0]
	if err := d.DecodeGroup(tail, func(int, Frame) error { return ErrBusy }); err != ErrBusy {
		t.Fatal(err)
	}
	if &d.frames[0].planes[0][0] != first || cap(d.alpha) != w*h {
		t.Fatal("short tail replaced warmed storage")
	}
	for i := range d.bands {
		if d.bands[i].data != nil {
			t.Fatal("decoder retained compressed input after callback error")
		}
	}

	small, err := EncodeGroup(make([]byte, 16*2*3/2), 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.DecodeGroup(small, discard); err != nil {
		t.Fatal(err)
	}
	if cap(d.alpha) != 0 || cap(d.frames[0].planes[0]) != 16*16+planeGuard || d.frames[1].planes[0] != nil {
		t.Fatal("smaller stream retained the previous picture pool or alpha mask")
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if d.bands != nil || d.alpha != nil || d.frames[0].planes[0] != nil {
		t.Fatal("closed decoder retained storage")
	}
}

func TestPlaybackAllocations(t *testing.T) {
	const w, h = 64, 50
	alpha, err := EncodeGroupRGBA(bytes.Repeat([]byte{127}, w*h*4), w, h)
	if err != nil {
		t.Fatal(err)
	}
	opaque := firstGroup(t)
	dst := make([]byte, w*h*4)
	output := func(_ int, f Frame) error { return f.PremultipliedRGBA(dst) }
	for _, n := range []int{1, 4} {
		d := player(t, n)
		allocs := testing.AllocsPerRun(10, func() {
			if err := d.DecodeGroup(opaque, output); err != nil {
				t.Fatal(err)
			}
			if err := d.DecodeGroup(alpha, output); err != nil {
				t.Fatal(err)
			}
		})
		if allocs != 0 {
			t.Errorf("%d workers, %g allocations per warm replay", n, allocs)
		}
	}
}

// Compare entropy positions with an independently stepped decoder so that
// decoding the right pixels in bursts still fails this test.
func TestDisplayPacing(t *testing.T) {
	work := [...]int{1, 3, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0}
	data, err := EncodeGroup(framesForTest(len(work)), testWidth, testHeight)
	if err != nil {
		t.Fatal(err)
	}
	ref, d := player(t, 1), player(t, 4)
	q, _, count, _ := ref.open(data)
	var jobs [MaxGroupFrames]scheduled
	ref.plan(q, count, &jobs)
	coded := 0
	err = d.DecodeGroup(data, func(i int, _ Frame) error {
		for range work[i] {
			ref.decode(jobs[coded].job)
			coded++
		}
		for band := range ref.bands {
			a, b := &ref.bands[band], &d.bands[band]
			if a.coded != b.coded || a.literal != b.literal || len(a.data) != len(b.data) {
				t.Fatalf("display frame %d, band %d: expected %d pictures decoded", i, band, coded)
			}
		}
		return nil
	})
	if err != nil || coded != count {
		t.Fatalf("decoded %d of %d: %v", coded, count, err)
	}
}

// A neutral key picture needs no residuals. Every visible sample must be
// initialized even when the previous group left non-neutral pixels behind.
func TestNeutralKeyFrame(t *testing.T) {
	const w, h = maxWidth, 50
	raw := bytes.Repeat([]byte{128}, w*h*3/2)
	packet, err := EncodeGroup(raw, w, h)
	if err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{1, 4} {
		d := player(t, workers)
		d.resize(w, 64, 1)
		for _, plane := range d.frames[0].planes {
			clear(plane)
		}
		err := d.DecodeGroup(packet, func(_ int, f Frame) error {
			for c, plane := range [][]byte{f.Y, f.U, f.V} {
				if !bytes.Equal(plane, raw[:len(plane)]) {
					t.Errorf("%d workers, plane %d was not reset", workers, c)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Check both sides of every possible rANS split. The specification uses
// the selected symbol's frequency and its offset in the current interval.
func TestBinaryIntervals(t *testing.T) {
	var r reader
	refill := []byte{0x34, 0x12}
	for p := uint32(1); p < total; p++ {
		for _, slot := range []uint32{0, p - 1, p, total - 1} {
			for _, quotient := range []uint32{4, 1<<18 - 1} {
				frequency, offset := p, uint32(0)
				symbol := 0
				if slot >= p {
					frequency, offset = total-p, p
					symbol = 1
				}
				state := quotient*frequency + (slot - offset)
				remaining := 2
				if state < ansBase {
					state = state<<16 | 0x1234
					remaining = 0
				}
				// The next zero frequency moves toward the observed symbol's target.
				prob := p + (total-p)/32
				if symbol == 1 {
					prob = p - p/32
				}
				r.prob[0] = uint16(p)
				r.coded = quotient*total + slot
				r.data = refill
				if r.bit(0) != symbol || r.coded != state || uint32(r.prob[0]) != prob || len(r.data) != remaining {
					t.Fatalf("invalid transition at p=%d slot=%d quotient=%d", p, slot, quotient)
				}
			}
		}
	}
}

// Check magnitude decoding against ordinary one-bit transitions.
// Biased models exercise long prefixes, including the capped model at k=8.
func TestMagnitude(t *testing.T) {
	rng := rand.New(rand.NewPCG(2026, 66))
	var seen [17]bool
	for trial := range 4096 {
		var data [32]byte
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		var r reader
		r.start(data[:])
		r.coded |= ansBase
		r.literal |= ansBase
		const id = 1300
		for i := 0; i <= 8; i++ {
			r.prob[id+i] = uint16(1024 << uint(trial%4))
		}
		ref := r
		k := 0
		for k < 16 && ref.bit(id+min(k, 8)) == 1 {
			k++
		}
		seen[k] = true
		if k == 16 {
			func() {
				defer func() {
					if _, ok := recover().(invalidStream); !ok {
						t.Fatal("expected invalid magnitude")
					}
				}()
				r.delta(id)
			}()
			continue
		}
		value := 0
		if k > 0 {
			value = (2+ref.bit(id+9+min(k, 3)))<<(k-1) - 1
			if k > 1 {
				value += ref.raw(k - 1)
			}
		}
		if value != 0 && ref.bit(id+13) != 0 {
			value = -value
		}
		if r.delta(id) != value || r.prob != ref.prob || r.coded != ref.coded || r.literal != ref.literal || len(r.data) != len(ref.data) {
			t.Fatalf("trial %d, prefix length %d", trial, k)
		}
	}
	for i, ok := range seen {
		if !ok {
			t.Fatalf("missing prefix length %d", i)
		}
	}
}

// Lock down the exact slot order of the original PATA v1 decoder.
func TestBank(t *testing.T) {
	for table, r := range intervals {
		pos := 0
		for token, n := range r.freq {
			for offset := range n {
				f, o, sym := lookup(table, pos)
				if f != n || o != offset || int(sym) != token || int(r.start[token])+int(offset) != pos {
					t.Fatalf("invalid interval in table %d slot %d", table, pos)
				}
				pos++
			}
		}
		if pos != 128 {
			t.Fatalf("table %d has %d slots", table, pos)
		}
	}
	const want = "71fe1a6eb207da0c98dab7f6089c0dba3e79f87794c4e8d22aae816451e1a2e1"
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(bank))); got != want {
		t.Fatalf("unexpected PATA v1 coefficient tables %s", got)
	}
}

func TestSelectors(t *testing.T) {
	var b book
	var packed [selectorBytes + 1]byte
	for i := range b {
		for j := range 5 {
			pos := 5*i + j
			packed[pos/8] |= byte(i>>j&1) << (pos % 8)
		}
	}
	packed[selectorBytes] = 0xff
	if rest := b.load(packed[:]); len(rest) != 1 || rest[0] != 0xff {
		t.Fatal("incorrect selector length")
	}
	for i, id := range b {
		if int(id) != i%32 {
			t.Fatal(i, id)
		}
	}
}
