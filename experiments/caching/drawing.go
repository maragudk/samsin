package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"slices"
)

// drawn is how a drawing differs from the usual one.
type drawn struct {
	// boats is how many boats there are. 0 is 5.
	boats int
	// speck makes one pixel of the ground a little darker: the one this far from the corner, if not 0.
	speck int
	// note adds a comment of this many letters to the PNG file, which leaves the pixels alone.
	note int
	// half makes the drawing half as wide and high.
	half bool
	// compact and gif write the same pixels as other bytes.
	compact, gif bool
}

// drawing is a made-up picture of a harbour: red boats and three blue buoys on yellow ground.
func drawing(d drawn) []byte {
	if d.boats == 0 {
		d.boats = 5
	}
	scale := 2
	if d.half {
		scale = 1
	}
	ground, darker := color.RGBA{R: 250, G: 220, B: 90, A: 255}, color.RGBA{R: 249, G: 220, B: 90, A: 255}
	red, blue := color.RGBA{R: 200, A: 255}, color.RGBA{B: 200, A: 255}
	picture := image.NewPaletted(image.Rect(0, 0, 320*scale, 240*scale), color.Palette{ground, darker, red, blue})
	square := func(x, y int, index uint8) {
		for dy := range 30 * scale {
			for dx := range 30 * scale {
				picture.SetColorIndex(x*scale+dx, y*scale+dy, index)
			}
		}
	}
	for i := range d.boats {
		square(20+60*i, 40, 2)
	}
	for i := range 3 {
		square(50+90*i, 150, 3)
	}
	if d.speck > 0 {
		picture.SetColorIndex(d.speck, d.speck, 1)
	}

	var b bytes.Buffer
	var err error
	if d.gif {
		err = gif.Encode(&b, picture, nil)
	} else {
		encoder := png.Encoder{CompressionLevel: png.NoCompression}
		if d.compact {
			encoder.CompressionLevel = png.BestCompression
		}
		err = encoder.Encode(&b, picture)
	}
	if err != nil {
		panic(err)
	}
	if d.note == 0 {
		return b.Bytes()
	}
	// A comment is a chunk of its own, here put before the last one, which is always 12 bytes: the length, the type,
	// the content, and a checksum of the two before it.
	body := append([]byte("tEXtComment\x00"), bytes.Repeat([]byte("a"), d.note)...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(body)-4))
	chunk = append(chunk, body...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(body))
	end := b.Len() - 12
	return slices.Concat(b.Bytes()[:end], chunk, b.Bytes()[end:])
}
