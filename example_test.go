package pata_test

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/kefniark/pata"
)

func ExampleDecoder_DecodeGroup() {
	// Make one raw group containing a single gray 16×16 frame.
	pixels := bytes.Repeat([]byte{128}, 16*16*3/2)
	group, err := pata.EncodeGroup(pixels, 16, 16)
	if err != nil {
		log.Fatal(err)
	}

	dec, err := pata.New(1)
	if err != nil {
		log.Fatal(err)
	}
	defer dec.Close()

	var rgba []byte
	err = dec.DecodeGroup(group, func(index int, f pata.Frame) error {
		// The planes are borrowed. Convert before returning to keep the pixels.
		rgba = make([]byte, 4*f.Width*f.Height)
		fmt.Println(index, f.Width, f.Height)
		return f.PremultipliedRGBA(rgba)
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(rgba))
	// Output:
	// 0 16 16
	// 1024
}

func ExampleNewReader() {
	// src can also be a file or an HTTP response body.
	src := exampleMovie()
	r, err := pata.NewReader(src)
	if err != nil {
		log.Fatal(err)
	}
	dec, err := pata.New(2)
	if err != nil {
		log.Fatal(err)
	}
	defer dec.Close()

	frames := 0
	for {
		group, _, err := r.Next() // Ignore audio for video-only playback.
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatal(err)
		}

		// Decode before Next reuses the input buffer.
		err = dec.DecodeGroup(group, func(i int, f pata.Frame) error {
			if i == 0 {
				fmt.Println("group starts at frame", frames)
			}
			frames++
			return nil
		})
		if err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println(frames, "frames")
	// Output:
	// group starts at frame 0
	// group starts at frame 30
	// 31 frames
}

// exampleMovie creates an indexed file with a short final group.
func exampleMovie() io.Reader {
	body, err := os.CreateTemp("", "pata-example-*")
	if err != nil {
		panic(err)
	}
	defer os.Remove(body.Name())
	defer body.Close()
	m := &pata.Muxer{Rate: pata.Rate{Num: 30, Den: 1}, Body: body}
	pixels := bytes.Repeat([]byte{128}, 31*16*16*3/2)
	if err := pata.Encode(m, bytes.NewReader(pixels), 16, 16); err != nil {
		panic(err)
	}
	var file bytes.Buffer
	if err := m.Finish(&file); err != nil {
		panic(err)
	}
	return &file
}
