// Package goimage is Go's image/png and golang.org/x/image/draw over flat
// buffers, the reference model modules/image's laws compare against while
// Go is the backend. A buffer is the layout modules/image's raster uses:
// rows of Width pixels, Channels samples each (1 gray, 2 gray and alpha,
// 3 RGB, 4 RGBA), of Bytes bytes each (1, or 2 big-endian), alpha
// straight.
package goimage

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"

	"golang.org/x/image/draw"
)

// Raster is pixels in a fixed form: 8 bytes a pixel, red, green, blue and
// alpha as 16-bit big-endian samples. Decode gives them straight; Scale
// gives them premultiplied, as Go's draw computes them.
type Raster struct {
	Width  int
	Height int
	Pix    []byte
}

var errShape = errors.New("goimage: the buffer's length is not its shape's")

func put16(out []byte, i int, r, g, b, a uint32) {
	out[i] = byte(r >> 8)
	out[i+1] = byte(r)
	out[i+2] = byte(g >> 8)
	out[i+3] = byte(g)
	out[i+4] = byte(b >> 8)
	out[i+5] = byte(b)
	out[i+6] = byte(a >> 8)
	out[i+7] = byte(a)
}

func straight(c color.Color) (uint32, uint32, uint32, uint32) {
	switch v := c.(type) {
	case color.NRGBA:
		return uint32(v.R) * 0x101, uint32(v.G) * 0x101, uint32(v.B) * 0x101, uint32(v.A) * 0x101
	case color.NRGBA64:
		return uint32(v.R), uint32(v.G), uint32(v.B), uint32(v.A)
	case color.Gray:
		y := uint32(v.Y) * 0x101
		return y, y, y, 0xffff
	case color.Gray16:
		return uint32(v.Y), uint32(v.Y), uint32(v.Y), 0xffff
	case color.RGBA:
		if v.A == 0xff {
			return uint32(v.R) * 0x101, uint32(v.G) * 0x101, uint32(v.B) * 0x101, 0xffff
		}
	case color.RGBA64:
		if v.A == 0xffff {
			return uint32(v.R), uint32(v.G), uint32(v.B), 0xffff
		}
	}
	n := color.NRGBA64Model.Convert(c).(color.NRGBA64)
	return uint32(n.R), uint32(n.G), uint32(n.B), uint32(n.A)
}

// DecodePNG is data decoded by Go's image/png, as straight RGBA64.
func DecodePNG(data []byte) (Raster, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return Raster{}, err
	}
	b := img.Bounds()
	out := make([]byte, b.Dx()*b.Dy()*8)
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := straight(img.At(x, y))
			put16(out, i, r, g, bl, a)
			i += 8
		}
	}
	return Raster{Width: b.Dx(), Height: b.Dy(), Pix: out}, nil
}

func sample(pix []byte, at, size int) uint32 {
	if size == 2 {
		return uint32(pix[at])<<8 | uint32(pix[at+1])
	}
	return uint32(pix[at]) * 0x101
}

func goImage(width, height, channels, size int, pix []byte) (image.Image, error) {
	if width < 0 || height < 0 || channels < 1 || channels > 4 || size < 1 || size > 2 || len(pix) != width*height*channels*size {
		return nil, errShape
	}
	r := image.Rect(0, 0, width, height)
	if channels == 1 && size == 1 {
		return &image.Gray{Pix: append([]byte(nil), pix...), Stride: width, Rect: r}, nil
	}
	if channels == 1 {
		return &image.Gray16{Pix: append([]byte(nil), pix...), Stride: width * 2, Rect: r}, nil
	}
	out := image.NewNRGBA64(r)
	for p := 0; p < width*height; p++ {
		at := p * channels * size
		var cr, cg, cb, ca uint32
		switch channels {
		case 2:
			cr = sample(pix, at, size)
			cg, cb = cr, cr
			ca = sample(pix, at+size, size)
		case 3:
			cr, cg, cb = sample(pix, at, size), sample(pix, at+size, size), sample(pix, at+2*size, size)
			ca = 0xffff
		default:
			cr, cg, cb = sample(pix, at, size), sample(pix, at+size, size), sample(pix, at+2*size, size)
			ca = sample(pix, at+3*size, size)
		}
		put16(out.Pix, p*8, cr, cg, cb, ca)
	}
	if size == 1 {
		n := image.NewNRGBA(r)
		for p := 0; p < width*height; p++ {
			for c := 0; c < 4; c++ {
				n.Pix[p*4+c] = out.Pix[p*8+2*c]
			}
		}
		return n, nil
	}
	return out, nil
}

// EncodePNG is pix encoded by Go's image/png at its default compression.
func EncodePNG(width, height, channels, size int, pix []byte) ([]byte, error) {
	img, err := goImage(width, height, channels, size, pix)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Scale is the rectangle x0, y0 to x1, y1 of pix scaled to dw by dh with
// draw.Src by x/image/draw's NearestNeighbor (filter 0), BiLinear (1) or
// CatmullRom (2), as premultiplied RGBA64.
func Scale(width, height, channels, size int, pix []byte, x0, y0, x1, y1, dw, dh, filter int) (Raster, error) {
	src, err := goImage(width, height, channels, size, pix)
	if err != nil {
		return Raster{}, err
	}
	sr := image.Rect(x0, y0, x1, y1)
	if !sr.In(src.Bounds()) || dw < 0 || dh < 0 {
		return Raster{}, errShape
	}
	dst := image.NewRGBA64(image.Rect(0, 0, dw, dh))
	var s draw.Scaler
	switch filter {
	case 0:
		s = draw.NearestNeighbor
	case 1:
		s = draw.BiLinear
	default:
		s = draw.CatmullRom
	}
	s.Scale(dst, dst.Bounds(), src, sr, draw.Src, nil)
	return Raster{Width: dw, Height: dh, Pix: dst.Pix}, nil
}
