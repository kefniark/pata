// Command paired compares one unpadded, progressive 30 fps YUV420 excerpt
// against independently restartable MPEG-1 groups at several quantizers.
// It reads raw samples on stdin and reports every operating point as JSON.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"strconv"

	"github.com/kefniark/pata"
)

type point struct {
	B, Q, Bytes int
	SSE, YSSE   int64
}

type sample struct {
	Packet  string     `json:",omitempty"`
	Quality [][3]int64 `json:",omitempty"`

	Width, Height, Frames int
	SHA256                string
	Pata                  point
	MPEG                  []point
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func number(text string) int {
	v, err := strconv.Atoi(text)
	check(err)
	return v
}

func squared(src, dst []byte) int64 {
	if len(src) != len(dst) {
		log.Fatal("bad plane length")
	}
	var e int64
	for i, x := range src {
		d := int64(x) - int64(dst[i])
		e += d * d
	}
	return e
}

func (s *point) compare(src, dst []byte) {
	n := len(src) * 2 / 3
	luma := squared(src[:n], dst[:n])
	s.YSSE += luma
	s.SSE += luma + squared(src[n:], dst[n:])
}

func (s *sample) pataScore(groups [][]byte, review bool) {
	digest := sha256.New()
	d, err := pata.New(1)
	check(err)
	defer d.Close()
	for _, raw := range groups {
		p, err := pata.EncodeGroup(raw, s.Width, s.Height)
		check(err)
		s.Pata.Bytes += len(p)
		if review {
			digest.Write(p)
		}
		total := 0
		check(d.DecodeGroup(p, func(i int, f pata.Frame) error {
			if f.Width != s.Width || f.Height != s.Height || f.A != nil || total != i*s.Width*s.Height*3/2 {
				log.Fatal("unexpected Pata frame")
			}
			start, before, luma := total, s.Pata.SSE, s.Pata.YSSE
			for c, plane := range [][]byte{f.Y, f.U, f.V} {
				n := squared(raw[total:total+len(plane)], plane)
				total += len(plane)
				s.Pata.SSE += n
				if c == 0 {
					s.Pata.YSSE += n
				}
			}
			if review {
				sim := similarity(raw[start:start+len(f.Y)], f.Y, s.Width)
				s.Quality = append(s.Quality, [3]int64{s.Pata.SSE - before, s.Pata.YSSE - luma, sim})
			}
			return nil
		}))
		if total != len(raw) {
			log.Fatal("Pata frame count")
		}
	}
	if review {
		s.Packet = fmt.Sprintf("%x", digest.Sum(nil))
	}
}

func ffmpeg(input []byte, args ...string) *exec.Cmd {
	cmd := exec.Command("ffmpeg", append([]string{"-v", "error", "-nostdin", "-xerror", "-threads", "1"}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stderr = os.Stderr
	return cmd
}

func (s *sample) reference(groups [][]byte, bf, q int) point {
	p := point{B: bf, Q: q}
	w, h := s.Width, s.Height
	frame := make([]byte, w*h*3/2)
	for _, raw := range groups {
		enc := ffmpeg(raw, "-f", "rawvideo", "-pix_fmt", "yuv420p", "-s", fmt.Sprintf("%dx%d", w, h), "-r", "30", "-i", "-",
			"-threads", "1", "-g", strconv.Itoa(pata.DefaultGroupFrames), "-c:v", "mpeg1video", "-bf", strconv.Itoa(bf),
			"-flags", "+cgop", "-sc_threshold", "1000000000", "-mbd", "rd", "-trellis", "2", "-q:v", strconv.Itoa(q), "-f", "mpeg1video", "-")
		encoded, err := enc.Output()
		check(err)
		p.Bytes += len(encoded)
		dec := ffmpeg(encoded, "-f", "mpegvideo", "-i", "-", "-threads", "1", "-fps_mode", "passthrough", "-pix_fmt", "yuv420p", "-f", "rawvideo", "-")
		stdout, err := dec.StdoutPipe()
		check(err)
		check(dec.Start())
		for len(raw) > 0 {
			_, err := io.ReadFull(stdout, frame)
			check(err)
			p.compare(raw[:len(frame)], frame)
			raw = raw[len(frame):]
		}
		extra, err := io.Copy(io.Discard, stdout)
		check(err)
		check(dec.Wait())
		if extra != 0 {
			log.Fatal("extra MPEG frames")
		}
	}
	return p
}

// Both searches retain integer SSEs. Quality increases as SSE decreases.
// Starting at q8, use a local PSNR slope to seek adjacent brackets.
func (s *sample) search(groups [][]byte, bf int) {
	lo, hi, q := 2, 31, 8
	prev, delta, slope := 0, 0., .55
	for lo <= hi {
		p := s.reference(groups, bf, q)
		s.MPEG = append(s.MPEG, p)
		if p.SSE == s.Pata.SSE {
			return
		}
		if p.SSE < s.Pata.SSE {
			lo = q + 1
		} else {
			hi = q - 1
		}
		if lo > hi {
			return
		}
		db := 10 * math.Log10(float64(max(s.Pata.SSE, 1))/float64(max(p.SSE, 1)))
		if prev != 0 {
			slope = max(.05, (delta-db)/float64(q-prev))
		}
		prev, delta = q, db
		q = min(hi, max(lo, int(math.Round(float64(q)+db/slope))))
	}
}

func main() {
	// No mode runs the full paired search. The frozen review checks
	// the Pata measurement and individual MPEG points independently.
	args := os.Args[1:]
	review := len(args) == 4 && args[3] == "pata"
	mpeg := len(args) == 6 && args[3] == "mpeg"
	if len(args) != 3 && !review && !mpeg {
		log.Fatal("usage: paired width height frames [pata | mpeg b q] < input.yuv")
	}
	s := sample{Width: number(os.Args[1]), Height: number(os.Args[2]), Frames: number(os.Args[3])}
	w, h, n := s.Width, s.Height, s.Frames
	if w < 16 || w > 1920 || w%16 != 0 || h < 2 || h > 1088 || h%2 != 0 || (review && h%8 != 0) || n < 1 || n > 3600 {
		log.Fatal("invalid geometry or length")
	}
	size := w * h * 3 / 2
	var groups [][]byte
	hash := sha256.New()
	for n > 0 {
		part := min(n, pata.DefaultGroupFrames)
		raw := make([]byte, size*part)
		_, err := io.ReadFull(os.Stdin, raw)
		check(err)
		hash.Write(raw)
		groups = append(groups, raw)
		n -= part
	}
	extra, err := io.Copy(io.Discard, os.Stdin)
	check(err)
	if extra != 0 {
		log.Fatal("extra input frames")
	}
	s.SHA256 = fmt.Sprintf("%x", hash.Sum(nil))
	out := json.NewEncoder(os.Stdout)
	if mpeg {
		check(out.Encode(s.reference(groups, number(args[4]), number(args[5]))))
		return
	}
	s.pataScore(groups, review)
	if !review {
		s.search(groups, 0)
		s.search(groups, 2)
	}
	check(out.Encode(&s))
}

// Mean luma SSIM over non-overlapping 8x8 blocks in millionths.
// Both HD geometries are multiples of eight. Use population moments.
func similarity(a, b []byte, w int) int64 {
	const n = 64
	const c1 = (0.01 * 255 * n) * (0.01 * 255 * n)
	const c2 = (0.03 * 255 * n) * (0.03 * 255 * n)
	var sum float64
	for y := 0; y < len(a); y += 8 * w {
		for x := 0; x < w; x += 8 {
			var u, v, uu, vv, uv int
			for j := y + x; j < y+x+8*w; j += w {
				p, q := a[j:j+8], b[j:j+8]
				for i := range 8 {
					f, g := int(p[i]), int(q[i])
					u += f
					v += g
					uu += f * f
					vv += g * g
					uv += f * g
				}
			}
			sum += (float64(2*u*v) + c1) * (float64(2*(n*uv-u*v)) + c2) / ((float64(u*u+v*v) + c1) * (float64(n*(uu+vv)-u*u-v*v) + c2))
		}
	}
	return int64(math.Round(1e6 * sum * n / float64(len(a))))
}
