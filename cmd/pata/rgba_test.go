package main

import (
	"bytes"
	"io"
	"os/exec"
	"testing"
)

func ramp() []byte {
	raw := make([]byte, 256*4)
	for i := range 256 {
		copy(raw[4*i:], []byte{230, 154, 7, byte(i)})
	}
	return raw
}

func TestRGBA(t *testing.T) {
	t.Chdir(t.TempDir())
	raw := ramp()
	write(t, "spark.rgba", raw)
	invoke(t, nil, "encode", "--size", "16x16", "spark.rgba")
	packet := invoke(t, raw, "encode", "--rgba", "--size", "16x16", "-")
	if !bytes.Equal(read(t, "spark.pata"), packet) {
		t.Fatal("RGBA pipe and file inputs differ")
	}
	invoke(t, nil, "decode", "spark.pata", "--rgba", "-o", "preview.rgba")
	got := read(t, "preview.rgba")
	if len(got) != len(raw) || !bytes.Equal(invoke(t, packet, "decode", "-", "--rgba"), got) {
		t.Fatal("RGBA outputs differ")
	}
	for i := range 256 {
		if got[4*i+3] != byte(i) {
			t.Fatalf("alpha at %d = %d", i, got[4*i+3])
		}
	}
	if got[4] != got[4*255] || got[4] < 210 {
		t.Fatal("expected straight RGB")
	}
	if err := run([]string{"encode", "--rgba", "-"}, bytes.NewReader(raw), io.Discard); err == nil {
		t.Fatal("accepted missing size")
	}
}

func TestFFmpegAlpha(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("optional FFmpeg integration test")
	}
	t.Chdir(t.TempDir())
	raw := bytes.Repeat(ramp(), 31)
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgba", "-s", "16x16", "-i", "-", "-c:v", "ffv1", "spark.mkv")
	cmd.Stdin = bytes.NewReader(raw)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("creating RGBA source: %v: %s", err, output)
	}
	encoded := invoke(t, nil, "encode", "spark.mkv", "-o", "-")
	if !bytes.Equal(encoded, invoke(t, raw, "encode", "--rgba", "--size", "16x16", "--fps", "25", "-")) {
		t.Fatal("direct FFmpeg and raw RGBA inputs differ")
	}
}

func TestWebMAlpha(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("optional FFmpeg integration test")
	}
	t.Chdir(t.TempDir())
	encoders, err := exec.Command(ffmpeg, "-v", "error", "-encoders").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, codec := range []string{"libvpx", "libvpx-vp9"} {
		t.Run(codec, func(t *testing.T) {
			if !bytes.Contains(encoders, []byte(" "+codec+" ")) {
				t.Skip("libvpx encoder unavailable")
			}
			path := codec + ".webm"
			src := bytes.Repeat([]byte{180, 80, 40, 127}, 16*16*2)
			cmd := exec.Command(ffmpeg, "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgba", "-s", "16x16", "-i", "-", "-c:v", codec, "-auto-alt-ref", "0", path)
			cmd.Stdin = bytes.NewReader(src)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("creating transparent WebM: %v: %s", err, output)
			}
			packet := invoke(t, nil, "encode", path, "-o", "-")
			raw := invoke(t, packet, "decode", "-", "--rgba")
			if len(raw) != len(src) {
				t.Fatal("incorrect frame count")
			}
			for i := 3; i < len(raw); i += 4 {
				if raw[i] < 120 || raw[i] > 136 {
					t.Fatalf("WebM lost transparency at %d: %d", i, raw[i])
				}
			}
		})
	}
}
