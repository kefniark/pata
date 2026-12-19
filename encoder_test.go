package pata

import (
	"bytes"
	"math"
	"math/rand/v2"
	"runtime"
	"testing"
)

func TestEncodeGroup(t *testing.T) {
	for _, size := range [][2]int{{16, 2}, {32, 18}, {64, 46}, {96, 58}} {
		w, h := size[0], size[1]
		n := w * h * 3 / 2
		raw := make([]byte, n*DefaultGroupFrames)
		rng := rand.New(rand.NewPCG(26, 6))
		for i := range raw {
			if h == 2 {
				raw[i] = 128
				continue
			}
			frame, x, y := i/n, i%n%w, i%n/w
			raw[i] = byte(3*x + y + frame)
			if (x+frame)%w < w/4 {
				raw[i] = byte(rng.Uint32())
			}
		}
		saved := bytes.Clone(raw)
		data, err := EncodeGroup(raw, w, h)
		if err != nil || !bytes.Equal(raw, saved) {
			t.Fatal("encode", size, err)
		}
		again, err := EncodeGroup(raw, w, h)
		if err != nil || !bytes.Equal(again, data) {
			t.Fatal("nondeterministic", size)
		}
		var first []byte
		for _, workers := range []int{1, 4} {
			d := player(t, workers)
			output := make([]byte, 0, len(raw))
			err = d.DecodeGroup(data, func(i int, f Frame) error {
				if i*n != len(output) || f.Width != w || f.Height != h {
					t.Fatal("geometry or order")
				}
				output = append(output, f.Y...)
				output = append(output, f.U...)
				output = append(output, f.V...)
				return nil
			})
			if err != nil || len(output) != len(raw) {
				t.Fatal(size, err)
			}
			if workers == 1 {
				first = output
			} else if !bytes.Equal(output, first) {
				t.Fatal("different worker results")
			}
			var sse int64
			for i, b := range output {
				diff := int64(raw[i]) - int64(b)
				sse += diff * diff
			}
			if sse > int64(len(raw))*144 || h == 2 && sse != 0 {
				t.Fatal("unexpected distortion", size, sse)
			}
		}
	}
}
func TestEncodeRejectsInvalidInput(t *testing.T) {
	for _, s := range [][2]int{{0, 0}, {15, 4}, {32, 3}, {1936, 1080}, {16, 1090}, {320, 180}} {
		if _, err := EncodeGroup(nil, s[0], s[1]); err != ErrInvalid {
			t.Fatal(s, err)
		}
	}
}

func TestEncoderWorkerOrder(t *testing.T) {
	// The four bands alternate between four and five tile rows, so a worker
	// must handle a second row. The final tile also touches bottom padding.
	const w, h = 272, 274
	rng := rand.New(rand.NewPCG(26, 48))
	raw := make([]byte, 5*w*h*3/2)
	for i := range raw {
		raw[i] = byte(rng.Uint32())
	}
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	want, err := EncodeGroup(raw, w, h)
	if err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{2, 3, 4, 8} {
		runtime.GOMAXPROCS(workers)
		got, err := EncodeGroup(raw, w, h)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("GOMAXPROCS=%d changed the packet: %v", workers, err)
		}
	}
}

func TestEncoderGroupReuse(t *testing.T) {
	const w, h = 32, 18
	const size = w * h * 3 / 2
	raw := make([]byte, (DefaultGroupFrames+3)*size)
	rng := rand.New(rand.NewPCG(26, 31))
	for i := range raw {
		raw[i] = byte(rng.Uint32())
	}
	var stream bytes.Buffer
	if err := Encode(&stream, bytes.NewReader(raw), w, h); err != nil {
		t.Fatal(err)
	}
	split := DefaultGroupFrames * size
	for i, group := range [][]byte{raw[:split], raw[split:]} {
		expected, err := EncodeGroup(group, w, h)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(stream.Next(len(expected)), expected) {
			t.Fatalf("stream differs from independent group %d", i)
		}
	}
	if stream.Len() != 0 {
		t.Fatal("trailing data")
	}
}

// Compare the SIMD transform with the original sum order. One rounding
// difference near a quantization threshold can change subsequent frames.
func TestForwardOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(71, 28))
	for range 100 {
		var input, got block
		for y := range 8 {
			for x := range 8 {
				input[y][x] = float32(rng.IntN(511) - 255)
			}
		}
		forward(&input, &got)
		for k, row := range forwardBasis {
			for j := range 8 {
				var want float32
				for i, c := range row {
					want += float32(input[i][j] * c)
				}
				if got[j][k] != want {
					t.Fatalf("coefficient %d,%d: got %v, want %v", j, k, got[j][k], want)
				}
			}
		}
	}
}

