package pata

import (
	"encoding/binary"
	"io"
)

// PremultipliedRGBA writes R,G,B,A bytes suitable for an Ebitengine image.
// dst must have room for 4*Width*Height bytes and must not overlap the planes.
// Color conversion assumes limited-range BT.601, as used by [EncodeRGBA].
// Invalid dimensions, plane lengths or a short dst return [ErrInvalid].
func (f Frame) PremultipliedRGBA(dst []byte) error { return f.writeRGBA(dst, true) }

// StraightRGBA writes unassociated R,G,B,A bytes for export or re-encoding.
// Fully transparent pixels are black. Buffer and error rules match [Frame.PremultipliedRGBA].
func (f Frame) StraightRGBA(dst []byte) error { return f.writeRGBA(dst, false) }

func (f Frame) writeRGBA(dst []byte, premultiply bool) error {
	w, h := f.Width, f.Height
	n := w * h
	if !validDimensions(w, h) || len(dst) < 4*n || len(f.Y) != n || len(f.U) != n/4 || len(f.V) != n/4 || f.A != nil && len(f.A) != n {
		return ErrInvalid
	}
	for y := range h {
		chroma := y / 2 * (w / 2)
		for x := 0; x < w; x += 8 {
			start := y*w + x
			mask := ^uint64(0)
			if f.A != nil {
				mask = binary.LittleEndian.Uint64(f.A[start:])
				if mask == 0 {
					clear(dst[start*4 : start*4+32])
					continue
				}
			}
			p := dst[4*start : 4*start+32]
			ys := f.Y[start : start+8]
			// Each pair shares its chroma samples. Skip alpha math for opaque pairs.
			for pair := range 4 {
				k := chroma + x/2 + pair
				u, v := int(f.U[k])-128, int(f.V[k])-128
				dr, dg, db := 409*v+128, 128-100*u-208*v, 516*u+128
				first := rgb(ys[pair*2], dr, dg, db)
				second := rgb(ys[pair*2+1], dr, dg, db)
				alpha := uint16(mask)
				if alpha != 65535 {
					first = applyAlpha(first, byte(alpha), premultiply)
					second = applyAlpha(second, byte(alpha>>8), premultiply)
				}
				binary.LittleEndian.PutUint64(p[pair*8:], uint64(first)|uint64(second)<<32)
				mask >>= 16
			}
		}
	}
	return nil
}

// Pack an opaque pixel in little-endian RGBA order.
func rgb(y byte, dr, dg, db int) uint32 {
	l := 298 * (int(y) - 16)
	r := min(255, max(0, (l+dr)>>8))
	g := min(255, max(0, (l+dg)>>8))
	b := min(255, max(0, (l+db)>>8))
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16 | 0xff000000
}

func applyAlpha(col uint32, alpha byte, premultiply bool) uint32 {
	a := uint32(alpha)
	if !premultiply && a != 0 {
		return col&0xffffff | a<<24
	}
	r := ((col&255)*a + 127) / 255
	g := ((col>>8&255)*a + 127) / 255
	b := ((col>>16&255)*a + 127) / 255
	return r | g<<8 | b<<16 | a<<24
}

// EncodeRGBA accepts tightly packed, straight (unassociated) R,G,B,A bytes.
// It converts color to limited-range BT.601 and preserves alpha exactly.
// Each group with entirely opaque input uses the ordinary color format.
func EncodeRGBA(dst io.Writer, src io.Reader, width, height int) error {
	if !validDimensions(width, height) {
		return ErrInvalid
	}
	frame := make([]byte, width*height*4)
	g := newRGBAGroup(width, height, DefaultGroupFrames)
	for {
		_, err := io.ReadFull(src, frame)
		if err != nil && err != io.EOF {
			return err
		}
		if err == nil {
			g.add(frame)
		}
		if len(g.yuv) > 0 && (err == io.EOF || len(g.yuv) == cap(g.yuv)) {
			data, e := g.finish()
			if e != nil {
				return e
			}
			if e := writePacket(dst, data); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}

// EncodeGroupRGBA encodes a single independent group of 1 to MaxGroupFrames
// straight RGBA frames. The input is read only.
func EncodeGroupRGBA(pixels []byte, width, height int) ([]byte, error) {
	if !validDimensions(width, height) {
		return nil, ErrInvalid
	}
	size := width * height * 4
	count := len(pixels) / size
	if len(pixels)%size != 0 || !within(count, 1, MaxGroupFrames) {
		return nil, ErrInvalid
	}
	g := newRGBAGroup(width, height, count)
	for len(pixels) > 0 {
		g.add(pixels[:size])
		pixels = pixels[size:]
	}
	return g.finish()
}

// Convert each frame on arrival so the stream encoder never buffers a
// whole group in RGBA. The two scratch planes alternate after each frame.
type rgbaGroup struct {
	scratch              groupScratch
	width, height        int
	yuv, mask, cur, prev []byte
	transparent          bool
}

func newRGBAGroup(w, h, count int) rgbaGroup {
	n := w * h
	return rgbaGroup{width: w, height: h, yuv: make([]byte, 0, n*3/2*count), cur: make([]byte, n), prev: make([]byte, n)}
}

func (g *rgbaGroup) add(frame []byte) {
	start := len(g.yuv)
	g.yuv = g.yuv[:start+len(g.cur)*3/2]
	if rgbaToYUV(frame, g.yuv[start:], g.cur, g.width, g.height) {
		g.transparent = true
	}
	g.mask = appendAlpha(g.mask, g.cur, g.prev)
	g.cur, g.prev = g.prev, g.cur
}

func (g *rgbaGroup) finish() ([]byte, error) {
	packet, err := g.scratch.encode(g.yuv, g.width, g.height)
	if err != nil {
		return nil, err
	}
	if g.transparent {
		packet[6] |= alphaFlag
		packet = append(packet, g.mask...)
		binary.LittleEndian.PutUint32(packet[12:], uint32(len(packet)))
	}
	g.yuv, g.mask = g.yuv[:0], g.mask[:0]
	g.transparent = false
	clear(g.prev)
	return packet, nil
}

// Weight each chroma sample by coverage. Hidden RGB cannot tint an edge.
// In partially covered cells extend visible luma into clear pixels too.
func rgbaToYUV(src, dst, alpha []byte, w, h int) bool {
	n := w * h
	u, v := dst[n:n+n/4], dst[n+n/4:]
	transparent := false
	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x += 2 {
			i := y*w + x
			indices := [4]int{i, i + 1, i + w, i + w + 1}
			var r, g, b, a int
			for _, p := range indices {
				s := src[4*p : 4*p+4]
				red, green, blue, coverage := int(s[0]), int(s[1]), int(s[2]), int(s[3])
				alpha[p] = s[3]
				r += red * coverage
				g += green * coverage
				b += blue * coverage
				a += coverage
				dst[p] = luma(red, green, blue)
			}
			if a != 4*255 {
				transparent = true
			}
			if a != 0 {
				r = (r + a/2) / a
				g = (g + a/2) / a
				b = (b + a/2) / a
			}
			if a < 4*255 {
				for _, p := range indices {
					if alpha[p] == 0 {
						dst[p] = luma(r, g, b)
					}
				}
			}
			j := y/2*(w/2) + x/2
			u[j] = byte(128 + ((-38*r - 74*g + 112*b + 128) >> 8))
			v[j] = byte(128 + ((112*r - 94*g - 18*b + 128) >> 8))
		}
	}
	return transparent
}

func luma(r, g, b int) byte { return byte(16 + ((66*r + 129*g + 25*b + 128) >> 8)) }
