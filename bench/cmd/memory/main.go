// Measure allocations from player construction through shutdown. Read the
// input first and do no hashing or rendering in the measured section.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/kefniark/pata"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	workers, err := strconv.Atoi(os.Args[1])
	check(err)
	runtime.GOMAXPROCS(workers)
	for _, name := range os.Args[2:] {
		data, err := os.ReadFile(name)
		check(err)
		var a, b runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&a)
		p, err := pata.NewBufferedPlayer(data, workers)
		check(err)
		frames := 0
		for {
			ok, err := p.Poll(func(pata.Frame) {})
			if err == io.EOF {
				break
			}
			check(err)
			if ok {
				frames++
			} else {
				runtime.Gosched()
			}
		}
		check(p.Close())
		runtime.ReadMemStats(&b)
		fmt.Printf("%s,%s,%d,%d,%d,%d\n", filepath.Base(os.Args[0]), filepath.Base(name), workers, frames, b.TotalAlloc-a.TotalAlloc, b.Mallocs-a.Mallocs)
	}
}