func TestRateEstimates(t *testing.T) {
	var h histogram
	var p prices
	p.update(&h, false)
	for ctx, row := range p.tokens[:56] {
		for _, price := range row {
			if price != 4 {
				t.Fatalf("unexpected prior for %d", ctx)
			}
		}
	}
	// One biased flag, one delta and a coefficient whose tails have
	// distinct contexts. The delta must not be counted as a binary flag.
	// Tail priors differ by context. Compare each context to its own prior.
	run, level := p.runs[12][3], p.levels[20][4]
	var stream events
	stream.bit(5, 1)
	stream.delta(200, -8)
	stream = append(stream, event{id: coeff, ctx: 12, f: 20, gap: 3, val: 4, flags: 3})
	h.observe(stream)
	p.update(&h, false)
	if h.flags[5][1] != 1 || h.flags[200] != [2]int{} || h.tokens[12][7] != 1 || h.runs[12][3] != 1 || h.levels[20][4] != 1 {
		t.Fatal("wrong histogram")
	}
	if p.tokens[12][7] >= 4 || p.runs[12][3] >= run || p.levels[20][4] >= level {
		t.Fatal("observations did not reduce prices")
	}
	for i, row := range p.flags {
		for _, v := range row {
			if v < 0 || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatal(i, v)
			}
		}
	}
}

// With a flat three-bit symbol cost plus sign, an isolated coefficient
// has a directly calculable break-even point. Check both signs and the
// final scan position, plus the option to end before a weak coefficient.
func TestCoefficientChoices(t *testing.T) {
	var p prices
	for ctx := range p.tokens {
		for j := range p.tokens[ctx] {
			p.tokens[ctx][j] = 4
		}
	}
	for _, j := range []int{0, 1, 17, 63} {
		for _, sign := range []int{-1, 1} {
			var a block
			i := zigzag[j]
			a[i/8][i%8] = float32(sign * 10)
			var out levels
			last, delta := p.choose(&a, &out, 10, 0, 0, 0, .1, 1)
			if last != j || int(out[j]) != sign || math.Abs(float64(delta+50)) > 1e-4 {
				t.Fatal(j, last, out, delta)
			}
			out = levels{}
			last, delta = p.choose(&a, &out, 10, 0, 0, 0, .25, 1)
			if last != -1 || out != (levels{}) || delta != 0 {
				t.Fatal(j, last, out, delta)
			}
		}
	}
	var a block
	a[0][0], a[0][1] = 10, 6
	var out levels
	last, _ := p.choose(&a, &out, 10, 0, 0, 0, .1, 1)
	if last != 0 || out != (levels{1}) {
		t.Fatal(last, out)
	}
}

func TestPlaybackPrices(t *testing.T) {
	// With zero bit prices, only the cost of producing the pixels remains.
	var p prices
	for _, tc := range []struct {
		active, mode int
		mv           motion
		want         float32
	}{
		{0, 0, motion{}, 0},
		{1, 0, motion{}, 1},
		{0, 0, motion{1, 0}, 1},
		{0, 1, motion{}, 3},
		{1, 1, motion{-1, 2}, 3},
		{0, 2, motion{}, 1},
	} {
		got := p.prediction(0, 0, 1, tc.active, tc.mode, tc.mv, motion{}, 0, 0)
		if got != tc.want {
			t.Errorf("prediction %+v costs %g", tc, got)
		}
	}
}

// Replay the actual selector to measure the incremental code length
// of one added symbol, including the switch away from zero slots.
func TestMarginalPrice(t *testing.T) {
	cost := func(h [8]int) float64 {
		var stream events
		for j, n := range h {
			for range n {
				stream = append(stream, event{id: coeff, gap: byte(j >> 2), val: uint16(j >> 1 & 1), flags: byte(j & 1)})
			}
		}
		var w writer
		w.compactHeader(nil, []events{stream})
		sum := 0.
		for j, n := range h {
			if n > 0 {
				sum += float64(n) * (8 - math.Log2(float64(w.rows[0].freq[j])))
			}
		}
		return sum
	}
	for _, h := range [][8]int{{}, {50, 20, 6, 1, 20, 10, 10, 2}, {1, 5, 0, 0, 1, 12, 0, 109}} {
		var got [8]float32
		symbolPrices(&got, h)
		n := 0
		for _, x := range h {
			n += x
		}
		base := cost(h)
		for j, x := range got {
			more := h
			more[j]++
			want := (64 + float64(n)*(cost(more)-base)) / float64(n+16)
			if !(math.Abs(float64(x)-want) < 1e-5) {
				t.Fatal(h, j, x, want)
			}
		}
	}
}

func TestTailPriors(t *testing.T) {
	for _, id := range []int{1300, 1300 + 111*16, 3200, 3200 + 111*16} {
		var got [64]float32
		tailPrices(&got, &[64]int{}, id)
		for v := 1; v <= 63; v++ {
			w := writer{prob: initial}
			w.mag(id, v, 1)
			want := 0.
			for _, o := range w.ops {
				want += float64(o.shift)
				if o.freq > 0 {
					want -= math.Log2(float64(o.freq))
				}
			}
			if !(math.Abs(float64(got[v])-want) < 1e-5) {
				t.Fatal(id, v, got[v], want)
			}
		}
	}
}
