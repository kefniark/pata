package pata

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"testing"
	"testing/iotest"
)

// Exercise a full group followed by a partial group.
func fixtureStream(t testing.TB) []byte {
	t.Helper()
	const frameSize = 64 * 50 * 3 / 2
	raw := make([]byte, frameSize*48)
	for i := range raw {
		j := i % frameSize
		raw[i] = byte((j*5 ^ j/64*31) + i/frameSize*7)
	}
	var stream bytes.Buffer
	if err := Encode(&stream, bytes.NewReader(raw), 64, 50); err != nil {
		t.Fatal(err)
	}
	return stream.Bytes()
}

func firstGroup(t testing.TB) []byte {
	data := fixtureStream(t)
	size, err := GroupSize(data)
	if err != nil {
		t.Fatal(err)
	}
	return data[:size:size]
}

func player(t testing.TB, n int) *Decoder {
	t.Helper()
	d, err := New(n)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

func checkDigest(t *testing.T, d *Decoder, buf []byte, size int, want string) {
	t.Helper()
	h := sha256.New()
	frames, bytes := 0, 0
	for len(buf) != 0 {
		n, err := GroupSize(buf)
		if err != nil || n > len(buf) {
			t.Fatal("bad size", err)
		}
		err = d.DecodeGroup(buf[:n], func(i int, v Frame) error {
			if i != frames%DefaultGroupFrames || len(v.Y) != v.Width*v.Height || len(v.U) != len(v.Y)/4 || len(v.V) != len(v.U) {
				return fmt.Errorf("bad frame %d", i)
			}
			h.Write(v.Y)
			h.Write(v.U)
			h.Write(v.V)
			bytes += len(v.Y) + len(v.U) + len(v.V)
			frames++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		buf = buf[n:]
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want || frames != 48 || bytes != size {
		t.Fatalf("got %s, %d frames, %d bytes", got, frames, bytes)
	}
}

func TestFixture(t *testing.T) {
	const digest = "4b449b8311a4476946110a945fc5698f274738dea3cc9094080e041b5184a166"
	data := fixtureStream(t)
	invalid := bytes.Clone(data)
	invalid[4]++ // Unsupported video version.
	if _, err := GroupSize(invalid); err != ErrInvalid {
		t.Fatal("accepted unknown version")
	}
	if string(data[:6]) != "PATA\x01\x00" {
		t.Fatal("format version")
	}
	for workers := 1; workers <= 4; workers++ {
		d := player(t, workers)
		if d.DecodeGroup(invalid, discard) != ErrInvalid {
			t.Fatal("accepted unknown version")
		}
		checkDigest(t, d, data, 64*50*3/2*48, digest)
	}
}

func discard(int, Frame) error { return nil }

func TestInvalidAndReuse(t *testing.T) {
	for _, n := range []int{-1, 0, 5} {
		if _, e := New(n); e != ErrWorkers {
			t.Fatal(n, e)
		}
	}
	valid := firstGroup(t)
	for n := 1; n <= maxBands; n++ {
		d := player(t, n)
		bad := [][]byte{nil, valid[:15], valid[:len(valid)-1], append(bytes.Clone(valid), 0)}
		for _, i := range []int{0, 5, 6, 7, 9, 11, HeaderSize + selectorBytes + 3} {
			b := bytes.Clone(valid)
			b[i] ^= 255
			bad = append(bad, b)
		}
		// Truncate each band in turn while preserving a valid header.
		// Both the caller and a pool worker can encounter the short stream.
		off := HeaderSize + selectorBytes
		for range maxBands {
			next := off + 4 + int(binary.LittleEndian.Uint32(valid[off:]))
			b := append(bytes.Clone(valid[:off+12]), valid[next:]...)
			binary.LittleEndian.PutUint32(b[12:], uint32(len(b)))
			binary.LittleEndian.PutUint32(b[off:], 8)
			bad = append(bad, b)
			off = next
		}
		for i, b := range bad {
			if e := d.DecodeGroup(b, discard); e != ErrInvalid {
				t.Fatalf("case %d: %v", i, e)
			}
			for j := range d.bands {
				if d.bands[j].data != nil {
					t.Fatalf("case %d retained compressed input in band %d", i, j)
				}
			}
		}
		if d.DecodeGroup(valid, nil) != ErrInvalid {
			t.Fatal("nil callback")
		}
		if err := d.DecodeGroup(valid, discard); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStopAndClose(t *testing.T) {
	b := firstGroup(t)
	for n := 1; n <= maxBands; n++ {
		d := player(t, n)
		stop := errors.New("stop")
		seen := 0
		err := d.DecodeGroup(b, func(i int, f Frame) error {
			if d.DecodeGroup(b, discard) != ErrBusy || d.Close() != ErrBusy {
				t.Fatal("reentry")
			}
			seen++
			if i == 3 {
				return stop
			}
			return nil
		})
		if err != stop || seen != 4 {
			t.Fatal(err, seen)
		}
		func() {
			defer func() {
				if recover() != stop {
					t.Fatal("callback panic lost")
				}
			}()
			d.DecodeGroup(b, func(int, Frame) error { panic(stop) })
		}()
		if err := d.DecodeGroup(b, discard); err != nil {
			t.Fatal(err)
		}
		// The player's cleanup calls Close again, checking idempotence.
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
		if err := d.DecodeGroup(b, discard); err != ErrClosed {
			t.Fatalf("decode after close returned %v", err)
		}
	}
}

func TestKernels(t *testing.T) {
	const w = 23
	r := rand.New(rand.NewPCG(227, 991))
	var src, a, b [w*18 + planeGuard]byte
	for i := range src {
		src[i] = byte(r.Uint32())
		a[i] = byte(r.Uint32())
		b[i] = byte(r.Uint32())
	}
	for _, n := range []int{8, 16} {
		for mask := 0; mask < 32; mask++ {
			x, y := src, src
			past := reference{a[1:], mask & 1, (mask >> 1 & 1) * w}
			future := reference{b[1:], mask >> 2 & 1, (mask >> 3 & 1) * w}
			blend := mask&16 != 0
			predictGo(x[1:], past.pixels, future.pixels, w, n, past.dx, past.dy, future.dx, future.dy, blend)
			predictPixels(y[1:], w, n, past, future, blend)
			if x != y {
				t.Fatal("prediction", n, mask)
			}
		}
	}
	for j := 0; j < 256; j++ {
		var c refBlock
		for i := range c {
			c[i] = int16(r.IntN(191) - 95)
		}
		q := 1 + r.IntN(83)
		var single block
		for i, v := range c {
			single[i/8][i%8] = float32(int(v) * q)
		}
		x, y := src, src
		add8Go(x[1:], w, q, &c, j%2 == 0)
		add8(y[1:], w, &single, j%2 == 0)
		if x != y {
			t.Fatal("8x8", j)
		}
	}
}

func BenchmarkDecode(b *testing.B) {
	group := firstGroup(b)
	for n := 1; n <= maxBands; n++ {
		b.Run(fmt.Sprintf("workers%d", n), func(b *testing.B) {
			d := player(b, n)
			if err := d.DecodeGroup(group, discard); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := d.DecodeGroup(group, discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestInvalidBandLengths(t *testing.T) {
	d := player(t, 4)
	data := firstGroup(t)
	for off, i := HeaderSize+selectorBytes, 0; i < 4; i++ {
		for _, size := range []uint32{0, 7, uint32(len(data)), ^uint32(0)} {
			bad := bytes.Clone(data)
			binary.LittleEndian.PutUint32(bad[off:], size)
			if d.DecodeGroup(bad, discard) != ErrInvalid {
				t.Fatal(i, size)
			}
		}
		off += 4 + int(binary.LittleEndian.Uint32(data[off:]))
	}
	if d.DecodeGroup(data, discard) != nil {
		t.Fatal("reuse failed")
	}
}

const testWidth, testHeight = 16, 50
const testFrame = testWidth * testHeight * 3 / 2

func framesForTest(count int) []byte {
	raw := make([]byte, count*testFrame)
	for i := range raw {
		raw[i] = byte(24 + (i/testFrame*41)%208)
	}
	return raw
}

// The solid luma levels are far enough apart to distinguish adjacent
// frames after quantization, including the two leaves sharing one buffer.
func checkFrames(t *testing.T, d *Decoder, data, raw []byte, groups ...int) {
	t.Helper()
	offset := 0
	for _, want := range groups {
		n, err := GroupSize(data)
		if err != nil || n > len(data) {
			t.Fatal("missing group", err)
		}
		seen := 0
		err = d.DecodeGroup(data[:n], func(i int, v Frame) error {
			if i != seen || i >= want || offset >= len(raw) {
				t.Fatalf("extra or misordered frame %d of %d", i, want)
			}
			if v.Width != testWidth || v.Height != testHeight {
				t.Fatal("dimensions")
			}
			for _, plane := range [][]byte{v.Y, v.U, v.V} {
				for _, pixel := range plane {
					if abs(int(pixel)-int(raw[offset])) > 4 {
						t.Fatalf("wrong image at frame %d of %d: got %d, want about %d", i, want, pixel, raw[offset])
					}
				}
			}
			seen++
			offset += testFrame
			return nil
		})
		if err != nil || seen != want {
			t.Fatalf("got %d of %d frames: %v", seen, want, err)
		}
		data = data[n:]
	}
	if len(data) != 0 || offset != len(raw) {
		t.Fatal("unconsumed data")
	}
}

func TestEveryGroupLength(t *testing.T) {
	single, pool := player(t, 1), player(t, 4)
	for n := 1; n <= MaxGroupFrames; n++ {
		raw := framesForTest(n)
		packet, err := EncodeGroup(raw, testWidth, testHeight)
		if err != nil {
			t.Fatal(n, err)
		}
		checkFrames(t, single, packet, raw, n)
		checkFrames(t, pool, packet, raw, n)
		if int(packet[7]) != n {
			t.Fatal("incorrect group length")
		}
	}
	for _, n := range []int{0, testFrame - 1, testFrame + 1, testFrame * (MaxGroupFrames + 1)} {
		if _, err := EncodeGroup(make([]byte, n), testWidth, testHeight); err != ErrInvalid {
			t.Fatal(n, err)
		}
	}
}

func TestStreamLength(t *testing.T) {
	d := player(t, 4)
	for _, count := range []int{0, 1, 15, 23, 24, 25, 29, 30, 31, 47, 48, 49, 59, 60, 61, 130} {
		raw := framesForTest(count)
		var encoded bytes.Buffer
		err := Encode(&encoded, iotest.HalfReader(bytes.NewReader(raw)), testWidth, testHeight)
		if err != nil {
			t.Fatal(count, err)
		}
		var groups []int
		for n := count; n > 0; n -= DefaultGroupFrames {
			groups = append(groups, min(n, DefaultGroupFrames))
		}
		checkFrames(t, d, encoded.Bytes(), raw, groups...)
	}
}

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestStreamErrors(t *testing.T) {
	for _, count := range []int{1, DefaultGroupFrames + 1} {
		raw := framesForTest(count)
		if err := Encode(io.Discard, bytes.NewReader(raw[:len(raw)-1]), testWidth, testHeight); err != io.ErrUnexpectedEOF {
			t.Fatal(err)
		}
	}
	if err := Encode(shortWriter{}, bytes.NewReader(framesForTest(1)), testWidth, testHeight); err != io.ErrShortWrite {
		t.Fatal(err)
	}
	stop := errors.New("read failed")
	if err := Encode(io.Discard, iotest.ErrReader(stop), testWidth, testHeight); err != stop {
		t.Fatal(err)
	}
}

func TestInconsistentFrameCount(t *testing.T) {
	d := player(t, 1)
	raw := framesForTest(15)
	data, err := EncodeGroup(raw, testWidth, testHeight)
	if err != nil {
		t.Fatal(err)
	}
	for _, count := range []byte{0, 1, 14, 16, 30, 32, 255} {
		bad := bytes.Clone(data)
		bad[7] = count
		if err := d.DecodeGroup(bad, discard); err != ErrInvalid {
			t.Fatal(count, err)
		}
	}
	checkFrames(t, d, data, raw, 15)
}
