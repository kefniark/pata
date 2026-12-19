//go:build ignore

// Generate tiny conformance groups with Go's encoder and decoder.
package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/kefniark/pata"
	"math/rand/v2"
	"os"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	dir := os.Args[1]
	must(os.MkdirAll(dir, 0755))
	d, e := pata.New(1)
	must(e)
	defer d.Close()
	rng := rand.New(rand.NewPCG(71, 23))
	for n := 1; n <= 31; n++ {
		w, h := 16*(1+n%3), 2*(1+7*n%34)
		alpha := n%2 == 1
		data := make([]byte, n*w*h*4)
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		for i := 3; i < len(data); i += 4 {
			k := i / 4
			switch (k / 64) % 6 {
			case 0:
				data[i] = 0
			case 1:
				data[i] = 255
			case 2:
				data[i] &= 1
				data[i] *= 255
			case 3:
				data[i] = byte(k)
			case 4:
				data[i] = byte((k / 8) * 7)
			}
		}
		var b []byte
		if alpha {
			b, e = pata.EncodeGroupRGBA(data, w, h)
		} else {
			b, e = pata.EncodeGroup(data[:n*w*h*3/2], w, h)
		}
		must(e)
		sha := sha256.New()
		must(d.DecodeGroup(b, func(i int, v pata.Frame) error {
			sha.Write(v.Y)
			sha.Write(v.U)
			sha.Write(v.V)
			sha.Write(v.A)
			return nil
		}))
		name := fmt.Sprintf("tail%02d", n)
		must(os.WriteFile(dir+"/"+name+".pata", b, 0644))
		fmt.Printf("%s %x\n", name, sha.Sum(nil))
	}
}
