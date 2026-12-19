package pata

import (
	"bytes"
	"io"
	"math/rand/v2"
	"runtime"
	"testing"
	"time"
)

func nextFrame(t *testing.T, p *Player, use func(Frame)) error {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ok, err := p.Poll(use)
		if err != nil || ok {
			return err
		}
		if time.Now().After(deadline) {
			t.Fatal("player stalled")
		}
		runtime.Gosched()
	}
}

func playerFixture(t *testing.T) []byte {
	t.Helper()
	raw := make([]byte, 32*50*4*7)
	for i := range raw {
		raw[i] = byte(i*7 + i/811)
	}
	a, err := EncodeGroupRGBA(raw, 32, 50)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EncodeGroup(raw[:16*18*3/2], 16, 18)
	if err != nil {
		t.Fatal(err)
	}
	return append(a, b...)
}

func TestFrames(t *testing.T) {
	t.Run("direct", func(t *testing.T) { checkPlayerFrames(t, NewPlayer) })
	t.Run("buffered", func(t *testing.T) { checkPlayerFrames(t, NewBufferedPlayer) })
}

func checkPlayerFrames(t *testing.T, start func([]byte, int) (*Player, error)) {
	data := playerFixture(t)
	d, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var want []Frame
	for rest := data; len(rest) > 0; {
		n, err := GroupSize(rest)
		if err != nil {
			t.Fatal(err)
		}
		err = d.DecodeGroup(rest[:n], func(_ int, f Frame) error {
			f.Y, f.U, f.V, f.A = bytes.Clone(f.Y), bytes.Clone(f.U), bytes.Clone(f.V), bytes.Clone(f.A)
			want = append(want, f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		rest = rest[n:]
	}
	for _, n := range []int{1, 4} {
		p, err := start(data, n)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		for i, w := range want {
			err = nextFrame(t, p, func(f Frame) {
				if f.Width != w.Width || f.Height != w.Height || !bytes.Equal(f.Y, w.Y) || !bytes.Equal(f.U, w.U) || !bytes.Equal(f.V, w.V) || !bytes.Equal(f.A, w.A) {
					t.Fatalf("worker count %d, wrong frame %d", n, i)
				}
				if _, err := p.Poll(nil); err != ErrBusy || p.Close() != ErrBusy {
					t.Fatal("reentrant access")
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := nextFrame(t, p, func(Frame) {}); err != io.EOF {
			t.Fatalf("end: %v", err)
		}
	}
}

func TestPlayerStop(t *testing.T) {
	t.Run("direct", func(t *testing.T) { checkPlayerStop(t, NewPlayer) })
	t.Run("buffered", func(t *testing.T) { checkPlayerStop(t, NewBufferedPlayer) })
}

func checkPlayerStop(t *testing.T, start func([]byte, int) (*Player, error)) {
	noop := func(Frame) {}
	if _, err := start(nil, 0); err != ErrWorkers {
		t.Fatal(err)
	}
	// An idle producer must never make the caller wait.
	idle := Player{release: make(chan struct{})}
	if ok, err := idle.Poll(noop); ok || err != nil {
		t.Fatal(ok, err)
	}
	data := playerFixture(t)
	for _, cut := range []int{1, HeaderSize} {
		p, err := start(data[:cut], 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := nextFrame(t, p, noop); err != ErrInvalid {
			t.Fatal(err)
		}
		p.Close()
	}
	for take := range 2 {
		p, err := start(data, 4)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Poll(nil); err != ErrInvalid {
			t.Fatal(err)
		}
		if take == 1 {
			func() {
				defer func() {
					if recover() != "upload" {
						t.Fatal("missing panic")
					}
				}()
				nextFrame(t, p, func(Frame) { panic("upload") })
			}()
			if err := nextFrame(t, p, noop); err != nil {
				t.Fatal(err)
			}
		}
		for attempt := range 2 {
			if err := p.Close(); err != nil {
				t.Fatalf("Close call %d: %v", attempt+1, err)
			}
		}
		if _, err := p.Poll(noop); err != ErrClosed {
			t.Fatal(err)
		}
	}
}

func TestBufferedShortClip(t *testing.T) {
	packet, err := EncodeGroup(make([]byte, 16*16*3/2), 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		data   []byte
		frames int
		end    error
	}{
		{nil, 0, io.EOF},
		{packet, 1, io.EOF},
		{append(bytes.Clone(packet), 0), 1, ErrInvalid},
		{bytes.Repeat(packet, 2), 2, io.EOF},
		{bytes.Repeat(packet, 5), 5, io.EOF},
	} {
		p, err := NewBufferedPlayer(tc.data, 1)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		for range tc.frames {
			if err := nextFrame(t, p, func(Frame) {}); err != nil {
				t.Fatal(err)
			}
		}
		if err := nextFrame(t, p, func(Frame) {}); err != tc.end {
			t.Fatalf("after %d frames got %v, want %v", tc.frames, err, tc.end)
		}
	}
}

func TestBufferedBackpressure(t *testing.T) {
	p, err := NewBufferedPlayer(playerFixture(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	deadline := time.Now().Add(5 * time.Second)
	for len(p.ready) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("queue did not fill")
		}
		runtime.Gosched()
	}
	// Closing a full queue must join the producer without requiring a poll.
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
}

// The decoder can reuse its alpha plane between callbacks. The first
// slot must be independent of the second even when Poll runs immediately.
func TestBufferedHandoff(t *testing.T) {
	p := &Player{ready: make(chan Frame, 2), release: make(chan struct{}, 2)}
	b := buffer{player: p}
	pixel := []byte{11}
	frame := Frame{Y: []byte{11}, A: pixel}
	if err := b.offer(0, frame); err != nil {
		t.Fatal(err)
	}
	if ok, err := p.Poll(func(Frame) {}); ok || err != nil {
		t.Fatalf("before second frame got %v, %v", ok, err)
	}
	frame.Y = []byte{22}
	pixel[0] = 22
	done := make(chan error, 1)
	go func() { done <- b.offer(1, frame) }()
	for _, want := range []byte{11, 22} {
		err := nextFrame(t, p, func(f Frame) {
			if f.Y[0] != want || f.A[0] != want {
				t.Errorf("got Y=%d A=%d, want %d", f.Y[0], f.A[0], want)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// Snapshot with the synchronous decoder, then read each issued frame
// again after two more callbacks. Exercise every group tail, reuse
// across group boundaries, and consecutive changes of padded size.
func TestPictureLifetime(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 19))
	sync, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	defer sync.Close()
	var data []byte
	var want []Frame
	appendGroup := func(n, w, h int, alpha bool) {
		raw := make([]byte, w*h*n*4)
		for i := range raw {
			raw[i] = byte(rng.Uint32())
		}
		var packet []byte
		var err error
		if alpha {
			packet, err = EncodeGroupRGBA(raw, w, h)
		} else {
			packet, err = EncodeGroup(raw[:w*h*n*3/2], w, h)
		}
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, packet...)
		err = sync.DecodeGroup(packet, func(_ int, f Frame) error {
			f.Y, f.U, f.V, f.A = bytes.Clone(f.Y), bytes.Clone(f.U), bytes.Clone(f.V), bytes.Clone(f.A)
			want = append(want, f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for n := 1; n <= MaxGroupFrames; n++ {
		appendGroup(n, 32, 18, n%2 == 0)
	}
	for _, n := range []int{1, 1, 2, 1, 3, 1, 5, 2} {
		appendGroup(n, 32, 18, true)
	}
	appendGroup(8, 48, 66, true)
	appendGroup(1, 16, 2, false)
	appendGroup(6, 32, 18, true)

	check := func(i int, got Frame, alpha bool) {
		t.Helper()
		w := want[i]
		if got.Width != w.Width || got.Height != w.Height || !bytes.Equal(got.Y, w.Y) ||
			!bytes.Equal(got.U, w.U) || !bytes.Equal(got.V, w.V) || (alpha && !bytes.Equal(got.A, w.A)) {
			t.Fatalf("wrong frame %d", i)
		}
	}
	for _, workers := range []int{1, 2, 4} {
		d, err := NewBufferedDecoder(workers)
		if err != nil {
			t.Fatal(err)
		}
		i := 0
		var held [2]Frame
		for rest := data; len(rest) > 0; {
			size, err := GroupSize(rest)
			if err != nil {
				t.Fatal(err)
			}
			err = d.DecodeGroup(rest[:size], func(_ int, f Frame) error {
				check(i, f, true)
				for j := max(0, i-2); j < i; j++ {
					check(j, held[j%2], false)
				}
				f.A = nil
				held[i%2] = f
				i++
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			rest = rest[size:]
		}
		if i != len(want) {
			t.Fatal(i)
		}
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}

		p, err := NewBufferedPlayer(data, workers)
		if err != nil {
			t.Fatal(err)
		}
		for i := range want {
			err = nextFrame(t, p, func(f Frame) {
				check(i, f, true)
				runtime.Gosched()
				check(i, f, true)
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if err = nextFrame(t, p, func(Frame) {}); err != io.EOF {
			t.Fatal(err)
		}
		if err = p.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBufferedSharesOnlyYUV(t *testing.T) {
	src := Frame{Y: []byte{1}, U: []byte{2}, V: []byte{3}, A: []byte{4}}
	var slot Frame
	snapshot(&slot, src)
	if &slot.Y[0] != &src.Y[0] || &slot.U[0] != &src.U[0] || &slot.V[0] != &src.V[0] {
		t.Fatal("buffered player copied a color plane")
	}
	src.A[0] = 5
	if slot.A[0] != 4 {
		t.Fatal("buffered alpha must be independent")
	}
	src.A = nil
	snapshot(&slot, src)
	if slot.A != nil {
		t.Fatal("opaque picture retained the previous mask")
	}
}
