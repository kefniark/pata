package pata

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"
)

// Measure only the work needed to reach the first two display callbacks.
// Run on verified opaque HD packets with the benchmark overlay.
func TestGroupStart(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("PATA_PACKET"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	runtime.GC()
	for pass := range 4 {
		for rest, group := data, 0; len(rest) > 0; group++ {
			size, err := GroupSize(rest)
			if err != nil || size > len(rest) {
				t.Fatal("invalid group size")
			}
			var jobs [MaxGroupFrames]scheduled
			start := time.Now()
			q, _, count, alpha := d.open(rest[:size])
			d.plan(q, count, &jobs)
			plan := time.Now()
			d.decode(jobs[0].job)
			key := time.Now()
			for i := 1; i < min(4, count); i++ {
				d.decode(jobs[i].job)
			}
			next := time.Now()
			if len(alpha) != 0 {
				t.Fatal("expected opaque video")
			}
			fmt.Printf("%d,%d,%d,%d,%d,%d\n", pass, group, count, plan.Sub(start), key.Sub(plan), next.Sub(key))
			rest = rest[size:]
		}
	}
}
