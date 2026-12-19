// Package source verifies the fixed Pata benchmark manifest and its Y4M inputs.
package source

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const frames = 48

func open(dir string, row []string) (io.ReadCloser, error) {
	if dir != "" {
		return os.Open(filepath.Join(dir, row[1]+".y4m"))
	}
	req, err := http.NewRequest("GET", row[3], nil)
	if err != nil {
		return nil, err
	}
	size := 1920 * 1080
	if row[5] == "1280" {
		size = 1280 * 720
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", frames*size*3/2+8191))
	res, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 206 || !strings.HasPrefix(res.Header.Get("Content-Range"), "bytes 0-") {
		res.Body.Close()
		return nil, fmt.Errorf("expected a prefix range, got %s", res.Status)
	}
	return res.Body, nil
}

// Apply the same integer box average to Y, U and V. Never decode a lossy
// proxy to produce the reference pixels.
func reduce(out, src []byte, width, height, n int) {
	for y := 0; y < height; y += n {
		for x := 0; x < width; x += n {
			sum := 0
			for j := range n {
				i := (y+j)*width + x
				for _, v := range src[i : i+n] {
					sum += int(v)
				}
			}
			out[0] = byte((sum + n*n/2) / (n * n))
			out = out[1:]
		}
	}
}

func prepare(in io.Reader, native io.Writer) ([]byte, []string, error) {
	digest := sha256.New()
	r := bufio.NewReader(io.LimitReader(in, frames*1920*1080*3/2+8192))
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, nil, err
	}
	var w, h int
	var fps string
	if _, err := fmt.Sscanf(line, "YUV4MPEG2 W%d H%d F%s", &w, &h, &fps); err != nil {
		return nil, nil, err
	}
	if !(w == 1280 && h == 720 || w == 1920 && h == 1080) || !(strings.Contains(line, " C420jpeg") || strings.Contains(line, " C420mpeg2")) {
		return nil, nil, fmt.Errorf("unexpected header %q", line)
	}
	compact := sha256.New()
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	fmt.Fprintf(g, "YUV4MPEG2 W320 H180 F%s Ip A1:1 C420jpeg\n", fps)
	raw := make([]byte, w*h*3/2)
	small := make([]byte, 320*180*3/2)
	for i := range frames {
		tag, err := r.ReadString('\n')
		if err != nil || !(tag == "FRAME\n" || strings.HasPrefix(tag, "FRAME ")) {
			return nil, nil, fmt.Errorf("bad frame %d", i)
		}
		if _, err = io.ReadFull(r, raw); err != nil {
			return nil, nil, err
		}
		digest.Write(raw)
		if _, err = native.Write(raw); err != nil {
			return nil, nil, err
		}
		reduce(small, raw, w, h, w/320)
		for j := range 2 {
			reduce(small[320*180+j*160*90:], raw[w*h+j*w*h/4:], w/2, h/2, w/320)
		}
		g.Write([]byte("FRAME\n"))
		g.Write(small)
		compact.Write(small)
	}
	if err = g.Close(); err != nil {
		return nil, nil, err
	}
	return b.Bytes(), []string{fmt.Sprint(w), fmt.Sprint(h), fps, fmt.Sprintf("%x", digest.Sum(nil)), fmt.Sprintf("%x", compact.Sum(nil))}, nil
}

// Fetch reads only the 48-frame prefix. The full-file MD5 is catalog
// metadata. Both hashes used here cover the actual planar data.
func Fetch(dir string, row []string, native io.Writer) ([]byte, error) {
	in, err := open(dir, row)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	data, meta, err := prepare(in, native)
	if err != nil {
		return nil, err
	}
	if strings.Join(row[5:], ",") != strings.Join(meta, ",") {
		return nil, fmt.Errorf("checksum or metadata mismatch for %s", row[1])
	}
	return data, nil
}

func Rows() ([][]string, error) {
	f, err := os.Open("bench/sources.csv")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = 10
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("empty corpus")
	}
	return rows[1:], nil
}
