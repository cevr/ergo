// Command pngdecode decodes a PNG file with Go's image/png and prints its
// size: the control the decode receipt (docs/receipts/image-decode.md)
// counts instructions against. "pngdecode -write FILE" writes the
// receipt's input: a 1000x1000 RGBA image of gradients and seeded noise,
// encoded by Go's png.Encode at its default level.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-write" {
		if err := write(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	b := img.Bounds()
	fmt.Printf("%s: %dx%d\n", os.Args[1], b.Dx(), b.Dy())
}

func write(path string) error {
	img := image.NewNRGBA(image.Rect(0, 0, 1000, 1000))
	seed := uint32(2463534242)
	for y := 0; y < 1000; y++ {
		for x := 0; x < 1000; x++ {
			seed ^= seed << 13
			seed ^= seed >> 17
			seed ^= seed << 5
			n := uint8(seed & 15)
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x/4) + n, G: uint8(y/4) + n, B: uint8((x+y)/8) + n, A: 255 - uint8(x*y/4000)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
