// Command prepare regenerates the small Y4M inputs or exports verified native slices.
package main

import (
	"bytes"
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/kefniark/pata/bench/internal/source"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	dir := flag.String("from", "", "directory of Y4M originals (default HTTP ranges)")
	out := flag.String("out", "bench/runs", "generated sample directory")
	name := flag.String("only", "", "one exact source stem")
	hd := flag.Bool("native", false, "also write raw 48-frame HD slices")
	flag.Parse()
	rows, err := source.Rows()
	check(err)
	check(os.MkdirAll(*out, 0755))
	n := 0
	for _, row := range rows {
		if *name != "" && row[1] != *name {
			continue
		}
		path := filepath.Join(*out, row[1])
		var raw bytes.Buffer
		var dest io.Writer = io.Discard
		if *hd {
			dest = &raw
		}
		data, err := source.Fetch(*dir, row, dest)
		check(err)
		if *hd {
			check(os.WriteFile(path+".yuv", raw.Bytes(), 0644))
		}
		check(os.WriteFile(path+".y4m.gz", data, 0644))
		n++
	}
	if n == 0 {
		log.Fatal("unknown input")
	}
}
