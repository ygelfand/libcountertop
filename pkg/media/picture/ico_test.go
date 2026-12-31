package picture

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func ico(pictures ...[]byte) []byte {
	b := []byte{0, 0, 1, 0, byte(len(pictures)), 0}
	at := icoHeader + icoEntry*len(pictures)
	for i, p := range pictures {
		b = append(b, byte(i+1), byte(i+1), 0, 0, 1, 0, 32, 0)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(p)))
		b = binary.LittleEndian.AppendUint32(b, uint32(at))
		at += len(p)
	}
	return append(b, bytes.Join(pictures, nil)...)
}

func bitmap(w, h, bits int, rest ...byte) []byte {
	b := make([]byte, dibHeader)
	binary.LittleEndian.PutUint32(b, dibHeader)
	binary.LittleEndian.PutUint32(b[4:], uint32(w))
	binary.LittleEndian.PutUint32(b[8:], uint32(2*h))
	binary.LittleEndian.PutUint16(b[14:], uint16(bits))
	return append(b, rest...)
}

func TestIconsDecode(t *testing.T) {
	red, blue, none := color.NRGBA{0xff, 0, 0, 0xff}, color.NRGBA{0, 0, 0xff, 0xff}, color.NRGBA{}
	var inside bytes.Buffer
	dot := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	dot.SetNRGBA(0, 0, blue)
	if err := png.Encode(&inside, dot); err != nil {
		t.Fatal(err)
	}
	small := bitmap(1, 1, 32, 0, 0, 0xff, 0xff, 0, 0, 0, 0)
	for name, c := range map[string]struct {
		file []byte
		want [][]color.NRGBA
	}{
		"32 bit, bottom row first": {
			ico(bitmap(1, 2, 32, 0xff, 0, 0, 0xff, 0, 0, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0)),
			[][]color.NRGBA{{red}, {blue}},
		},
		"24 bit with a mask": {
			ico(bitmap(2, 1, 24, 0, 0, 0xff, 0xff, 0, 0, 0, 0, 0x40, 0, 0, 0)),
			[][]color.NRGBA{{red, none}},
		},
		"1 bit": {
			ico(bitmap(2, 1, 1, 0, 0, 0xff, 0, 0xff, 0, 0, 0, 0x40, 0, 0, 0, 0, 0, 0, 0)),
			[][]color.NRGBA{{red, blue}},
		},
		"the larger one, a png": {ico(small, inside.Bytes()), [][]color.NRGBA{{blue}}},
	} {
		img, err := Decode(c.file, image.Pt(64, 64), Fast)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for y, row := range c.want {
			for x, want := range row {
				got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				if got.A == 0 && want.A == 0 {
					continue
				}
				if got != want {
					t.Errorf("%s: pixel %d,%d is %v, want %v", name, x, y, got, want)
				}
			}
		}
	}
}

func FuzzIcon(f *testing.F) {
	f.Add(ico(bitmap(2, 1, 24, 0, 0, 0xff, 0xff, 0, 0, 0, 0, 0x40, 0, 0, 0)))
	f.Add(ico(bitmap(2, 1, 1, 0, 0, 0xff, 0, 0xff, 0, 0, 0, 0x40, 0, 0, 0, 0, 0, 0, 0)))
	f.Fuzz(func(_ *testing.T, b []byte) {
		_, _ = configICO(bytes.NewReader(b))
		_, _ = decodeICO(bytes.NewReader(b))
	})
}
