package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/kefniark/pata"
)

const header = "YUV4MPEG2 W16 H18 F30000:1001 Ip A1:1 C420jpeg XYSCSS=420JPEG\n"

func clip(count int) (raw, y4m []byte) {
	y4m = []byte(header)
	for i := range count {
		frame := bytes.Repeat([]byte{byte(8*i + 12)}, 16*18*3/2)
		raw = append(raw, frame...)
		y4m = append(y4m, "FRAME Xtag=value\n"...)
		y4m = append(y4m, frame...)
	}
	return raw, y4m
}

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func invoke(t *testing.T, input []byte, args ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := run(args, iotest.OneByteReader(bytes.NewReader(input)), &out); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.Bytes()
}

func openFile(t *testing.T, data []byte) *pata.Clip {
	t.Helper()
	c, err := pata.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func groups(t *testing.T, c *pata.Clip) []byte {
	t.Helper()
	b, err := io.ReadAll(c.VideoReader())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPipes(t *testing.T) {
	raw, y4m := clip(30)
	var want bytes.Buffer
	if err := pata.Encode(&want, bytes.NewReader(raw), 16, 18); err != nil {
		t.Fatal(err)
	}
	for i, got := range [][]byte{
		invoke(t, y4m, "encode", "-"),
		invoke(t, raw, "encode", "--size=16x18", "-", "-o", "-"),
	} {
		c := openFile(t, got)
		if c.HasAudio() || c.Rate() != []pata.Rate{{Num: 30000, Den: 1001}, {Num: 30, Den: 1}}[i] {
			t.Fatal("unexpected file metadata")
		}
		if !bytes.Equal(groups(t, c), want.Bytes()) {
			t.Fatal("stdout differs from Go encoder")
		}
	}
	encoded := invoke(t, y4m, "encode", "-")
	one := invoke(t, encoded, "decode", "-")
	four := invoke(t, encoded, "decode", "-", "--workers", "4")
	if len(one) != len(raw) || !bytes.Equal(one, four) {
		t.Fatal("wrong frame count or worker mismatch")
	}
	for i := range raw {
		if d := int(one[i]) - int(raw[i]); d < -4 || d > 4 {
			t.Fatalf("unexpected pixel at %d", i)
		}
	}
}

func TestFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	raw, y4m := clip(1)
	write(t, "-intro.Y4M", y4m)
	log := invoke(t, nil, "encode", "--", "-intro.Y4M")
	if !strings.Contains(string(log), "16x18, 1 frame") {
		t.Fatal(string(log))
	}
	want := invoke(t, raw, "encode", "-", "--size", "16x18", "--fps", "30000/1001")
	if !bytes.Equal(read(t, "-intro.pata"), want) {
		t.Fatal("default output")
	}
	invoke(t, y4m, "encode", "-", "--output=out/intro.pata")
	invoke(t, nil, "decode", "-o", "preview/", "out/intro.pata")
	got := invoke(t, nil, "decode", "out/intro.pata", "-o", "-")
	if !bytes.Equal(read(t, "preview/intro.yuv"), got) {
		t.Fatal("file and stdout disagree")
	}
	_, longer := clip(2)
	invoke(t, longer, "encode", "-", "--force", "-o", "out/intro.pata")
	if !bytes.Equal(read(t, "out/intro.pata"), invoke(t, longer, "encode", "-")) {
		t.Fatal("forced update")
	}
}

func TestDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("src/menu", 0755); err != nil {
		t.Fatal(err)
	}
	raw, y4m := clip(2)
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	if _, err := z.Write(y4m); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	write(t, "src/menu/a.Y4M.GZ", compressed.Bytes())
	write(t, "src/a.y4m", y4m)
	write(t, "src/notes.txt", nil)
	write(t, "src/b.yuv", raw)
	log := invoke(t, nil, "encode", "src/", "--output", "assets/")
	if bytes.Count(log, []byte(" -> ")) != 2 {
		t.Fatal(string(log))
	}
	invoke(t, nil, "encode", "--size", "16x18", "--fps=30000/1001", "src", "-o", "assets")
	invoke(t, nil, "decode", "assets", "-o", "decoded")
	for _, name := range []string{"a", "menu/a", "b"} {
		if !bytes.Equal(read(t, "assets/"+name+".pata"), read(t, "assets/a.pata")) ||
			len(read(t, "decoded/"+name+".yuv")) != len(raw) {
			t.Fatal(name)
		}
	}
}

