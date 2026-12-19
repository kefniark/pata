//go:build linux

// Poll a resident clip at a fixed cadence. No rendering or input I/O is timed.
package main

import (
	"crypto/sha256"
	"fmt"
	"io"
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
	if len(os.Args) != 7 {
		panic("usage: poll direct|buffered workers hz game_ms frames clip.pata")
	}
	workers, hz, frames := number(os.Args[2]), number(os.Args[3]), number(os.Args[5])
	game := time.Duration(number(os.Args[4])) * time.Millisecond
	runtime.GOMAXPROCS(workers)
	data, err := os.ReadFile(os.Args[6])
	check(err)
	start := pata.NewPlayer
	switch os.Args[1] {
	case "buffered":
		start = pata.NewBufferedPlayer
	case "direct":
	default:
		panic("invalid mode")
	}
	// Check all pixels separately from the scheduling measurement.
	if hz == 0 {
		p, err := start(data, workers)
		check(err)
		h := sha256.New()
		count := 0
		for {
			ok, err := p.Poll(func(f pata.Frame) {
				h.Write(f.Y)
				h.Write(f.U)
				h.Write(f.V)
				h.Write(f.A)
			})
			if err == io.EOF {
				break
			}
			check(err)
			if ok {
				count++
			} else {
				runtime.Gosched()
			}
		}
		check(p.Close())
		if count != frames {
			panic("frame count")
		}
		fmt.Printf("%x\n", h.Sum(nil))
		return
	}
	// Keep every poll, including empty ticks. Write after the timed section.
	type sample struct {
		frame           int
		ready           bool
		wake, poll, end time.Duration
	}
	var samples []sample
	trace := os.Getenv("PATA_TRACE")
	if trace != "" {
		samples = make([]sample, 0, 2*frames)
	}
	runtime.GC()
	cpu, _ := usage()
	begin := time.Now()
	p, err := start(data, workers)
	check(err)
	upload := func(pata.Frame) {}
	for {
		ok, err := p.Poll(upload)
		check(err)
		if ok {
			break
		}
		time.Sleep(100 * time.Microsecond)
	}
	first := time.Now()
	var repeats, boundary, late, missed int
	var longest, worst time.Duration
	for tick, shown := 1, 1; shown < frames; tick++ {
		if game != 0 {
			until := time.Now().Add(game)
			for time.Now().Before(until) {
			}
		}
		due := first.Add(time.Duration(tick) * time.Second / time.Duration(hz))
		time.Sleep(time.Until(due))
		now := time.Now()
		delay := now.Sub(due)
		worst = max(worst, delay)
		if delay >= time.Second/time.Duration(hz) {
			late++
		}
		ok, err := p.Poll(upload)
		done := time.Now()
		longest = max(longest, done.Sub(now))
		if trace != "" {
			samples = append(samples, sample{shown, ok, delay, done.Sub(now), done.Sub(first)})
		}
		check(err)
		if !ok || delay >= time.Second/time.Duration(hz) {
			missed++
		}
		if ok {
			shown++
		} else {
			repeats++
			if shown%pata.DefaultGroupFrames < 2 {
				boundary++
			}
		}
	}
	check(p.Close())
	end, peak := usage()
	if trace != "" {
		file, err := os.Create(trace)
		check(err)
		for _, r := range samples {
			_, err = fmt.Fprintf(file, "%d,%t,%d,%d,%d\n", r.frame, r.ready, r.wake, r.poll, r.end)
			check(err)
		}
		check(file.Close())
	}
	fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d\n", first.Sub(begin), repeats, boundary, late, missed, longest, worst, end-cpu, peak)
}
