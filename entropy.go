package pata

import (
	_ "embed"
	"encoding/binary"
)

const (
	ansBase         = 1 << 16
	probabilityBits = 14
	total           = 1 << probabilityBits
)

// Each band has two rANS states. Flags and coefficient tokens use coded.
// Unmodeled suffix bits use literal. Both states draw 16-bit words from
// data in decode order, so even a literal read can affect the next token.
type reader struct {
	book           book
	data           []byte
	coded, literal uint32
	prob           [len(initial)]uint16
}

func (r *reader) start(payload []byte) {
	r.prob = initial
	r.coded = binary.LittleEndian.Uint32(payload)
	r.literal = binary.LittleEndian.Uint32(payload[4:])
	r.data = payload[8:]
}

func (r *reader) refill(x uint32) uint32 {
	if x < ansBase {
		require(len(r.data) >= 2)
		x = x<<16 | uint32(binary.LittleEndian.Uint16(r.data))
		r.data = r.data[2:]
	}
	return x
}

func (r *reader) raw(n int) int {
	x := r.literal
	r.literal = r.refill(x >> n)
	return int(x & (1<<n - 1))
}

func (r *reader) bit(id int) int {
	p := uint32(r.prob[id])
	x := r.coded
	slot := x & (total - 1)
	cut := (x >> probabilityBits) * p

	// p is the frequency of zero. Move it 1/32 toward the observed bit.
	if slot < p {
		r.prob[id] = uint16(p + (total-p)/32)
		r.coded = r.refill(cut + slot)
		return 0
	}
	r.prob[id] = uint16(p - p/32)
	r.coded = r.refill(x - cut - p)
	return 1
}

// The caller has consumed the leading one of a nonzero magnitude.
// Its unary prefix is capped at 15 bits.
func (r *reader) nonzero(id int) int {
	// Magnitudes 1 and 2 have no literal bits.
	if r.bit(id+1) == 0 {
		return 1 + r.bit(id+10)
	}
	k := 2
	for r.bit(id+min(k, 8)) != 0 {
		k++
		require(k <= 15)
	}
	prefix := 2 + r.bit(id+9+min(k, 3))
	return (prefix<<(k-1) | r.raw(k-1)) - 1
}

func (r *reader) delta(id int) int {
	if r.bit(id) == 0 {
		return 0
	}
	v := r.nonzero(id)
	return v * (1 - 2*r.bit(id+13))
}

// PATA v1 uses 32 tables of 128 slots. Each slot holds the frequency,
// offset within the interval and three-bit token, in that order.
//
//go:embed decoders/bank.bin
var bank string

func lookup(table, slot int) (freq, offset, token byte) {
	i := 3 * (table*128 + slot)
	return bank[i], bank[i+1], bank[i+2]
}

type book [112]byte

const selectorBytes = len(book{}) * 5 / 8

// Unpack once per group. A local zero byte pads the last 16-bit load.
func (b *book) load(data []byte) []byte {
	require(len(data) >= selectorBytes)
	var packed [selectorBytes + 1]byte
	copy(packed[:selectorBytes], data)
	for ctx := range b {
		b[ctx] = packedValue(packed[:], ctx, 5)
	}
	return data[selectorBytes:]
}

// One state transition decodes a token and its sign. The low seven bits
// select a slot in the context's table. Bit seven selects the sign.
func (r *reader) symbol(ctx int) (token, sign int) {
	x := r.coded
	freq, offset, sym := lookup(int(r.book[ctx]), int(x&127))
	r.coded = r.refill((x>>8)*uint32(freq) + uint32(offset))
	return int(sym), int(x >> 7 & 1)
}

const (
	alphaFlag  = 0x80
	alphaSpan  = 32 // width is divisible by 16 and height is even
	alphaSkip  = 0
	alphaFill  = 1
	alphaMask  = 2
	alphaRaw   = 3
	alphaShort = 32 // opcodes 32..63 fill 1..32 samples with the next byte
)

// Each group starts with a clear plane. Skip preserves the last displayed
// frame in place. A frame ends when exactly width*height pixels are covered.
func readAlpha(data, dst []byte) []byte {
	for len(dst) > 0 {
		require(len(data) > 0)
		op := data[0]
		data = data[1:]
		n := alphaSpan
		if op <= alphaFill {
			require(len(data) >= 2)
			n *= int(binary.LittleEndian.Uint16(data))
			require(n != 0)
			data = data[2:]
		} else if op >= alphaShort {
			n = int(op) - alphaShort + 1
			require(n <= alphaSpan)
			op = alphaFill
		}
		require(n <= len(dst))
		p := dst[:n]
		switch op {
		case alphaSkip:
		case alphaFill:
			require(len(data) > 0)
			for i := range p {
				p[i] = data[0]
			}
			data = data[1:]
		case alphaMask:
			require(len(data) >= 4)
			mask := binary.LittleEndian.Uint32(data)
			for i := range p {
				p[i] = 0 - byte(mask>>i&1)
			}
			data = data[4:]
		case alphaRaw:
			require(len(data) >= alphaSpan)
			copy(p, data[:alphaSpan])
			data = data[alphaSpan:]
		default:
			// A seed and 32 zigzag-encoded first differences, packed low bits first.
			k := op - alphaRaw
			require(k <= 7)
			size := 1 + 4*int(k)
			require(len(data) >= size)
			prev := data[0]
			// One extra byte makes the final two-byte read safe.
			var packed [4*7 + 1]byte
			copy(packed[:], data[1:size])
			for i := range p {
				v := packedValue(packed[:], i, int(k))
				prev += v>>1 ^ (0 - (v & 1))
				p[i] = prev
			}
			data = data[size:]
		}
		dst = dst[n:]
	}
	return data
}
