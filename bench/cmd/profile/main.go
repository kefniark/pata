// Sample one synchronous HD decoder worker. Read and warm all packets
// before starting the CPU profile. No playback, copying or rendering.
package main

import (
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"

	"github.com/kefniark/pata"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	runtime.GOMAXPROCS(1)
	passes, err := strconv.Atoi(os.Args[2])
	check(err)
	d, err := pata.New(1)
	check(err)
	defer d.Close()
	var groups [][]byte
	for _, name := range os.Args[3:] {
		data, err := os.ReadFile(name)
		check(err)
		for len(data) > 0 {
			n, err := pata.GroupSize(data)
			check(err)
			groups = append(groups, data[:n:n])
			data = data[n:]
		}
	}
	replay := func() {
		for _, g := range groups {
			check(d.DecodeGroup(g, func(int, pata.Frame) error { return nil }))
		}
	}
	replay()
	f, err := os.Create(os.Args[1])
	check(err)
	runtime.GC()
	check(pprof.StartCPUProfile(f))
	for range passes {
		replay()
	}
	pprof.StopCPUProfile()
	check(f.Close())
}
