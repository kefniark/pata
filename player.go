package pata

import (
	"io"
	"iter"
	"runtime"
	"sync"

	"github.com/kefniark/paku"
)

// Player delivers decoded frames to the game thread. Do not copy it.
// Poll and Close return ErrBusy on concurrent or recursive calls.
type Player struct {
	mu      sync.Mutex
	ready   chan Frame
	release chan struct{}
	err     error // published by closing ready
}

// NewPlayer decodes the video track of a resident .pata file or raw groups.
// Use Open to synchronize sound or seek on the file timeline.
// Keep data immutable until Close returns. The producer counts as one of
// the requested 1–4 workers. Close the player even if playback stops early.
func NewPlayer(data []byte, workers int) (*Player, error) {
	return startPlayer(VideoGroups(data), workers, false)
}

// NewBufferedPlayer decodes ahead into two presentation slots. It holds
// the first frame until the second is ready or the stream ends. This
// adds startup latency and helps absorb variation in decode time.
// The input and worker rules of [NewPlayer] apply. Frames are still
// borrowed only for the duration of each [Player.Poll] callback.
func NewBufferedPlayer(data []byte, workers int) (*Player, error) {
	return startPlayer(VideoGroups(data), workers, true)
}

func startPlayer(groups iter.Seq2[[]byte, error], workers int, buffered bool) (*Player, error) {
	depth := 1
	var d *Decoder
	var err error
	if buffered {
		depth = 2
		d, err = NewBufferedDecoder(workers)
	} else {
		d, err = New(workers)
	}
	if err != nil {
		return nil, err
	}
	p := &Player{ready: make(chan Frame, depth), release: make(chan struct{}, depth)}
	go func() {
		defer close(p.ready)
		defer d.Close()
		emit := p.offer
		if buffered {
			b := buffer{player: p}
			emit = b.offer
			defer b.flush()
		}
		for group, err := range groups {
			if err == nil {
				err = d.DecodeGroup(group, emit)
			}
			if err != nil {
				p.err = err
				return
			}
		}
		p.err = io.EOF
	}()
	return p, nil
}

// The decoder can work on a third picture while the game consumes the
// first two. Poll releases the slots in the same order they were filled.
type buffer struct {
	player *Player
	slots  [2]Frame
	count  int
}

func snapshot(dst *Frame, src Frame) {
	// The YUV planes survive two more callbacks. The decoder updates
	// alpha in place, so the mask still needs a slot-local copy.
	mask := dst.A
	*dst = src
	if src.A != nil {
		dst.A = append(mask[:0], src.A...)
	}
}

func (b *buffer) offer(_ int, f Frame) error {
	p := b.player
	if b.count >= len(b.slots) {
		if _, ok := <-p.release; !ok {
			return ErrClosed
		}
	}
	// The second frame is decoded. Let the game use the first slot
	// even when the decoder shares a single Go processor with the game.
	if b.count == 1 {
		p.ready <- b.slots[0]
		runtime.Gosched()
	}
	slot := &b.slots[b.count%len(b.slots)]
	snapshot(slot, f)
	b.count++
	if b.count >= 2 {
		p.ready <- *slot
	}
	return nil
}

// Deliver a lone frame even if the stream ended with an error.
func (b *buffer) flush() {
	if b.count == 1 {
		b.player.ready <- b.slots[0]
	}
}

// Hold the decoder callback open so neither pixels nor alpha can be reused.
func (p *Player) offer(_ int, f Frame) error {
	p.ready <- f
	if _, ok := <-p.release; !ok {
		return ErrClosed
	}
	return nil
}

// Poll calls use on the caller's goroutine if a frame is ready. Upload or
// copy the read-only planes before returning. On (false, nil), draw the last
// texture again. Poll never waits for decoding and never skips a frame.
// The caller controls presentation timing. End of clip returns io.EOF.
func (p *Player) Poll(use func(Frame)) (bool, error) {
	if !p.mu.TryLock() {
		return false, ErrBusy
	}
	defer p.mu.Unlock()
	if p.release == nil {
		return false, ErrClosed
	}
	if use == nil {
		return false, ErrInvalid
	}
	select {
	case f, ok := <-p.ready:
		if !ok {
			return false, p.err
		}
		defer func() { p.release <- struct{}{} }()
		use(f)
		return true, nil
	default:
		return false, nil
	}
}

