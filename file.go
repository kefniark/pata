package pata

import (
	"encoding/binary"
	"errors"
	"io"
	"iter"
	"slices"

	"github.com/kefniark/paku"
)

const (
	fileHeaderSize = 16
	indexEntrySize = 16
	maxFileFrames  = (1 << 20) * DefaultGroupFrames
	fileMagic      = "PATM"
)

var (
	le = binary.LittleEndian
	// ErrInvalidFile reports a malformed file or invalid timeline position.
	ErrInvalidFile = errors.New("pata: invalid movie")
	// ErrNoAudio is returned by [Clip.AudioAt] for a silent clip.
	ErrNoAudio = errors.New("pata: no audio track")
)

// Reader reads a .pata file in group order. NewReader validates the index
// before reading any payload. Its metadata fields are read-only.
type Reader struct {
	Rate     Rate
	Frames   int
	HasAudio bool
	table    []byte
	src      io.Reader
	body     []byte
}

func groupCount(frames int) int {
	return (frames + DefaultGroupFrames - 1) / DefaultGroupFrames
}

func (r *Reader) header(h []byte) (int, error) {
	if len(h) < fileHeaderSize || string(h[:4]) != fileMagic {
		return 0, ErrInvalidFile
	}
	r.Rate.Num = int(le.Uint32(h[4:]))
	r.Rate.Den = int(le.Uint32(h[8:]))
	r.Frames = int(le.Uint32(h[12:]))
	if !r.Rate.Valid() || r.Frames <= 0 || r.Frames > maxFileFrames {
		return 0, ErrInvalidFile
	}
	return groupCount(r.Frames) * indexEntrySize, nil
}

func (r *Reader) validate() error {
	r.HasAudio = le.Uint32(r.table[8:]) != 0
	offset := uint64(fileHeaderSize + len(r.table))
	for e := r.table; len(e) > 0; e = e[indexEntrySize:] {
		a, v := le.Uint32(e[8:]), le.Uint32(e[12:])
		if le.Uint64(e) != offset || (a != 0) != r.HasAudio || a > 8<<20 || v < HeaderSize || v > 192<<20 {
			return ErrInvalidFile
		}
		offset += uint64(a + v)
	}
	if r.src == nil && offset != uint64(fileHeaderSize+len(r.table))+uint64(len(r.body)) {
		return ErrInvalidFile
	}
	return nil
}

func openFile(data []byte) (*Reader, error) {
	r := new(Reader)
	n, err := r.header(data)
	if err != nil || n > len(data)-fileHeaderSize {
		return nil, ErrInvalidFile
	}
	r.table = data[fileHeaderSize : fileHeaderSize+n]
	r.body = data[fileHeaderSize+n:]
	return r, r.validate()
}

// NewReader reads the header and index from a sequential .pata stream.
// Each call to Next then reads just one group and its optional audio packet.
func NewReader(src io.Reader) (*Reader, error) {
	if src == nil {
		return nil, ErrInvalidFile
	}
	r := &Reader{src: src}
	var h [fileHeaderSize]byte
	if _, err := io.ReadFull(src, h[:]); err != nil {
		return nil, err
	}
	n, err := r.header(h[:])
	if err != nil {
		return nil, err
	}
	r.table = make([]byte, n)
	if _, err = io.ReadFull(src, r.table); err != nil {
		return nil, err
	}
	return r, r.validate()
}

// Next returns one video group for [Decoder.DecodeGroup] and its Paku
// packet for [OpenAudio]. The packet is empty for a silent file.
// Both slices are borrowed until the next call.
//
// After the last group, Next checks for trailing bytes. It returns [io.EOF]
// at a clean end and [ErrInvalidFile] for trailing data. This final check
// can block until the underlying stream ends.
func (r *Reader) Next() (video, audio []byte, err error) {
	if len(r.table) == 0 {
		if r.src != nil {
			var b [1]byte
			if n, err := io.ReadFull(r.src, b[:]); n != 0 {
				return nil, nil, ErrInvalidFile
			} else if err != io.EOF {
				return nil, nil, err
			}
		}
		return nil, nil, io.EOF
	}
	a := int(le.Uint32(r.table[8:]))
	n := a + int(le.Uint32(r.table[12:]))
	if r.src != nil {
		r.body = slices.Grow(r.body[:0], n)[:n]
		if _, err = io.ReadFull(r.src, r.body); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return nil, nil, err
		}
	}
	video, audio = r.body[a:n:n], r.body[:a:a]
	if r.src == nil {
		r.body = r.body[n:]
	}
	r.table = r.table[indexEntrySize:]
	want := DefaultGroupFrames
	if len(r.table) == 0 {
		want = (r.Frames-1)%DefaultGroupFrames + 1
	}
	if size, count, err := GroupInfo(video); err != nil || size != len(video) || count != want {
		return nil, nil, ErrInvalidFile
	}
	return video, audio, nil
}

