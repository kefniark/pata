// A transparent Pata sprite with a looping Paku soundtrack, entirely in Go.
package main

import (
	"bytes"
	"encoding/binary"
	_ "image/png"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/kefniark/pata"
)

const width, height = 960, 540

type game struct {
	clip               *pata.Clip
	sound              *audio.Player
	video              *pata.Video
	sky, track, runner *ebiten.Image
	pixels             []byte
	clock              int64
	started            bool
}

// Decode this short soundtrack once. Ebitengine expects stereo PCM16LE.
func soundtrack(clip *pata.Clip) (*audio.Player, error) {
	voice, err := clip.AudioAt(0)
	if err != nil {
		return nil, err
	}
	pcm := make([]int16, 2*clip.Samples())
	if voice.Read(pcm) != len(pcm) {
		return nil, pata.ErrInvalidFile
	}
	data := make([]byte, 2*len(pcm))
	if _, err := binary.Encode(data, binary.LittleEndian, pcm); err != nil {
		return nil, err
	}
	loop := audio.NewInfiniteLoop(bytes.NewReader(data), int64(len(data)))
	return audio.NewContext(pata.AudioHz).NewPlayer(loop)
}

func (g *game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyM) {
		g.sound.SetVolume(1 - g.sound.Volume())
	}
	if g.started && (inpututil.IsKeyJustPressed(ebiten.KeySpace) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)) {
		if g.sound.IsPlaying() {
			g.sound.Pause()
		} else {
			g.sound.Play()
		}
	}

	// Position keeps increasing across audio loops. Start a fresh video
	// cursor at each wrap, leaving the previous texture up until ready.
	length := g.clip.Samples()
	clock := max(g.clock, g.sound.Position().Microseconds()*pata.AudioHz/1_000_000)
	sample := clock % length
	if g.video == nil || clock/length != g.clock/length {
		if g.video != nil {
			g.video.Close()
		}
		video, err := g.clip.VideoAt(sample, 2)
		if err != nil {
			return err
		}
		g.video = video
	}
	g.clock = clock

	// Poll borrows the planes only for this callback. Reuse both buffers.
	var uploadErr error
	shown, err := g.video.Poll(sample, func(_ int, f pata.Frame) {
		if g.runner == nil {
			g.runner = ebiten.NewImage(f.Width, f.Height)
			g.pixels = make([]byte, 4*f.Width*f.Height)
		}
		uploadErr = f.PremultipliedRGBA(g.pixels)
		if uploadErr == nil {
			g.runner.WritePixels(g.pixels)
		}
	})
	if err != nil {
		return err
	}
	if uploadErr != nil {
		return uploadErr
	}
	if shown && !g.started {
		g.sound.Play()
		g.started = true
	}
	return nil
}

func (g *game) Draw(screen *ebiten.Image) {
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(2, 2)
	screen.DrawImage(g.sky, &op)
	// Tile the moving rooftop behind the transparent movie.
	offset := g.clock * 2 * width / g.clip.Samples() % width
	op.GeoM.Translate(-float64(offset), 0)
	screen.DrawImage(g.track, &op)
	op.GeoM.Translate(width, 0)
	screen.DrawImage(g.track, &op)
	if g.runner != nil {
		op.GeoM.Reset()
		op.GeoM.Translate(160, 60)
		screen.DrawImage(g.runner, &op)
	}
}

func (*game) Layout(_, _ int) (int, int) { return width, height }

func run() error {
	data, err := os.ReadFile("../../site/assets/flight.pata")
	if err != nil {
		return err
	}
	g := &game{}
	if g.clip, err = pata.Open(data); err != nil {
		return err
	}
	if g.sky, _, err = ebitenutil.NewImageFromFile("../assets/sky.png"); err != nil {
		return err
	}
	if g.track, _, err = ebitenutil.NewImageFromFile("../assets/track.png"); err != nil {
		return err
	}
	if g.sound, err = soundtrack(g.clip); err != nil {
		return err
	}
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowTitle("Pata + Paku  /  Ebitengine      Space: Play or pause      M: Mute      Esc: Exit")
	err = ebiten.RunGame(g)
	g.sound.PauseAndStopReading()
	if g.video != nil {
		g.video.Close()
	}
	return err
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
