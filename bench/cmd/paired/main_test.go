package main

import (
	"bytes"
	"os/exec"
	"testing"
)

func TestPlaneWeighting(t *testing.T) {
	var p point
	p.compare([]byte{1, 5, 4, 1, 2, 0}, []byte{2, 3, 4, 1, 5, 4})
	if p.YSSE != 5 || p.SSE != 30 {
		t.Fatalf("wrong SSE %+v", p)
	}
}

func TestPartialLastGroup(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("optional FFmpeg integration test")
	}
	const w, h = 64, 48
	frame := bytes.Repeat([]byte{128}, w*h*3/2)
	for i := range w * h {
		frame[i] = byte(32 + (i%w)*3)
	}
	groups := [][]byte{bytes.Repeat(frame, 30), frame}
	s := sample{Width: w, Height: h, Frames: 31}
	s.pataScore(groups, false)
	if s.Pata.Bytes <= 0 || s.Pata.SSE < s.Pata.YSSE {
		t.Fatal("bad Pata result")
	}
	for _, bf := range []int{0, 2} {
		p := s.reference(groups, bf, 8)
		if p.Bytes <= 0 || p.SSE < p.YSSE || p.Q != 8 || p.B != bf {
			t.Fatalf("bad MPEG result %+v", p)
		}
	}
}

func TestReview(t *testing.T) {
	raw := bytes.Repeat([]byte{128}, 16*16*3/2)
	s := sample{Width: 16, Height: 16, Frames: 1}
	s.pataScore([][]byte{raw}, true)
	if len(s.Packet) != 64 || len(s.Quality) != 1 || s.Quality[0] != [3]int64{0, 0, 1000000} {
		t.Fatalf("bad review sample %+v", s)
	}
}
