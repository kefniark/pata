//go:build linux

// Command measure measures one resident stream in a fresh process.
package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kefniark/pata"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func number(s string) int { v, e := strconv.Atoi(s); must(e); return v }

func anon() int {
	b, e := os.ReadFile("/proc/self/smaps_rollup")
	must(e)
	return number(strings.Fields(strings.Split(string(b), "\nAnonymous:")[1])[0])
}

func elapsed(t time.Time) float64 { return float64(time.Since(t)) / 1e6 }

func cpu() float64 {
	var u syscall.Rusage
	must(syscall.Getrusage(syscall.RUSAGE_SELF, &u))
	return float64(u.Utime.Nano()+u.Stime.Nano()) / 1e6
}

func main() {
	rgba := len(os.Args) == 7 && os.Args[6] == "--rgba"
	if len(os.Args) != 6 && !rgba {
		panic("usage: measure workers width height input.pata original.yuv [--rgba]")
	}
	t, w, h := number(os.Args[1]), number(os.Args[2]), number(os.Args[3])
	runtime.GOMAXPROCS(t)
	data, e := os.ReadFile(os.Args[4])
	must(e)
	file, e := os.Open(os.Args[5])
	must(e)
	info, e := file.Stat()
	must(e)
	if w < 16 || w > 1920 || w%16 != 0 || h < 2 || h > 1088 || h%2 != 0 {
		panic("invalid dimensions")
	}
	frameSize := int64(w * h * 3 / 2)
	if info.Size() == 0 || info.Size()%frameSize != 0 || int64(int(info.Size())) != info.Size() {
		panic("expected whole raw frames")
	}
	want := int(info.Size() / frameSize)
	ref, e := syscall.Mmap(int(file.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
	must(e)
	must(file.Close())
	defer syscall.Munmap(ref)
	var packets [][]byte
	for packet, err := range pata.VideoGroups(data) {
		must(err)
		packets = append(packets, packet)
	}
	runtime.GC()
	var sse int64
	pass, frames := -1, 0
	var groupStart int
	var first float64
	base := anon()
	peak := base
	// Count the caller's reusable output buffer in the RGBA memory delta.
	var dst []byte
	if rgba {
		dst = make([]byte, w*h*4)
	}
	var start time.Time
	output := func(i int, v pata.Frame) error {
		if rgba {
			must(v.PremultipliedRGBA(dst))
		}
		if frames == 0 {
			first = elapsed(start)
		}
		if frames >= want || i != frames-groupStart || v.Width != w || v.Height != h {
			panic("invalid frame")
		}
		if pass < 0 {
			peak = max(peak, anon())
			for _, plane := range [][]byte{v.Y, v.U, v.V} {
				raw := ref[:len(plane)]
				ref = ref[len(plane):]
				var sum int64
				for j, b := range plane {
					d := int64(b) - int64(raw[j])
					sum += d * d
				}
				sse += sum
			}
		}
		frames++
		return nil
	}
	start = time.Now()
	d, e := pata.New(t)
	must(e)
	defer d.Close()
	run := func() {
		for _, p := range packets {
			groupStart = frames
			must(d.DecodeGroup(p, output))
		}
	}
	for ; pass < 5; pass++ {
		frames = 0
		c := cpu()
		if pass >= 0 {
			start = time.Now()
		}
		run()
		dur := elapsed(start)
		work := cpu() - c
		if frames != want {
			panic(frames)
		}
		if pass < 0 {
			fmt.Printf("%d,%d,%.7f,%d", base, peak, first, sse)
		} else {
			fmt.Printf(",%.7f,%.7f,%.7f", dur/float64(frames), work/float64(frames), first)
		}
	}
	fmt.Println()
}
