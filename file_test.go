package pata

import (
	"bytes"
	"io"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestRawGroups(t *testing.T) {
	// Exercise explicit frame counts, a full file group and a short tail.
	counts := []int{24, DefaultGroupFrames, 1}
	var data []byte
	for _, frames := range counts {
		b, err := EncodeGroup(make([]byte, frames*16*16*3/2), 16, 16)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, b...)
	}
	groups := VideoGroups(data)
	for range 2 {
		i := 0
		for g, err := range groups {
			if err != nil {
				t.Fatal(err)
			}
			size, n, err := GroupInfo(g[:HeaderSize])
			if err != nil || size != len(g) || cap(g) != size || n != counts[i] {
				t.Fatalf("group %d: size %d, count %d, error %v", i, size, n, err)
			}
			i++
		}
		if i != len(counts) {
			t.Fatalf("read %d groups", i)
		}
	}
	for _, err := range VideoGroups(data[:len(data)-1]) {
		if err == ErrInvalid {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("accepted truncated group")
}

func TestStreamIndex(t *testing.T) {
	if _, err := NewReader(nil); err != ErrInvalidFile {
		t.Fatal(err)
	}
	const count = DefaultGroupFrames + 1
	body, err := os.CreateTemp(t.TempDir(), "body")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	m := Muxer{Rate: Rate{30000, 1001}, Body: body}
	var file, raw bytes.Buffer
	err = Encode(io.MultiWriter(&m, &raw), bytes.NewReader(make([]byte, 16*16*3/2*count)), 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Finish(&file); err != nil {
		t.Fatal(err)
	}
	input := bytes.NewReader(file.Bytes())
	r, err := NewReader(input)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rate != m.Rate || r.Frames != count || r.HasAudio || input.Len() != raw.Len() {
		t.Fatal("wrong metadata or eager read of video data")
	}
	for group, err := range VideoGroups(raw.Bytes()) {
		if err != nil {
			t.Fatal(err)
		}
		got, audio, err := r.Next()
		if err != nil || len(audio) != 0 || !bytes.Equal(group, got) {
			t.Fatal("group mismatch", err)
		}
	}
	if _, _, err := r.Next(); err != io.EOF {
		t.Fatal(err)
	}
}

func TestClock(t *testing.T) {
	for _, r := range []Rate{{24, 1}, {30, 1}, {60, 1}, {24000, 1001}, {30000, 1001}, {60000, 1001}, {59, 1}, {128, 1}, {1000000, 999999}} {
		for i := range 20000 {
			frame := 1 + i*1500
			s := r.Sample(frame)
			if r.Frame(s) != frame || r.Frame(s-1) != frame-1 {
				t.Fatalf("%v at %d", r, frame)
			}
		}
	}
}

func TestPlayback(t *testing.T) {
	r := Rate{60000, 1001}
	const total = 54 // The final group contains 24 frames.
	pcm := make([]byte, 4*(r.Sample(total)-100))
	for i := range pcm {
		pcm[i] = byte(i * 17)
	}
	body, err := os.CreateTemp(t.TempDir(), "body")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	m := Muxer{Rate: r, Body: body, PCM: bytes.NewReader(pcm)}
	var file, video bytes.Buffer
	if err = Encode(io.MultiWriter(&m, &video), bytes.NewReader(make([]byte, 16*16*3/2*total)), 16, 16); err != nil {
		t.Fatal(err)
	}
	if err = m.Finish(&file); err != nil {
		t.Fatal(err)
	}
	data := file.Bytes()
	checkVideoTrack(t, data, total)
	c, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(c.VideoReader())
	if err != nil || !bytes.Equal(raw, video.Bytes()) || c.Samples() != 43243 || c.Frames() != total {
		t.Fatal("duration or video", err, c.Samples())
	}
	a, _ := c.AudioAt(0)
	all := make([]int16, 2*c.Samples())
	if n := a.Read(all); n != len(all) || a.Read(all) != 0 {
		t.Fatal("audio length", n)
	}
	for _, sample := range []int64{0, 1, r.Sample(30) - 1, r.Sample(30), c.Samples() - 1, c.Samples()} {
		a, err = c.AudioAt(sample)
		if err != nil {
			t.Fatal(err)
		}
		var out [101]int16
		n := a.Read(out[:])
		if n != min(100, len(all)-2*int(sample)) || !slices.Equal(out[:n], all[2*int(sample):2*int(sample)+n]) {
			t.Fatal("audio seek", sample)
		}
	}
	v, err := c.VideoAt(r.Sample(28), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	for _, target := range []int{28, 30, 51, 53} {
		pos := r.Sample(target)
		deadline := time.Now().Add(3 * time.Second)
		for {
			shown, err := v.Poll(pos, func(i int, f Frame) {
				if i != target || f.Width != 16 {
					t.Fatal("video seek", i)
				}
			})
			if err != nil || time.Now().After(deadline) {
				t.Fatal("poll", err)
			}
			if shown {
				break
			}
			runtime.Gosched()
		}
		if ok, err := v.Poll(pos, func(int, Frame) {}); ok || err != nil {
			t.Fatal("duplicate", err)
		}
	}
	if _, err = v.Poll(c.Samples(), func(int, Frame) {}); err != io.EOF {
		t.Fatal(err)
	}
	for _, n := range []int{0, 15, 16, 47, len(data) - 1} {
		if _, err = Open(data[:n]); err == nil {
			t.Fatal("accepted truncation", n)
		}
	}
	for _, i := range []int{0, 7, 11, 12, 16, 24, 28, 32, 48, 52} {
		bad := bytes.Clone(data)
		bad[i] ^= 0x80
		if _, err = Open(bad); err == nil {
			t.Fatal("accepted corruption", i)
		}
	}
}

func TestSilentFile(t *testing.T) {
	body, err := os.CreateTemp(t.TempDir(), "silent")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	var file, video bytes.Buffer
	m := Muxer{Rate: Rate{30, 1}, Body: body}
	const frames = 31
	if err := Encode(io.MultiWriter(&m, &video), bytes.NewReader(make([]byte, 16*16*3/2*frames)), 16, 16); err != nil {
		t.Fatal(err)
	}
	if err := m.Finish(&file); err != nil {
		t.Fatal(err)
	}
	if file.Len() != video.Len()+fileHeaderSize+2*indexEntrySize {
		t.Fatal("unexpected silent payload")
	}
	c, err := Open(file.Bytes())
	if err != nil || c.HasAudio() || c.Samples() != 49600 {
		t.Fatal("silent timeline", err)
	}
	if _, err := c.AudioAt(0); err != ErrNoAudio {
		t.Fatal(err)
	}
	checkVideoTrack(t, file.Bytes(), frames)
	bad := bytes.Clone(file.Bytes())
	le.PutUint32(bad[fileHeaderSize+indexEntrySize+8:], 1)
	if _, err := Open(bad); err == nil {
		t.Fatal("accepted partial soundtrack")
	}
}

func checkVideoTrack(t *testing.T, data []byte, want int) {
	t.Helper()
	for _, start := range []func([]byte, int) (*Player, error){NewPlayer, NewBufferedPlayer} {
		p, err := start(data, 2)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		deadline := time.Now().Add(3 * time.Second)
		count := 0
		for {
			ok, err := p.Poll(func(Frame) { count++ })
			if err == io.EOF {
				break
			}
			if err != nil || time.Now().After(deadline) {
				t.Fatal("video track", err)
			}
			if !ok {
				runtime.Gosched()
			}
		}
		if count != want {
			t.Fatalf("got %d pictures, want %d", count, want)
		}
	}
}