// Close stops playback and joins the decoder, including any work in flight.
// It is safe to call more than once. Call it outside the Poll callback.
func (p *Player) Close() error {
	if !p.mu.TryLock() {
		return ErrBusy
	}
	defer p.mu.Unlock()
	if p.release != nil {
		close(p.release)
		// Drain any pending frame and wait for decoder shutdown.
		for range p.ready {
		}
		p.release = nil
	}
	return nil
}

// Audio is a single-owner cursor. Its Read method needs no heap storage.
type Audio struct {
	clip  *Clip
	index int
	voice paku.StereoVoice
}

// AudioAt starts a stereo cursor at a zero-based PCM frame offset.
// A position equal to [Clip.Samples] opens an exhausted cursor.
// Silent clips return [ErrNoAudio].
func (c *Clip) AudioAt(sample int64) (*Audio, error) {
	if !c.HasAudio() {
		return nil, ErrNoAudio
	}
	if sample < 0 || sample > c.Samples() {
		return nil, ErrInvalidFile
	}
	a := &Audio{clip: c, index: len(c.audio)}
	if sample < c.Samples() {
		a.index = c.rate.Frame(sample) / DefaultGroupFrames
		a.voice, _ = c.audio[a.index].At(int(sample - c.rate.Sample(a.index*DefaultGroupFrames)))
	}
	return a, nil
}

// Read writes interleaved left and right samples in complete pairs.
// It returns the number of int16 values written, or zero at the end
// or if dst cannot hold a pair. Divide the result by two for clock ticks.
func (a *Audio) Read(dst []int16) int {
	n := 0
	for len(dst)-n >= 2 && a.index < len(a.clip.audio) {
		n += a.voice.Read(dst[n:])
		if len(dst)-n < 2 {
			break
		}
		a.index++
		if a.index < len(a.clip.audio) {
			a.voice, _ = a.clip.audio[a.index].At(0)
		}
	}
	return n
}

// Video owns a two-frame player. Use it on a single presentation thread.
type Video struct {
	player *Player
	clip   *Clip
	next   int
	last   int64
}

// VideoAt starts buffered playback at the group containing sample, a
// PCM frame position in [0, c.Samples()). Poll at that position until
// the first picture is ready, then start the audio device. Call
// [Video.Close] when finished, including after a playback error.
func (c *Clip) VideoAt(sample int64, workers int) (*Video, error) {
	if sample < 0 || sample >= c.Samples() {
		return nil, ErrInvalidFile
	}
	i := c.rate.Frame(sample) / DefaultGroupFrames
	p, err := startPlayer(func(yield func([]byte, error) bool) {
		for _, group := range c.video[i:] {
			if !yield(group, nil) {
				return
			}
		}
	}, workers, true)
	if err != nil {
		return nil, err
	}
	return &Video{p, c, i * DefaultGroupFrames, sample}, nil
}

// Poll presents at most one frame for the audible PCM frame position.
// The sample position must never decrease. Hold it steady to pause.
// To seek backward, close the video and create fresh cursors.
//
// The callback receives an absolute video frame index and a borrowed
// [Frame]. Poll skips presentation of stale frames while still decoding
// them as references. On (false, nil), draw the previous texture again.
// At the end of the timeline Poll returns [io.EOF].
func (v *Video) Poll(sample int64, show func(int, Frame)) (bool, error) {
	if sample < v.last || show == nil {
		return false, ErrInvalidFile
	}
	if sample >= v.clip.Samples() {
		return false, io.EOF
	}
	v.last = sample
	due := v.clip.rate.Frame(sample)
	for v.next <= due {
		i := v.next
		ok, err := v.player.Poll(func(f Frame) {
			if i == due {
				show(i, f)
			}
		})
		if !ok {
			return false, err
		}
		v.next++
		if i == due {
			return true, nil
		}
	}
	return false, nil
}

// Close stops the player and waits for its workers. It is safe to repeat.
// Call it outside the [Video.Poll] callback.
func (v *Video) Close() error { return v.player.Close() }
