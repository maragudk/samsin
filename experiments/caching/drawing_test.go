package main

import (
	"bytes"
	"image"
	"testing"

	"maragu.dev/is"
)

func TestDrawing(t *testing.T) {
	pixels := func(t *testing.T, d drawn) (image.Image, []byte) {
		t.Helper()
		data := drawing(d)
		picture, _, err := image.Decode(bytes.NewReader(data))
		is.NotError(t, err)
		return picture, data
	}
	differing := func(a, b image.Image) int {
		n := 0
		for y := range a.Bounds().Dy() {
			for x := range a.Bounds().Dx() {
				r1, g1, b1, _ := a.At(x, y).RGBA()
				r2, g2, b2, _ := b.At(x, y).RGBA()
				if r1 != r2 || g1 != g2 || b1 != b2 {
					n++
				}
			}
		}
		return n
	}
	usual, data := pixels(t, drawn{})

	for name, d := range map[string]drawn{"compact": {compact: true}, "gif": {gif: true}, "note": {note: 3}} {
		t.Run("should have the same pixels in other bytes: "+name, func(t *testing.T) {
			picture, other := pixels(t, d)
			is.Equal(t, 0, differing(usual, picture))
			is.True(t, !bytes.Equal(data, other))
		})
	}

	t.Run("should change one pixel with a speck", func(t *testing.T) {
		picture, _ := pixels(t, drawn{speck: 5})
		is.Equal(t, 1, differing(usual, picture))
	})
}
