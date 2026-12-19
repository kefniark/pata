package main

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kefniark/pata"
)

func (o options) convert(path string, in io.Reader, out io.Writer) (videoInfo, error) {
	var info videoInfo
	media := slices.Contains(ffmpegExtensions, strings.ToLower(filepath.Ext(path)))
	if path != "-" && !media {
		f, err := os.Open(path)
		if err != nil {
			return info, err
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	if o.workers != 0 {
		return o.decodeInput(out, in)
	}

	// The index precedes the payload, even on a non-seekable output.
	body, err := os.CreateTemp("", "pata-body-*")
	if err != nil {
		return info, err
	}
	defer func() { _ = body.Close(); _ = os.Remove(body.Name()) }()
	m := &pata.Muxer{Body: body, Rate: o.rate}
	if !m.Rate.Valid() {
		m.Rate = pata.Rate{Num: 30, Den: 1}
	}
	if media {
		info, err = o.encodeFFmpeg(path, m)
	} else {
		info, err = o.encodeInput(path, in, m)
	}
	if err != nil {
		return info, err
	}
	return info, m.Finish(out)
}

func (o options) encodeInput(path string, in io.Reader, m *pata.Muxer) (videoInfo, error) {
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		z, err := gzip.NewReader(in)
		if err != nil {
			return videoInfo{}, err
		}
		defer func() { _ = z.Close() }()
		in = z
	}
	return encodeFrames(in, m, o.width, o.height, o.rgba || strings.EqualFold(filepath.Ext(path), ".rgba"))
}

func encodeFrames(in io.Reader, out *pata.Muxer, width, height int, rgba bool) (videoInfo, error) {
	r := frames{src: bufio.NewReader(in), y4m: width == 0}
	if r.y4m {
		var err error
		width, height, err = readHeader(r.src, &out.Rate)
		if err != nil {
			return videoInfo{Width: width, Height: height}, err
		}
	}
	encode := pata.Encode
	r.size = width * height * 3 / 2
	if rgba {
		r.size = width * height * 4
		encode = pata.EncodeRGBA
	}
	err := encode(out, &r, width, height)
	if err == nil && r.count == 0 {
		err = errors.New("empty video")
	}
	return videoInfo{Width: width, Height: height, Frames: r.count}, err
}

func checkSize(w, h int) error {
	if w < 16 || w > 1920 || w%16 != 0 || h < 2 || h > 1088 || h%2 != 0 {
		return errors.New("width must be a multiple of 16 (16–1920) and height even (2–1088)")
	}
	return nil
}

var errAlphaY4M = errors.New("for transparent video, supply straight RGBA with --rgba --size WxH")

func readHeader(r *bufio.Reader, rate *pata.Rate) (int, int, error) {
	line, err := r.ReadSlice('\n')
	if err != nil {
		return 0, 0, fmt.Errorf("reading Y4M header: %w", err)
	}
	fields := strings.Fields(string(line))
	if len(fields) == 0 || fields[0] != "YUV4MPEG2" {
		return 0, 0, errors.New("expected a Y4M header, use --size WxH for raw YUV420")
	}
	var w, h int
	var alpha bool
	for _, tag := range fields[1:] {
		switch tag[0] {
		case 'W':
			w, err = strconv.Atoi(tag[1:])
		case 'H':
			h, err = strconv.Atoi(tag[1:])
		case 'F':
			if tag != "F0:0" {
				if _, err := fmt.Sscanf(tag, "F%d:%d", &rate.Num, &rate.Den); err != nil {
					return 0, 0, fmt.Errorf("invalid movie frame rate %q", tag)
				}
			}
		case 'C':
			switch tag {
			case "C444alpha":
				alpha = true
			case "C420", "C420jpeg", "C420mpeg2", "C420paldv":
			default:
				return 0, 0, fmt.Errorf("unsupported Y4M format %q, expected 8-bit 4:2:0", tag)
			}
		case 'I':
			if tag != "Ip" && tag != "I?" {
				return 0, 0, errors.New("expected progressive Y4M video")
			}
		}
		if err != nil {
			return 0, 0, fmt.Errorf("invalid Y4M dimension %q", tag)
		}
	}
	if err := checkSize(w, h); err != nil {
		return 0, 0, err
	}
	if !rate.Valid() {
		return 0, 0, errors.New("unsupported movie frame rate")
	}
	if alpha {
		return w, h, errAlphaY4M
	}
	return w, h, nil
}

// Strip Y4M frame headers as the encoder fills its own group buffer.
// EOF is valid only between frames, never after a FRAME marker.
type frames struct {
	src               *bufio.Reader
	y4m               bool
	size, left, count int
}

func (r *frames) Read(p []byte) (int, error) {
	if r.left == 0 {
		if r.y4m {
			line, err := r.src.ReadSlice('\n')
			if err == io.EOF && len(line) == 0 {
				return 0, io.EOF
			}
			if err != nil {
				return 0, fmt.Errorf("reading frame %d marker: %w", r.count+1, err)
			}
			marker, _, _ := strings.Cut(strings.TrimSpace(string(line)), " ")
			if marker != "FRAME" {
				return 0, fmt.Errorf("expected FRAME marker at frame %d", r.count+1)
			}
		}
		r.left = r.size
	}
	n, err := r.src.Read(p[:min(len(p), r.left)])
	r.left -= n
	if r.left == 0 {
		r.count++
	} else if err == io.EOF && (r.y4m || r.left != r.size) {
		err = io.ErrUnexpectedEOF
	}
	if err != nil && err != io.EOF {
		return n, fmt.Errorf("reading frame %d: %w", r.count+1, err)
	}
	return n, err
}
