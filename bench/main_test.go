package main

import (
	"os"
	"testing"
	"time"

	"github.com/kefniark/pata/bench/internal/source"
)

func TestOfflineCorpus(t *testing.T) {
	t.Chdir("..")
	rows, err := source.Rows()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 23 {
		t.Fatal("unexpected number of cases", len(rows))
	}
	seen := map[string]bool{}
	var total int64
	for _, row := range rows {
		id := row[1]
		if seen[id] || seen[row[9]] {
			t.Fatal("duplicate", id)
		}
		seen[id], seen[row[9]] = true, true
		if _, err = os.Stat("bench/notices/" + id + ".txt"); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat("bench/samples/" + id + ".y4m.gz")
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
		data, w, h := read(row, "")
		if len(data) != w*h*72 {
			t.Fatal(id)
		}
	}
	t.Logf("%d bundled bytes", total)
}

func TestP99Millis(t *testing.T) {
	for count, want := range map[int]int{1: 1, 30: 30, 100: 99, 101: 100, 240: 238} {
		samples := make([]time.Duration, count)
		for i := range samples {
			samples[i] = time.Duration(count-i) * time.Millisecond
		}
		if got := p99Millis(samples); got != float64(want) {
			t.Errorf("p99 of %d samples = %v, want %d", count, got, want)
		}
	}
}