// VideoGroups iterates over the video groups of an indexed file or
// concatenated raw groups. Each group aliases data. Keep data immutable
// while iterating and using the groups. Iteration stops on the first error.
func VideoGroups(data []byte) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		if len(data) >= 4 && string(data[:4]) == fileMagic {
			r, err := openFile(data)
			if err != nil {
				yield(nil, err)
				return
			}
			for {
				group, _, err := r.Next()
				if err == io.EOF || !yield(group, err) || err != nil {
					return
				}
			}
		}
		for rest := data; len(rest) > 0; {
			n, err := GroupSize(rest)
			if err != nil || n > len(rest) {
				yield(nil, ErrInvalid)
				return
			}
			if !yield(rest[:n:n], nil) {
				return
			}
			rest = rest[n:]
		}
	}
}

// AudioHz is the playback clock in stereo PCM frames per second.
const AudioHz = 48000

// Rate is the exact video frame rate, for example Rate{30000, 1001}.
type Rate struct{ Num, Den int }

// Valid reports whether the rate is between 1 and 240 frames per second
// with a positive numerator and denominator no greater than one million.
func (r Rate) Valid() bool {
	return r.Den >= 1 && r.Den <= 1_000_000 && r.Num >= r.Den && r.Num <= 1_000_000 && r.Num <= 240*r.Den
}

// Sample rounds an absolute frame boundary once, even at fractional rates.
func (r Rate) Sample(frame int) int64 {
	return (int64(frame)*AudioHz*int64(r.Den) + int64(r.Num/2)) / int64(r.Num)
}

// Frame inverts Sample at and between boundaries for a position in the movie.
func (r Rate) Frame(sample int64) int {
	return int((sample*int64(r.Num) + int64((r.Num-1)/2)) / (AudioHz * int64(r.Den)))
}

// Clip borrows immutable data for its lifetime and the lifetime of its players.
type Clip struct {
	rate   Rate
	frames int
	video  [][]byte
	audio  []*paku.StereoClip
}

// HasAudio reports whether the clip contains a stereo Paku track.
func (c *Clip) HasAudio() bool { return c.audio != nil }

// Rate returns the video frame rate stored in the file.
func (c *Clip) Rate() Rate { return c.rate }

// Frames returns the number of video frames in display order.
func (c *Clip) Frames() int { return c.frames }

// Samples returns the duration in [AudioHz] clock ticks, even for silent clips.
func (c *Clip) Samples() int64 { return c.rate.Sample(c.frames) }

