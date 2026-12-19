package main

import (
	"bytes"
	"encoding/binary"

	"github.com/kefniark/pata"
)

// Strip the optional tail of a locally encoded group to time the identical
// color payload alone. The 112 selectors occupy 70 bytes.
func colorOnly(packet []byte) []byte {
	n := min(4, (int(binary.LittleEndian.Uint16(packet[10:]))+15)/16)
	end := pata.HeaderSize + 70
	for range n {
		end += 4 + int(binary.LittleEndian.Uint32(packet[end:]))
	}
	c := bytes.Clone(packet[:end])
	c[6] &^= 0x80
	binary.LittleEndian.PutUint32(c[12:], uint32(end))
	return c
}
