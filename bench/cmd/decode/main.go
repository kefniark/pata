//go:build linux

// Time resident Pata groups through their display callbacks, excluding rendering.
package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/kefniark/pata"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func cpu() int64 {
	var r syscall.Rusage
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &r))
	return r.Utime.Nano() + r.Stime.Nano()
}

func main() {
	workers, err := strconv.Atoi(os.Args[1])
	check(err)
	runtime.GOMAXPROCS(workers)
	data, err := os.ReadFile(os.Args[2])
	check(err)
	d, err := pata.New(workers)
	check(err)
	defer d.Close()
	var packets [][]byte
	for len(data) > 0 {
		size, err := pata.GroupSize(data)
		check(err)
		packets = append(packets, data[:size])
		data = data[size:]
	}
	type sample struct {
		group, index int
		elapsed      int64
	}
	samples := make([]sample, 0, len(packets)*pata.MaxGroupFrames)
	var start time.Time
	var group int
	hash := sha256.New()
	warmup := true
	emit := func(i int, f pata.Frame) error {
		now := time.Now()
		samples = append(samples, sample{group, i, now.Sub(start).Nanoseconds()})
		if warmup {
			hash.Write(f.Y)
			hash.Write(f.U)
			hash.Write(f.V)
			hash.Write(f.A)
		}
		start = time.Now()
		return nil
	}
	runtime.GC()
	for pass := 0; pass <= 3; pass++ {
		warmup = pass == 0
		samples = samples[:0]
		work := cpu()
		for j, p := range packets {
			group = j
			start = time.Now()
			check(d.DecodeGroup(p, emit))
			samples[len(samples)-1].elapsed += time.Since(start).Nanoseconds()
		}
		work = cpu() - work
		if warmup {
			fmt.Printf("%x,%d\n", hash.Sum(nil), samples[0].elapsed)
			continue
		}
		fmt.Println(work)
		for _, x := range samples {
			fmt.Printf("%d,%d,%d\n", x.group, x.index, x.elapsed)
		}
	}
}