// Open checks the complete index, video group headers and audio packets.
// Video payloads are decoded on demand. Use trusted game assets.
func Open(data []byte) (*Clip, error) {
	r, err := openFile(data)
	if err != nil {
		return nil, err
	}
	groups := groupCount(r.Frames)
	c := &Clip{rate: r.Rate, frames: r.Frames, video: make([][]byte, groups)}
	if r.HasAudio {
		c.audio = make([]*paku.StereoClip, groups)
	}
	for i := range groups {
		video, packet, err := r.Next()
		if err != nil {
			return nil, err
		}
		c.video[i] = video
		if r.HasAudio {
			c.audio[i], err = OpenAudio(packet, c.rate, c.frames, i)
			if err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}

// OpenAudio opens a Paku packet for a zero-based group index. Pass the
// file rate and total frame count so it can check the packet duration.
// Keep packet immutable for the lifetime of the returned clip. Copy a
// packet from [Reader.Next] if it must survive the next read.
func OpenAudio(packet []byte, rate Rate, frames, group int) (*paku.StereoClip, error) {
	if !rate.Valid() || frames < 1 || frames > maxFileFrames || group < 0 || group >= groupCount(frames) {
		return nil, ErrInvalidFile
	}
	first := group * DefaultGroupFrames
	last := min(first+DefaultGroupFrames, frames)
	audio, err := paku.OpenStereo(packet)
	if err != nil || audio.Rate() != AudioHz || int64(audio.Samples()) != rate.Sample(last)-rate.Sample(first) {
		return nil, ErrInvalidFile
	}
	return audio, nil
}

// VideoReader returns the concatenated raw video groups without the file
// header, index or audio packets. Keep the clip data immutable while reading.
func (c *Clip) VideoReader() io.Reader {
	return &videoReader{groups: c.video}
}

type videoReader struct {
	groups [][]byte
	pos    int
}

func (r *videoReader) Read(dst []byte) (int, error) {
	if len(r.groups) == 0 {
		return 0, io.EOF
	}
	n := copy(dst, r.groups[0][r.pos:])
	r.pos += n
	if r.pos == len(r.groups[0]) {
		r.groups = r.groups[1:]
		r.pos = 0
	}
	return n, nil
}

// Muxer accepts one complete encoded video group per Write. Body is empty
// seekable scratch space. PCM is nil for silent video, otherwise stereo PCM16LE at AudioHz.
// Video determines duration. Short audio is zero-padded, excess is left unread.
type Muxer struct {
	Rate   Rate
	PCM    io.Reader
	Body   io.ReadWriteSeeker
	frames int
	size   uint64
	index  []byte
}

// Write appends one raw group and its optional audio packet to the body.
// Only the last group may have fewer than [DefaultGroupFrames] frames.
func (m *Muxer) Write(video []byte) (int, error) {
	size, n, err := GroupInfo(video)
	if err != nil || size != len(video) || n < 1 || n > DefaultGroupFrames || m.frames%DefaultGroupFrames != 0 || m.frames+n > maxFileFrames || !m.Rate.Valid() {
		return 0, ErrInvalidFile
	}
	if m.frames != 0 && (m.PCM == nil) != (le.Uint32(m.index[8:]) == 0) {
		return 0, ErrInvalidFile
	}
	audio, err := m.audioPacket(n)
	if err != nil {
		return 0, err
	}
	for _, p := range [][]byte{audio, video} {
		if len(p) == 0 {
			continue
		}
		if err := writePacket(m.Body, p); err != nil {
			return 0, err
		}
	}
	m.index = le.AppendUint64(m.index, m.size)
	m.index = le.AppendUint32(m.index, uint32(len(audio)))
	m.index = le.AppendUint32(m.index, uint32(len(video)))
	m.frames += n
	m.size += uint64(len(audio) + len(video))
	return len(video), nil
}

// Finish writes a front index followed by the interleaved packets.
func (m *Muxer) Finish(out io.Writer) error {
	if m.frames == 0 {
		return ErrInvalidFile
	}
	if _, err := m.Body.Seek(0, io.SeekStart); err != nil {
		return err
	}
	h := append([]byte(fileMagic), make([]byte, fileHeaderSize-4)...)
	le.PutUint32(h[4:], uint32(m.Rate.Num))
	le.PutUint32(h[8:], uint32(m.Rate.Den))
	le.PutUint32(h[12:], uint32(m.frames))
	h = append(h, m.index...)
	for i := fileHeaderSize; i < len(h); i += indexEntrySize {
		le.PutUint64(h[i:], le.Uint64(h[i:])+uint64(len(h)))
	}
	if err := writePacket(out, h); err != nil {
		return err
	}
	_, err := io.CopyN(out, m.Body, int64(m.size))
	return err
}

func (m *Muxer) audioPacket(n int) ([]byte, error) {
	if m.PCM == nil {
		return nil, nil
	}
	samples := int(m.Rate.Sample(m.frames+n) - m.Rate.Sample(m.frames))
	raw := make([]byte, samples*4)
	got, err := io.ReadFull(m.PCM, raw)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	if got%4 != 0 {
		return nil, io.ErrUnexpectedEOF
	}
	pcm := make([]int16, 2*samples)
	for i := range pcm {
		pcm[i] = int16(le.Uint16(raw[2*i:]))
	}
	return paku.EncodeStereo(pcm, AudioHz)
}
