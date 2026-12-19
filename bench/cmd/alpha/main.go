// Command alpha measures the extra bytes and playback time of transparency.
// The generated masks are deterministic diagnostics, not benchmark footage.
package main

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"time"

	"github.com/kefniark/pata"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	w := flag.Int("width", 320, "frame width")
	h := flag.Int("height", 180, "frame height")
	frames := flag.Int("frames", 31, "frame count for generated diagnostics")
	raw := flag.String("rgba", "", "optional path to a short straight RGBA clip instead of generated cases")
	flag.Parse()
	if *w < 16 || *w%16 != 0 || *w > 1920 || *h < 2 || *h%2 != 0 || *h > 1088 || *frames < 1 {
		log.Fatal("invalid dimensions or frame count")
	}
	fmt.Println("case,width,height,frames,workers,color_bytes,alpha_bytes,alpha_pct_raw,visible_premul_psnr_db,color_ms,decode_ms,decode_rgba_ms")
	if *raw != "" {
		src, err := os.ReadFile(*raw)
		check(err)
		frameSize := 4 * (*w) * (*h)
		if len(src) == 0 || len(src)%frameSize != 0 {
			log.Fatal("need complete RGBA frames")
		}
		measure("input", *w, *h, src)
		return
	}
	for _, name := range []string{"hard", "antialiased", "smoke", "fire", "shadow", "layers"} {
		measure(name, *w, *h, generate(name, *w, *h, *frames))
	}
}

func measure(name string, w, h int, src []byte) {
	size := w * h * 4
	frames := len(src) / size
	var encoded bytes.Buffer
	check(pata.EncodeRGBA(&encoded, bytes.NewReader(src), w, h))
	var groups, color [][]byte
	colorBytes := 0
	for rest := encoded.Bytes(); len(rest) > 0; {
		n, err := pata.GroupSize(rest)
		check(err)
		c := colorOnly(rest[:n])
		color = append(color, c)
		colorBytes += len(c)
		groups = append(groups, rest[:n])
		rest = rest[n:]
	}
	extra := encoded.Len() - colorBytes
	pixels := make([]byte, size)
	var expected []byte
	for _, workers := range []int{1, 4} {
		d, err := pata.New(workers)
		check(err)
		digest := sha256.New()
		var sse, samples int64
		pos := 0
		for _, g := range groups {
			check(d.DecodeGroup(g, func(_ int, f pata.Frame) error {
				check(f.PremultipliedRGBA(pixels))
				digest.Write(pixels)
				for i := 0; i < size; i += 4 {
					a := int(src[pos+i+3])
					if int(pixels[i+3]) != a {
						log.Fatalf("%s alpha mismatch, frame %d pixel %d", name, pos/size, i/4)
					}
					if a == 0 {
						continue
					}
					for c := range 3 {
						diff := int64(int(pixels[i+c]) - (int(src[pos+i+c])*a+127)/255)
						sse += diff * diff
						samples++
					}
				}
				pos += size
				return nil
			}))
		}
		if pos != len(src) {
			log.Fatal("frame count changed")
		}
		if workers == 1 {
			expected = digest.Sum(nil)
		} else if !bytes.Equal(expected, digest.Sum(nil)) {
			log.Fatal("worker mismatch")
		}
		psnr := 10 * math.Log10(255*255*float64(samples)/float64(sse))
		discard := func(int, pata.Frame) error { return nil }
		convert := func(_ int, f pata.Frame) error { return f.PremultipliedRGBA(pixels) }
		median := func(gs [][]byte, emit func(int, pata.Frame) error) float64 {
			var times [5]float64
			for i := range times {
				start := time.Now()
				for _, g := range gs {
					check(d.DecodeGroup(g, emit))
				}
				times[i] = float64(time.Since(start)) / 1e6 / float64(frames)
			}
			slices.Sort(times[:])
			return times[2]
		}
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%.3f,%.2f,%.4f,%.4f,%.4f\n", name, w, h, frames, workers, colorBytes, extra, 100*float64(extra)/float64(w*h*frames), psnr, median(color, discard), median(groups, discard), median(groups, convert))
		check(d.Close())
	}
}
