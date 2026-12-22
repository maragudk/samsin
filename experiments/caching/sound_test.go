package main

import (
	"bytes"
	"os"
	"testing"

	"maragu.dev/is"
)

func TestSound(t *testing.T) {
	file, err := os.ReadFile("../../testdata/media/boats.wav")
	is.NotError(t, err)
	usual, err := soundFrom(file)
	is.NotError(t, err)

	t.Run("should write the file it read, byte for byte", func(t *testing.T) {
		is.True(t, bytes.Equal(file, usual.wav(played{})))
	})

	t.Run("should have the same samples in other bytes with a note", func(t *testing.T) {
		for _, note := range []int{1, 2} {
			other := usual.wav(played{note: note})
			is.True(t, !bytes.Equal(file, other))
			again, err := soundFrom(other)
			is.NotError(t, err)
			is.EqualSlice(t, usual.samples, again.samples)
		}
	})

	t.Run("should change one sample with a click", func(t *testing.T) {
		again, err := soundFrom(usual.wav(played{click: 5}))
		is.NotError(t, err)
		n := 0
		for i := range usual.samples {
			if usual.samples[i] != again.samples[i] {
				n++
			}
		}
		is.Equal(t, 1, n)
	})

	t.Run("should have three bytes for each sample when wide, and half the samples when half", func(t *testing.T) {
		is.Equal(t, 44+3*len(usual.samples), len(usual.wav(played{wide: true})))
		is.Equal(t, 44+2*(len(usual.samples)/2), len(usual.wav(played{half: true})))
	})

	t.Run("should not read a file that is not a sound, is cut off, or has other samples", func(t *testing.T) {
		for _, bad := range [][]byte{nil, []byte("a whale"), file[:1000], usual.wav(played{wide: true})} {
			_, err := soundFrom(bad)
			is.True(t, err != nil)
		}
	})
}
