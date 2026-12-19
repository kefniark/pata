package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/kefniark/pata"
)

// The input cadence belongs to the playback clock. It must never cause the
// encoder to drop, duplicate or resample a frame at a group boundary.
func TestY4MCadenceAndLength(t *testing.T) {
	for _, tc := range []struct {
		rate  string
		count int
	}{
		{"15:1", 1}, {"24000:1001", 29}, {"25:1", 30}, {"30000:1001", 31},
		{"30:1", 47}, {"50:1", 59}, {"60000:1001", 61}, {"60:1", 67},
	} {
		t.Run(tc.rate, func(t *testing.T) {
			raw, y4m := clip(tc.count)
			y4m = bytes.Replace(y4m, []byte("F30000:1001"), []byte("F"+tc.rate), 1)
			encoded := invoke(t, y4m, "encode", "-")
			if !bytes.Equal(encoded, invoke(t, raw, "encode", "--size", "16x18", "--fps", strings.ReplaceAll(tc.rate, ":", "/"), "-")) {
				t.Fatal("frame rate changed the encoded input")
			}
			c := openFile(t, encoded)
			if c.HasAudio() || fmt.Sprintf("%d:%d", c.Rate().Num, c.Rate().Den) != tc.rate || c.Frames() != tc.count {
				t.Fatal("wrong file timing")
			}
			encoded = groups(t, c)
			d, err := pata.New(1)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = d.Close() }()
			total := 0
			for len(encoded) > 0 {
				size, err := pata.GroupSize(encoded)
				if err != nil || size > len(encoded) {
					t.Fatal("bad packet", err)
				}
				seen := 0
				err = d.DecodeGroup(encoded[:size], func(_ int, _ pata.Frame) error { seen++; return nil })
				if err != nil || seen != min(30, tc.count-total) {
					t.Fatalf("group at frame %d yielded %d frames: %v", total, seen, err)
				}
				total += seen
				encoded = encoded[size:]
			}
			if total != tc.count {
				t.Fatalf("got %d frames, want %d", total, tc.count)
			}
		})
	}
}
