package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kefniark/pata"
)

type readFunc func([]byte) (int, error)

func (f readFunc) Read(b []byte) (int, error) { return f(b) }

func TestIndexBeforePayload(t *testing.T) {
	raw, group := clip(pata.DefaultGroupFrames)
	want, err := pata.EncodeGroup(raw, 16, 18)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	// Check output at the first request for more input, before returning EOF.
	src := io.MultiReader(bytes.NewReader(group), readFunc(func([]byte) (int, error) {
		if out.Len() != 0 {
			t.Fatal("published unfinished index before EOF")
		}
		return 0, io.EOF
	}))
	if err := run([]string{"encode", "-"}, src, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(groups(t, openFile(t, out.Bytes())), want) {
		t.Fatal("payload changed")
	}
}

func TestMissingFFmpeg(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	write(t, "scene.mp4", nil)
	err := run([]string{"encode", "scene.mp4"}, nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "install ffmpeg") {
		t.Fatal(err)
	}
	_, data := clip(1)
	invoke(t, data, "encode", "-")
}

func TestFFmpegFailedAfterCompleteFrames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a shell script in place of ffmpeg")
	}
	t.Chdir(t.TempDir())
	bin := t.TempDir()
	// A clean pipe EOF after valid frames does not imply a successful decode.
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte("#!/bin/sh\ncat frames.y4m\nexit 7\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, data := clip(pata.DefaultGroupFrames + 1)
	write(t, "frames.y4m", data)
	write(t, "clip.mov", nil)
	write(t, "clip.pata", []byte("keep"))
	err := run([]string{"encode", "clip.mov", "--force"}, nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "exit status 7") || string(read(t, "clip.pata")) != "keep" {
		t.Fatal("upstream failure", err)
	}
}

func TestFFmpegFileAndPipe(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("optional FFmpeg integration test")
	}
	t.Chdir(t.TempDir())
	const name = "test clip.MKV"
	_, data := clip(pata.DefaultGroupFrames + 1)
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "yuv4mpegpipe", "-i", "-", "-c:v", "ffv1", name)
	cmd.Stdin = bytes.NewReader(data)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("creating lossless test clip: %v: %s", err, output)
	}
	if got, want := invoke(t, nil, "encode", name, "-o", "-"), invoke(t, data, "encode", "-"); !bytes.Equal(got, want) {
		t.Fatal("compressed file and original Y4M gave different results")
	}
}

func TestMovieCLI(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("optional FFmpeg integration test")
	}
	t.Chdir(t.TempDir())
	// An extra-long mono soundtrack must end on the final video boundary.
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=blue:s=64x64:r=60000/1001:d=1.01", "-f", "lavfi", "-i", "sine=f=997:r=44100:duration=2", "-c:v", "mpeg4", "-c:a", "pcm_s16le", "test.mov")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	data := invoke(t, nil, "encode", "test.mov", "-o", "-")
	c, err := pata.Open(data)
	if err != nil || !c.HasAudio() || c.Rate() != (pata.Rate{Num: 60000, Den: 1001}) || c.Frames() != 61 || c.Samples() != 48849 {
		t.Fatalf("unexpected movie or rate: %v", err)
	}
	audio := invoke(t, data, "decode", "-", "--audio")
	if len(audio) != 4*48849 || bytes.Equal(audio, make([]byte, len(audio))) {
		t.Fatal("unexpected soundtrack")
	}
	if n := len(invoke(t, data, "decode", "-")); n != 61*64*64*3/2 {
		t.Fatal("decoded size", n)
	}
	cmd = exec.Command(ffmpeg, "-v", "error", "-i", "test.mov", "-an", "-c", "copy", "silent.mov")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := run([]string{"encode", "silent.mov", "--audio"}, nil, io.Discard); err == nil {
		t.Fatal("missing track was accepted")
	}
	if _, err := os.Stat("silent.pata"); !os.IsNotExist(err) {
		t.Fatal("failed encode published output")
	}

	invoke(t, nil, "encode", "silent.mov")
	silent := read(t, "silent.pata")
	muted := invoke(t, nil, "encode", "test.mov", "--no-audio", "-o", "-")
	for _, file := range [][]byte{silent, muted} {
		s := openFile(t, file)
		if s.HasAudio() || s.Rate() != c.Rate() || !bytes.Equal(groups(t, s), groups(t, c)) {
			t.Fatal("invalid silent movie")
		}
		if err := run([]string{"decode", "-", "--audio"}, bytes.NewReader(file), io.Discard); !errors.Is(err, pata.ErrNoAudio) {
			t.Fatal("silent audio extraction", err)
		}
	}
}

func TestStreamingFileDecode(t *testing.T) {
	_, y4m := clip(31)
	file := invoke(t, y4m, "encode", "-")
	// The first group must be decoded before reading the one-frame tail.
	split := int(binary.LittleEndian.Uint64(file[32:]))
	var out bytes.Buffer
	input := io.MultiReader(bytes.NewReader(file[:split]), readFunc(func([]byte) (int, error) {
		if out.Len() == 0 {
			t.Fatal("waited for whole file before decoding")
		}
		return 0, io.EOF
	}), bytes.NewReader(file[split:]))
	if err := run([]string{"decode", "-"}, input, &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 31*16*18*3/2 {
		t.Fatal("wrong output length")
	}
	if err := run([]string{"decode", "-"}, bytes.NewReader(file[:split]), io.Discard); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("missing tail", err)
	}
}
