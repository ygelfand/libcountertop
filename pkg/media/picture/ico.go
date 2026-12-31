package picture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
)

const (
	icoMost   = 4 << 20
	icoEntry  = 16
	icoHeader = 6
	dibHeader = 40
)

var errICO = errors.New("picture: malformed ico")

func init() { image.RegisterFormat("ico", "\x00\x00\x01\x00", decodeICO, configICO) }

// largest is the data of an ico file's biggest picture.
func largest(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, icoMost))
	if err != nil {
		return nil, err
	}
	if len(b) < icoHeader {
		return nil, errICO
	}
	n := int(binary.LittleEndian.Uint16(b[4:]))
	if n == 0 || len(b) < icoHeader+n*icoEntry {
		return nil, errICO
	}
	var best []byte
	most := 0
	for i := range n {
		e := b[icoHeader+i*icoEntry:]
		side := int(e[0])
		if side == 0 {
			side = 256
		}
		size, at := uint64(
			binary.LittleEndian.Uint32(e[8:]),
		), uint64(
			binary.LittleEndian.Uint32(e[12:]),
		)
		if at+size > uint64(len(b)) || size < dibHeader {
			continue
		}
		if rank := side<<8 | int(e[6]); rank > most {
			most, best = rank, b[at:at+size]
		}
	}
	if best == nil {
		return nil, errICO
	}
	return best, nil
}

func isPNG(b []byte) bool { return bytes.HasPrefix(b, []byte("\x89PNG")) }

func configICO(r io.Reader) (image.Config, error) {
	b, err := largest(r)
	if err != nil {
		return image.Config{}, err
	}
	if isPNG(b) {
		return png.DecodeConfig(bytes.NewReader(b))
	}
	w, h, _, err := dib(b)
	return image.Config{ColorModel: color.NRGBAModel, Width: w, Height: h}, err
}

func dib(b []byte) (w, h, bits int, err error) {
	w = int(int32(binary.LittleEndian.Uint32(b[4:])))
	h = int(int32(binary.LittleEndian.Uint32(b[8:]))) / 2
	bits = int(binary.LittleEndian.Uint16(b[14:]))
	if binary.LittleEndian.Uint32(b) != dibHeader || w < 1 || h < 1 || w > 256 || h > 256 {
		return 0, 0, 0, errICO
	}
	return w, h, bits, nil
}

func decodeICO(r io.Reader) (image.Image, error) {
	b, err := largest(r)
	if err != nil {
		return nil, err
	}
	if isPNG(b) {
		return png.Decode(bytes.NewReader(b))
	}
	w, h, bits, err := dib(b)
	if err != nil {
		return nil, err
	}
	var palette []byte
	b = b[dibHeader:]
	switch bits {
	case 24, 32:
	case 1, 4, 8:
		n := 4 << bits
		if len(b) < n {
			return nil, errICO
		}
		palette, b = b[:n], b[n:]
	default:
		return nil, errICO
	}
	row, maskRow := (w*bits+31)/32*4, (w+31)/32*4
	if len(b) < row*h {
		return nil, errICO
	}
	mask := b[row*h:]
	if len(mask) < maskRow*h {
		mask = nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	clear := true
	for y := range h {
		line := b[(h-1-y)*row:]
		for x := range w {
			var c []byte
			a := byte(0xff)
			switch bits {
			case 32:
				c = line[4*x:]
				a = c[3]
			case 24:
				c = line[3*x:]
			default:
				shift := 8 - bits - x*bits%8
				c = palette[4*int(line[x*bits/8]>>shift&(1<<bits-1)):]
			}
			clear = clear && a == 0
			copy(out.Pix[out.PixOffset(x, y):], []byte{c[2], c[1], c[0], a})
		}
	}
	if mask == nil || bits == 32 && !clear {
		return out, nil
	}
	for y := range h {
		line := mask[(h-1-y)*maskRow:]
		for x := range w {
			a := byte(0xff)
			if line[x/8]>>(7-x%8)&1 == 1 {
				a = 0
			}
			out.Pix[out.PixOffset(x, y)+3] = a
		}
	}
	return out, nil
}
