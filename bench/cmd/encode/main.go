//go:build linux

// Measure a resident YUV stream. Hash the packet outside the timed region.
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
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

func number(s string) int {
	n, err := strconv.Atoi(s)
	check(err)
	return n
}

func usage() (int64, int64) {
	var r syscall.Rusage
	check(syscall.Getrusage(syscall.RUSAGE_SELF, &r))
	return r.Utime.Nano() + r.Stime.Nano(), r.Maxrss
}

func main() {
	if len(os.Args) != 5 {
		panic("usage: encode-time workers width height input.yuv")
	}
	n, w, h := number(os.Args[1]), number(os.Args[2]), number(os.Args[3])
	runtime.GOMAXPROCS(n)
	raw, err := os.ReadFile(os.Args[4])
	check(err)
	if profile := os.Getenv("PROFILE"); profile != "" {
		f, err := os.Create(profile)
		check(err)
		defer f.Close()
		check(pprof.StartCPUProfile(f))
		defer pprof.StopCPUProfile()
	}
	src := bytes.NewReader(raw)
	var out bytes.Buffer
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	startCPU, _ := usage()
	start := time.Now()
	check(pata.Encode(&out, src, w, h))
	wall := time.Since(start)
	cpu, peak := usage()
	runtime.ReadMemStats(&after)
	fmt.Printf("%d,%d,%d,%d,%d,%x\n", wall.Nanoseconds(), cpu-startCPU, peak, after.TotalAlloc-before.TotalAlloc, out.Len(), sha256.Sum256(out.Bytes()))
}
