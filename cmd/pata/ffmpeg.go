package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kefniark/pata"
)

var ffmpegExtensions = []string{".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v", ".mpg", ".mpeg", ".mxf"}

// FFmpeg reads the seekable source file. Only decoded frames cross the pipe.
// Wait for its exit even after a clean EOF: a failed decode can end exactly
// between frames, which is indistinguishable from success in Y4M alone.
func (o options) encodeFFmpeg(path string, m *pata.Muxer) (videoInfo, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return videoInfo{}, err
	}
	args := []string{"-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "file"}
	// Probe both tracks once without decoding. An absent optional track is
	// different from a present track whose decoder subsequently fails.
	probe := exec.Command("ffmpeg", append(args, "-i", abs, "-map", "0:V:0", "-map", "0:a:0?", "-c", "copy", "-frames:v", "0", "-frames:a", "0", "-f", "framecrc", "pipe:1")...)
	probe.Stderr = os.Stderr
	header, err := probe.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return videoInfo{}, errors.New("install ffmpeg on PATH to read this format, or supply Y4M")
	}
	if err != nil {
		return videoInfo{}, fmt.Errorf("ffmpeg reading tracks: %w", err)
	}
	hasAudio := strings.Contains(string(header), "#media_type 1: audio")
	if o.audio && !hasAudio {
		return videoInfo{}, pata.ErrNoAudio
	}

	// Use libvpx only for tracks tagged with Matroska AlphaMode.
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".webm", ".mkv":
		switch {
		case strings.Contains(string(header), "#codec_id 0: vp9"):
			args = append(args, "-c:m:alpha_mode:1", "libvpx-vp9")
		case strings.Contains(string(header), "#codec_id 0: vp8"):
			args = append(args, "-c:m:alpha_mode:1", "libvpx")
		}
	}
	args = append(args, "-i", abs, "-map", "0:V:0", "-fps_mode", "passthrough")
	if hasAudio && !o.noAudio {
		return encodeWithAudio(abs, args, m)
	}
	return encodeVideo(args, m)
}

func encodeVideo(args []string, m *pata.Muxer) (videoInfo, error) {
	info, err := ffmpegPass(args, m, 0, 0)
	if errors.Is(err, errAlphaY4M) {
		// Only a header was consumed. Read packed RGBA from the start to
		// avoid rounding 8-bit alpha through FFmpeg's planar conversion.
		return ffmpegPass(args, m, info.Width, info.Height)
	}
	return info, err
}

func ffmpegPass(args []string, out *pata.Muxer, w, h int) (videoInfo, error) {
	filters := []string{"fps=source_fps:start_time=0"}
	if w == 0 {
		// Negotiate alpha at the same subsampling before the Y4M muxer,
		// which accepts alpha only in 4:4:4. Opaque 4:4:4 stays opaque.
		filters = append(filters, "format=yuv420p|yuva420p,format=yuv420p|yuva444p")
		args = append(args, "-strict", "-1", "-f", "yuv4mpegpipe")
	} else {
		args = append(args, "-pix_fmt", "rgba", "-f", "rawvideo")
	}
	args = append(args, "-vf", strings.Join(filters, ","))
	cmd := exec.Command("ffmpeg", append(args, "pipe:1")...)
	cmd.Stderr = os.Stderr
	src, err := cmd.StdoutPipe()
	if err != nil {
		return videoInfo{}, err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return videoInfo{}, errors.New("install ffmpeg on PATH to read this format, or supply Y4M")
		}
		return videoInfo{}, fmt.Errorf("starting ffmpeg: %w", err)
	}
	info, err := encodeFrames(src, out, w, h, w != 0)
	if err != nil && !errors.Is(err, io.EOF) {
		// A rejected header or failed output can leave FFmpeg blocked on stdout.
		_ = cmd.Process.Kill()
	}
	if waitErr := cmd.Wait(); waitErr != nil && (err == nil || errors.Is(err, io.EOF)) {
		return info, fmt.Errorf("ffmpeg failed: %w", waitErr)
	}
	return info, err
}