func TestDestinationChecks(t *testing.T) {
	t.Chdir(t.TempDir())
	_, y4m := clip(1)
	write(t, "a.y4m", y4m)
	write(t, "b.y4m", y4m)
	write(t, "b.pata", []byte("keep"))
	for _, args := range [][]string{
		{"encode", "."}, {"encode", ".", "-o", "-"}, {"encode", ".", "-o", "a.pata"},
		{"encode", "a.y4m", "-o", "a.y4m", "--force"}, {"encode", "b.y4m"},
	} {
		if err := run(args, nil, io.Discard); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if _, err := os.Stat("a.pata"); !os.IsNotExist(err) || string(read(t, "b.pata")) != "keep" {
		t.Fatal("wrote before checking destinations")
	}
	write(t, "a.y4m.gz", nil)
	if err := run([]string{"encode", ".", "--force"}, nil, io.Discard); err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatal(err)
	}
	if err := os.Symlink("b.pata", "a.pata"); err != nil {
		t.Skip(err)
	}
	if err := run([]string{"encode", "a.y4m", "--force"}, nil, io.Discard); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatal(err)
	}
}

func TestInvalidInputPreservesDestination(t *testing.T) {
	t.Chdir(t.TempDir())
	raw, y4m := clip(25)
	encoded := invoke(t, y4m, "encode", "-")
	write(t, "out.pata", encoded)
	write(t, "out.yuv", raw)
	for _, tc := range []struct {
		cmd   string
		input []byte
	}{
		{"encode", nil}, {"encode", []byte(header)}, {"encode", []byte(header + "FRAME\n")},
		{"encode", []byte(header + "FRAM")}, {"encode", []byte(header + "FRAMEX\n")},
		{"encode", bytes.Replace(y4m, []byte("C420jpeg"), []byte("C420p10"), 1)},
		{"encode", bytes.Replace(y4m, []byte("H18"), []byte("H17"), 1)},
		{"encode", y4m[:len(y4m)-1]}, {"encode --size 16x18", raw[:len(raw)-1]},
		{"decode", nil}, {"decode", raw}, {"decode", encoded[:len(encoded)-1]},
		{"decode", append(bytes.Clone(encoded), 'C')},
	} {
		name := "out.pata"
		if tc.cmd == "decode" {
			name = "out.yuv"
		}
		args := append(strings.Fields(tc.cmd), "-", "-o", name, "--force")
		if err := run(args, bytes.NewReader(tc.input), io.Discard); err == nil {
			t.Errorf("%s accepted %d bytes", tc.cmd, len(tc.input))
		}
	}
	entries, err := os.ReadDir(".")
	if err != nil || len(entries) != 2 || !bytes.Equal(read(t, "out.pata"), encoded) || !bytes.Equal(read(t, "out.yuv"), raw) {
		t.Fatal("failed conversion changed files", entries, err)
	}
}

func TestPipeErrors(t *testing.T) {
	_, y4m := clip(1)
	for _, cmd := range []string{"encode", "decode"} {
		input := y4m
		if cmd == "decode" {
			input = invoke(t, y4m, "encode", "-")
		}
		args := []string{cmd, "-"}
		src := io.MultiReader(bytes.NewReader(input), iotest.ErrReader(io.ErrClosedPipe))
		if err := run(args, src, io.Discard); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal(err)
		}
		if err := run(args, bytes.NewReader(input), shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
			t.Fatal(err)
		}
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"encode", "-h"}, {"decode", "--help"}} {
		if string(invoke(t, nil, args...)) != usage {
			t.Fatal(args)
		}
	}
	for _, line := range []string{
		"", "encdoe", "encode", "decode a b", "encode a -o", "encode a -o --force",
		"encode a -o a.pata --output=b.pata", "decode - --force", "encode - --force=false",
		"encode - --size 17x16", "encode - --size 16x3", "encode - --size 1920x1090",
		"encode - --size xxx", "encode - --fps 30", "encode - --size 16x18 --fps 0", "encode - --size 16x18 --fps 30/0", "decode - --no-audio", "encode a.mp4 --audio --no-audio", "encode - --workers 1", "decode - --size 16x16",
		"decode - --workers 0", "decode - --workers=5", "encode - --quality 2",
	} {
		var out bytes.Buffer
		if err := run(strings.Fields(line), nil, &out); !errors.Is(err, errUsage) || out.Len() != 0 {
			t.Errorf("%q: %v", line, err)
		}
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }
