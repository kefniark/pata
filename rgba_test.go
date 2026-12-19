package pata

import (
	"bytes"
	"encoding/binary"
	"io"
	"math/rand/v2"
	"testing"
)

// Compare the paired conversion with the scalar BT.601 equations.
func TestRGBAConversion(t *testing.T) {
	const w, h = 48, 18
	const n = w * h
	f := Frame{Width: w, Height: h, Y: make([]byte, n), U: make([]byte, n/4), V: make([]byte, n/4)}
	r := rand.New(rand.NewPCG(1, 2))
	for _, p := range [][]byte{f.Y, f.U, f.V} {
		for i := range p {
			p[i] = byte(r.Uint32())
		}
	}
	mask := make([]byte, n)
	for i := range mask {
		mask[i] = byte(i)
	}
	clear(mask[:8])
	copy(mask[8:], bytes.Repeat([]byte{255}, 8))
	for _, alpha := range [][]byte{nil, mask} {
		f.A = alpha
		for _, premul := range []bool{true, false} {
			dst := bytes.Repeat([]byte{0xcd}, 4*n+1)
			if err := f.writeRGBA(dst, premul); err != nil {
				t.Fatal(err)
			}
			for i, y := range f.Y {
				j := i/w/2*(w/2) + i%w/2
				u, v := int(f.U[j])-128, int(f.V[j])-128
				a := 255
				if f.A != nil {
					a = int(f.A[i])
				}
				channel := func(delta int) byte {
					c := min(255, max(0, (298*(int(y)-16)+delta+128)>>8))
					if premul || a == 0 {
						c = (c*a + 127) / 255
					}
					return byte(c)
				}
				want := [4]byte{channel(409 * v), channel(-100*u - 208*v), channel(516 * u), byte(a)}
				if got := [4]byte(dst[4*i:]); got != want {
					t.Fatalf("pixel %d premultiply=%v got %v want %v", i, premul, got, want)
				}
			}
			if dst[4*n] != 0xcd {
				t.Fatal("wrote past the output frame")
			}
		}
	}
}

