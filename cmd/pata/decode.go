package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"

	"github.com/kefniark/pata"
)

// videoInfo describes the visible frames of a constant-size clip.
type videoInfo struct {
	Width, Height, Frames int
}

func (s videoInfo) String() string {
	unit := "frames"
	if s.Frames == 1 {
		unit = "frame"
	}
	return fmt.Sprintf("%dx%d, %d %s", s.Width, s.Height, s.Frames, unit)
}

// decodeVideo writes unpadded Y, U and V planes or straight RGBA for every frame in display order.
func (o options) decodeVideo(dst io.Writer, file *pata.Reader) (videoInfo, error) {
	var info videoInfo
	d, err := pata.New(o.workers)
	if err != nil {
		return info, err
	}
	defer func() { _ = d.Close() }()
	out := bufio.NewWriter(dst)
	var pixels []byte
	emit := func(_ int, v pata.Frame) error {
		if info.Frames == 0 {
			info.Width, info.Height = v.Width, v.Height
			if o.rgba {
				pixels = make([]byte, v.Width*v.Height*4)
			}
		} else if v.Width != info.Width || v.Height != info.Height {
			return errors.New("frame size changed within raw video")
		}
		planes := [][]byte{v.Y, v.U, v.V}
		if o.rgba {
			if err := v.StraightRGBA(pixels); err != nil {
				return err
			}
			planes = [][]byte{pixels}
		}
		for _, plane := range planes {
			if _, err := out.Write(plane); err != nil {
				return err
			}
		}
		info.Frames++
		return nil
	}
	for {
		group, _, err := file.Next()
		if err == io.EOF {
			return info, out.Flush()
		}
		if err != nil {
			return info, err
		}
		if err := d.DecodeGroup(group, emit); err != nil {
			return info, err
		}
	}
}
