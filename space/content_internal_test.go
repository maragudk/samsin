package space

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"hegel.dev/go/hegel"
	"maragu.dev/is"
)

// scriptedPDS checks the types of blobs as a PDS does. It has the types of those that no record names yet.
type scriptedPDS struct {
	types map[string]string
	order []int // In which it looks at the blobs in a write.
	calls int
}

func (p *scriptedPDS) write(blobs []*blob) error {
	p.calls++
	for _, i := range p.order {
		b := blobs[i]
		if has, ok := p.types[b.Ref.Link]; ok && has != b.MIMEType {
			return fmt.Errorf("error writing: %w", newBlobTypeError(fmt.Sprintf("Referenced Mimetype does not match stored blob. Expected: %v, Got: %v", has, b.MIMEType)))
		}
	}
	return nil
}

func TestSpace_agreeOnBlobs(t *testing.T) {
	t.Run("ends with the types that the PDS has, whichever blobs are wrong and in whichever order it looks", func(t *testing.T) {
		drawType := hegel.SampledFrom([]string{"text/plain", "application/json", "image/bmp"})
		hegel.Test(t, func(ht *hegel.T) {
			s := &Space{blobTypes: map[string]string{}}
			pds := &scriptedPDS{types: map[string]string{}}
			links := map[string]bool{}
			var blobs []*blob
			for range hegel.Draw(ht, hegel.Integers(0, 8)) {
				link := fmt.Sprint("blob ", hegel.Draw(ht, hegel.Integers(0, 9))) // The same one can be there twice.
				blobs = append(blobs, &blob{Ref: blobRef{Link: link}})
				if links[link] {
					continue
				}
				links[link] = true
				s.blobTypes[link] = hegel.Draw(ht, drawType)
				if hegel.Draw(ht, hegel.Integers(0, 3)) > 0 {
					pds.types[link] = hegel.Draw(ht, drawType)
				}
			}
			for rest := len(blobs); rest > 0; rest-- {
				i := hegel.Draw(ht, hegel.Integers(0, len(blobs)-1))
				for slices.Contains(pds.order, i) {
					i = (i + 1) % len(blobs)
				}
				pds.order = append(pds.order, i)
			}

			if err := s.agreeOnBlobs(blobs, func() error { return pds.write(blobs) }); err != nil {
				ht.Fatalf("%v, after %v writes", err, pds.calls)
			}
			for _, b := range blobs {
				if has, ok := pds.types[b.Ref.Link]; ok && has != b.MIMEType {
					ht.Fatalf("%v is %v at the PDS, and written as %v", b.Ref.Link, has, b.MIMEType)
				}
				if strings.Contains(b.MIMEType, ";") {
					ht.Fatalf("%v was written with the type for finding out, %v", b.Ref.Link, b.MIMEType)
				}
			}
		}, hegel.WithTestCases(2000))
	})

	for name, message := range map[string]string{
		"gives up when the PDS does not say which type it has":          "No.",
		"gives up when the PDS names a type that no blob has":           "Expected: image/bmp, Got: text/html",
		"gives up when the PDS does not take the type that it says":     "Expected: text/plain, Got: text/plain",
		"gives up when the PDS says the same whatever the blobs are":    "Expected: image/bmp, Got: text/plain",
		"gives up when the PDS names a type for one attempt every time": "Expected: image/bmp, Got: text/plain; blob=1",
	} {
		t.Run(name, func(t *testing.T) {
			s := &Space{blobTypes: map[string]string{"one": "text/plain", "two": "text/plain"}}
			blobs := []*blob{{Ref: blobRef{Link: "one"}}, {Ref: blobRef{Link: "two"}}}
			calls := 0
			err := s.agreeOnBlobs(blobs, func() error {
				calls++
				return fmt.Errorf("%w, since %w", ErrUnstorable, newBlobTypeError(message))
			})
			is.True(t, errors.Is(err, ErrUnstorable))
			is.True(t, calls <= 5, fmt.Sprint(calls))
		})
	}

	t.Run("does not try again after another error", func(t *testing.T) {
		s := &Space{blobTypes: map[string]string{"one": "text/plain"}}
		no, calls := errors.New("no"), 0
		err := s.agreeOnBlobs([]*blob{{Ref: blobRef{Link: "one"}}}, func() error { calls++; return no })
		is.Error(t, no, err)
		is.Equal(t, 1, calls)
	})
}
