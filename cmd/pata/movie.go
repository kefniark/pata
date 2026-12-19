package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/kefniark/pata"
)

// Independent pipes let the video and audio encoders consume at different
// rates. Check both processes before publishing the output.
func encodeWithAudio(path string, args []string, m *pata.Muxer) (videoInfo, error) {
	var info videoInfo
	cmd := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "file", "-i", path, "-map", "0:a:0", "-af", "aresample=48000:async=1:first_pts=0", "-ac", "2", "-f", "s16le", "pipe:1")
	cmd.Stderr = os.Stderr
	pcm, err := cmd.StdoutPipe()
	if err != nil {
		return info, err
	}
	if err = cmd.Start(); err != nil {
		return info, fmt.Errorf("starting ffmpeg for audio: %w", err)
	}
	m.PCM = pcm
	info, err = encodeVideo(args, m)
	if err == nil {
		_, err = io.Copy(io.Discard, pcm)
	}
	if err != nil {
		_ = cmd.Process.Kill()
	}
	wait := cmd.Wait()
	if err != nil {
		return info, err
	}
	if wait != nil {
		return info, fmt.Errorf("ffmpeg audio failed: %w", wait)
	}
	return info, nil
}

func (o options) decodeInput(out io.Writer, in io.Reader) (videoInfo, error) {
	file, err := pata.NewReader(in)
	if err != nil {
		return videoInfo{}, err
	}
	if !o.audio {
		return o.decodeVideo(out, file)
	}
	if !file.HasAudio {
		return videoInfo{}, pata.ErrNoAudio
	}
	buf := make([]int16, 4096)
	for i := 0; ; i++ {
		_, packet, err := file.Next()
		if err == io.EOF {
			return videoInfo{Frames: file.Frames}, nil
		}
		if err != nil {
			return videoInfo{}, err
		}
		clip, err := pata.OpenAudio(packet, file.Rate, file.Frames, i)
		if err != nil {
			return videoInfo{}, err
		}
		voice, _ := clip.At(0)
		for {
			n := voice.Read(buf)
			if n == 0 {
				break
			}
			if err := binary.Write(out, binary.LittleEndian, buf[:n]); err != nil {
				return videoInfo{}, err
			}
		}
	}
}