func BenchmarkPremultipliedRGBA(b *testing.B) {
	const w, h = 1920, 1080
	const n = w * h
	f := Frame{Width: w, Height: h, Y: make([]byte, n), U: make([]byte, n/4), V: make([]byte, n/4)}
	dst := make([]byte, 4*n)
	for _, name := range []string{"opaque", "partial"} {
		if name == "partial" {
			f.A = bytes.Repeat([]byte{127}, n)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := f.PremultipliedRGBA(dst); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func unpackMask(data, plane []byte) (err error) {
	defer catchInvalid(&err)
	require(len(readAlpha(data, plane)) == 0)
	return nil
}

func TestAlphaSpans(t *testing.T) {
	for op := byte(0); op <= 10; op++ {
		prev := make([]byte, alphaSpan)
		p := make([]byte, alphaSpan)
		for i := range p {
			switch op {
			case alphaSkip:
				p[i] = byte(i)
				prev[i] = p[i]
			case alphaFill:
				p[i] = 119
			case alphaMask:
				p[i] = 255 * byte(i%2)
			case alphaRaw:
				p[i] = byte(128 * i)
			default:
				p[i] = byte(16 - (i << (op - alphaRaw - 1)))
			}
		}
		data := appendAlpha(nil, p, prev)
		if data[0] != op {
			t.Fatalf("op %d encoded as %d", op, data[0])
		}
		for i := range data {
			if unpackMask(data[:i], bytes.Clone(prev)) != ErrInvalid {
				t.Fatalf("op %d accepted %d bytes", op, i)
			}
		}
		if err := unpackMask(data, prev); err != nil || !bytes.Equal(p, prev) {
			t.Fatalf("op %d: %v, %v", op, err, prev)
		}
	}
	for _, bad := range [][]byte{{0, 0, 0}, {1, 2, 0, 12}, {11}, {255}, {0, 1, 0, 1}} {
		if unpackMask(bad, make([]byte, alphaSpan)) != ErrInvalid {
			t.Errorf("accepted %v", bad)
		}
	}
	p := bytes.Repeat([]byte{143}, 1920*1088)
	prev := make([]byte, len(p))
	for _, want := range []int{4, 3} {
		data := appendAlpha(nil, p, prev)
		if len(data) != want || unpackMask(data, prev) != nil || !bytes.Equal(p, prev) {
			t.Fatal("long run")
		}
	}
}

func TestAlphaStream(t *testing.T) {
	const w, h = 16, 50
	const n = w * h
	const frames = 2*DefaultGroupFrames + 1
	src := make([]byte, frames*n*4)
	for i := range frames {
		for j := range n {
			a := byte(255)
			switch {
			case i < DefaultGroupFrames:
				a = byte(j + i)
			case i == frames-1:
				a = 0
			}
			copy(src[(i*n+j)*4:], []byte{240, 168, 8, a})
		}
	}
	var buf bytes.Buffer
	if err := EncodeRGBA(&buf, bytes.NewReader(src), w, h); err != nil {
		t.Fatal(err)
	}
	// Reusing entropy scratch must not carry state across opaque and transparent groups.
	packets := buf.Bytes()
	for first := 0; first < frames; first += DefaultGroupFrames {
		end := min(frames, first+DefaultGroupFrames)
		want, err := EncodeGroupRGBA(src[first*n*4:end*n*4], w, h)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(packets, want) {
			t.Fatalf("stream differs from independent group at frame %d", first)
		}
		packets = packets[len(want):]
	}
	if len(packets) != 0 {
		t.Fatal("trailing bytes in RGBA stream")
	}
	var expected bytes.Buffer
	for _, workers := range []int{1, 4} {
		d, err := New(workers)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		rgba, straight := make([]byte, n*4), make([]byte, n*4)
		var output bytes.Buffer
		for packet := buf.Bytes(); len(packet) > 0; {
			size, err := GroupSize(packet)
			if err != nil {
				t.Fatal(err)
			}
			err = d.DecodeGroup(packet[:size], func(i int, f Frame) error {
				opaque := count >= DefaultGroupFrames && count < 2*DefaultGroupFrames
				if i != count%DefaultGroupFrames || (f.A == nil) != opaque || (!opaque && (len(f.A) != n || cap(f.A) != n)) {
					t.Fatalf("unexpected frame %d", count)
				}
				if err := f.StraightRGBA(straight); err != nil {
					return err
				}
				if err := f.PremultipliedRGBA(rgba); err != nil {
					return err
				}
				for j := range n {
					a := src[(count*n+j)*4+3]
					if straight[4*j+3] != a || rgba[4*j+3] != a || !opaque && f.A[j] != a {
						t.Fatalf("alpha changed at frame %d pixel %d", count, j)
					}
					for c := range 3 {
						v := int(straight[4*j+c])
						if int(rgba[4*j+c]) != (v*int(a)+127)/255 || a == 0 && v != 0 {
							t.Fatalf("bad RGB at %d, %d", count, j)
						}
					}
				}
				output.Write(rgba)
				count++
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			packet = packet[size:]
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		if count != frames {
			t.Fatalf("got %d frames", count)
		}
		if workers == 1 {
			expected = output
		} else if !bytes.Equal(expected.Bytes(), output.Bytes()) {
			t.Fatal("worker output mismatch")
		}
	}
}

func TestAlphaEdge(t *testing.T) {
	const w, h = 16, 16
	src := bytes.Repeat([]byte{255, 0, 0, 255}, w*h)
	yuv := make([]byte, w*h*3/2)
	if rgbaToYUV(src, yuv, make([]byte, w*h), w, h) {
		t.Fatal("opaque marked transparent")
	}
	want, err := EncodeGroup(yuv, w, h)
	if err != nil {
		t.Fatal(err)
	}
	opaque, err := EncodeGroupRGBA(src, w, h)
	if err != nil || !bytes.Equal(opaque, want) {
		t.Fatal("opaque encoding changed", err)
	}
	for i := 1; i < w*h; i += 2 {
		src[4*i+3] = 0
	}
	packet, err := EncodeGroupRGBA(src, w, h)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < w*h; i += 2 {
		copy(src[4*i:], []byte{0, 255, 255, 0})
	}
	got, err := EncodeGroupRGBA(src, w, h)
	if err != nil || !bytes.Equal(got, packet) {
		t.Fatal("hidden RGB affected encoding", err)
	}
	var d Decoder
	err = d.DecodeGroup(got, func(_ int, f Frame) error {
		out := make([]byte, len(src))
		if f.PremultipliedRGBA(out[:len(out)-1]) != ErrInvalid {
			t.Fatal("accepted short buffer")
		}
		if err := f.PremultipliedRGBA(out); err != nil {
			return err
		}
		for i := range w * h {
			for _, bg := range []int{0, 255} {
				for c := range 3 {
					v := int(out[4*i+c]) + bg*(255-int(out[4*i+3]))/255
					target := bg
					if i%2 == 0 {
						target = int(src[4*i+c])
					}
					if v-target > 12 || target-v > 12 {
						t.Fatalf("composite at %d on %d: got %d want %d", i, bg, v, target)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAlphaErrors(t *testing.T) {
	if err := EncodeRGBA(io.Discard, bytes.NewReader([]byte{0}), 16, 2); err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
	for _, n := range []int{0, 127, 129, 128 * (MaxGroupFrames + 1)} {
		if _, err := EncodeGroupRGBA(make([]byte, n), 16, 2); err != ErrInvalid {
			t.Fatal(n, err)
		}
	}
	good, err := EncodeGroupRGBA(make([]byte, 128), 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	var d Decoder
	emit := func(int, Frame) error { return nil }
	for _, bad := range [][]byte{bytes.Clone(good[:len(good)-1]), append(bytes.Clone(good), 0), bytes.Clone(good), bytes.Clone(good[:len(good)-3])} {
		if len(bad) == len(good) {
			bad[6] &^= alphaFlag
		}
		binary.LittleEndian.PutUint32(bad[12:], uint32(len(bad)))
		if err := d.DecodeGroup(bad, emit); err != ErrInvalid {
			t.Fatal("accepted invalid mask", err)
		}
		if err := d.DecodeGroup(good, emit); err != nil {
			t.Fatal("failed after bad mask", err)
		}
	}
}

func TestAlphaShortRuns(t *testing.T) {
	p := make([]byte, 32)
	p[2] = 191
	prev := make([]byte, 32)
	data := appendAlpha(nil, p, prev)
	if len(data) != 6 || unpackMask(data, prev) != nil || !bytes.Equal(p, prev) {
		t.Fatalf("short run encoding %v", data)
	}
	for _, bad := range [][]byte{{alphaShort}, {alphaShort, 12, alphaMask, 1, 2, 3, 4}, {alphaShort, 12, alphaShort + 31, 1}} {
		if unpackMask(bad, prev) != ErrInvalid {
			t.Fatalf("accepted %v", bad)
		}
	}
}
