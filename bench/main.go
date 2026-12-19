// Command bench measures Pata on fixed excerpts, offline by default.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/kefniark/pata"
	"github.com/kefniark/pata/bench/internal/source"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func require(ok bool, what string) {
	if !ok {
		log.Fatal(what)
	}
}
func num(s string) int     { n, e := strconv.Atoi(s); check(e); return n }
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func read(row []string, hd string) ([]byte, int, int) {
	id := row[1]
	if hd == "download" {
		var data bytes.Buffer
		data.Grow(num(row[5]) * num(row[6]) * 72)
		_, err := source.Fetch("", row, &data)
		check(err)
		return data.Bytes(), num(row[5]), num(row[6])
	}
	if hd != "" {
		data, e := os.ReadFile(filepath.Join(hd, id+".yuv"))
		check(e)
		require(hash(data) == row[8], "invalid native source "+id)
		return data, num(row[5]), num(row[6])
	}
	b, e := os.ReadFile("bench/samples/" + id + ".y4m.gz")
	check(e)

	z, e := gzip.NewReader(bytes.NewReader(b))
	check(e)
	defer z.Close()
	r := bufio.NewReader(z)
	line, e := r.ReadString('\n')
	check(e)
	require(line == "YUV4MPEG2 W320 H180 F"+row[7]+" Ip A1:1 C420jpeg\n", "bad header")
	const size = 320 * 180 * 3 / 2
	raw := make([]byte, 48*size)
	for i := range 48 {
		tag, e := r.ReadString('\n')
		check(e)
		require(tag == "FRAME\n", "invalid marker")
		_, e = io.ReadFull(r, raw[i*size:(i+1)*size])
		check(e)
	}
	_, e = r.ReadByte()
	require(e == io.EOF, "unexpected data or corrupt checksum")
	require(hash(raw) == row[9], "wrong pixels for "+id)
	return raw, 320, 180
}

func run(row []string, hd, save string, groupSize int) {
	id := row[1]
	raw, w, h := read(row, hd)
	frameSize := w * h * 3 / 2
	frames := len(raw) / frameSize
	var groups [][]byte
	size := 0
	for chunk := range slices.Chunk(raw, groupSize*frameSize) {
		data, err := pata.EncodeGroup(chunk, w, h)
		check(err)
		groups = append(groups, data)
		size += len(data)
	}
	if save != "" {
		check(os.WriteFile(filepath.Join(save, id+".pata"), bytes.Join(groups, nil), 0644))
		check(os.WriteFile(filepath.Join(save, id+".yuv"), raw, 0644))
	}
	var expected string
	for _, workers := range []int{1, 4} {
		runtime.GC()
		start := time.Now()
		d, e := pata.New(workers)
		check(e)
		var first time.Duration
		var sse int64
		offset := 0
		digest := sha256.New()
		for _, g := range groups {
			startByte := offset
			check(d.DecodeGroup(g, func(i int, v pata.Frame) error {
				if offset == 0 {
					first = time.Since(start)
				}
				require(v.Width == w && v.Height == h && i == (offset-startByte)/frameSize && offset < len(raw), "bad frame")
				for _, p := range [][]byte{v.Y, v.U, v.V} {
					digest.Write(p)
					for j, b := range p {
						diff := int64(b) - int64(raw[offset+j])
						sse += diff * diff
					}
					offset += len(p)
				}
				return nil
			}))
		}
		require(offset == len(raw), "incomplete output")
		got := fmt.Sprintf("%x", digest.Sum(nil))
		if workers == 1 {
			expected = got
		}
		require(got == expected, "worker output mismatch")
		psnr := 10 * math.Log10(255*255*float64(len(raw))/float64(sse))
		var wall [5]float64
		times := make([]time.Duration, 0, len(wall)*frames)
		var previous time.Time
		record := func(_ int, _ pata.Frame) error {
			now := time.Now()
			times = append(times, now.Sub(previous))
			previous = now
			return nil
		}
		for i := range wall {
			start = time.Now()
			previous = start
			for _, g := range groups {
				check(d.DecodeGroup(g, record))
				now := time.Now()
				times[len(times)-1] += now.Sub(previous)
				previous = now
			}
			wall[i] = float64(time.Since(start)) / 1e6 / float64(frames)
		}
		slices.Sort(wall[:])
		require(len(times) == len(wall)*frames, "wrong timing count")
		p99 := p99Millis(times)
		check(d.Close())
		fmt.Printf("%s,%s,%d,%d,%d,%d,%d,%.5f,%.5f,%.5f,%.5f,%s,%.5f\n", row[0], id, w, h, workers, len(raw), size, 100*float64(size)/float64(len(raw)), psnr, wall[2], float64(first)/1e6, got, p99)
	}
}

// Nearest rank over all warm display intervals, including group starts.
func p99Millis(times []time.Duration) float64 {
	slices.Sort(times)
	return float64(times[(99*len(times)-1)/100]) / 1e6
}

func main() {
	hd := flag.String("native", "", "raw slice directory, or download to stream one HD slice at a time")
	save := flag.String("save", "", "optional scratch directory for .pata and .yuv files")
	only := flag.String("only", "", "one exact source stem")
	groupSize := flag.Int("group", pata.DefaultGroupFrames, "experimental number of frames per independent group")
	flag.Parse()
	require(*groupSize >= 1 && *groupSize <= pata.MaxGroupFrames, "invalid group size")
	if *save != "" {
		check(os.MkdirAll(*save, 0755))
	}
	rows, e := source.Rows()
	check(e)
	fmt.Println("class,id,width,height,workers,raw_bytes,pata_bytes,raw_pct,psnr_db,ms_per_frame,first_ms,decoded_sha256,p99_ms")
	n := 0
	for _, row := range rows {
		if *only != "" && *only != row[1] {
			continue
		}
		run(row, *hd, *save, *groupSize)
		n++
	}
	require(n > 0, "unknown sample")
}
