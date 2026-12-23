package space

import (
	"fmt"
	"testing"

	"hegel.dev/go/hegel"
	"maragu.dev/is"
)

// testPart n has key and address n, and hash "cid-n".
func testPart(n, parent int) linkedPart {
	p := linkedPart{key: fmt.Sprintf("%04d", n), link: testLink(n)}
	if parent > 0 {
		p.parent = new(testLink(parent))
	}
	return p
}

func testLink(n int) strongRef {
	return strongRef{URI: fmt.Sprint(n), CID: fmt.Sprintf("cid-%v", n)}
}

func keys(parts []linkedPart) []string {
	var keys []string
	for _, p := range parts {
		keys = append(keys, p.link.URI)
	}
	return keys
}

func identity(p linkedPart) linkedPart { return p }

func TestChain(t *testing.T) {
	t.Run("is empty for a conversation without parts", func(t *testing.T) {
		parts, ends, err := chain(nil, identity)
		is.NotError(t, err)
		is.Equal(t, 0, len(parts))
		is.Equal(t, 0, ends)
	})

	t.Run("orders parts by their parents, not by their keys", func(t *testing.T) {
		parts, ends, err := chain([]linkedPart{testPart(1, 3), testPart(2, 0), testPart(3, 2)}, identity)
		is.NotError(t, err)
		is.EqualSlice(t, []string{"2", "3", "1"}, keys(parts))
		is.Equal(t, 1, ends)
	})

	t.Run("takes the branch whose end was written last", func(t *testing.T) {
		parts, ends, err := chain([]linkedPart{testPart(1, 0), testPart(2, 1), testPart(3, 1), testPart(4, 2)}, identity)
		is.NotError(t, err)
		is.EqualSlice(t, []string{"1", "2", "4"}, keys(parts))
		is.Equal(t, 2, ends)
	})

	t.Run("fails when a parent is missing", func(t *testing.T) {
		_, _, err := chain([]linkedPart{testPart(1, 0), testPart(3, 2)}, identity)
		is.True(t, err != nil)
	})

	t.Run("fails when a parent has changed", func(t *testing.T) {
		changed := testPart(1, 0)
		changed.link.CID = "cid-changed"
		_, _, err := chain([]linkedPart{changed, testPart(2, 1)}, identity)
		is.True(t, err != nil)
	})

	t.Run("fails when parents go round in a circle", func(t *testing.T) {
		_, _, err := chain([]linkedPart{testPart(1, 2), testPart(2, 1)}, identity)
		is.True(t, err != nil)
	})

	t.Run("gives a chain back in the order it was written, however its parts are listed", func(t *testing.T) {
		hegel.Test(t, func(ht *hegel.T) {
			n := hegel.Draw(ht, hegel.Integers(1, 40))
			var parts []linkedPart
			var want []string
			for i := 1; i <= n; i++ {
				parts = append(parts, testPart(i, i-1))
				want = append(want, fmt.Sprint(i))
			}
			for i := range parts {
				j := hegel.Draw(ht, hegel.Integers(i, n-1))
				parts[i], parts[j] = parts[j], parts[i]
			}

			got, ends, err := chain(parts, identity)
			if err != nil {
				ht.Fatal(err)
			}
			if ends != 1 || fmt.Sprint(keys(got)) != fmt.Sprint(want) {
				ht.Fatalf("got %v with %v ends", keys(got), ends)
			}
		})
	})

	t.Run("ends in the part written last, and starts in one without a parent, in any tree", func(t *testing.T) {
		hegel.Test(t, func(ht *hegel.T) {
			n := hegel.Draw(ht, hegel.Integers(1, 40))
			parts := []linkedPart{testPart(1, 0)}
			for i := 2; i <= n; i++ {
				parts = append(parts, testPart(i, hegel.Draw(ht, hegel.Integers(1, i-1))))
			}
			got, _, err := chain(parts, identity)
			if err != nil {
				ht.Fatal(err)
			}
			if got[len(got)-1].link.URI != fmt.Sprint(n) || got[0].parent != nil {
				ht.Fatalf("got %v of %v parts", keys(got), n)
			}
			for i, p := range got[1:] {
				if *p.parent != got[i].link {
					ht.Fatalf("%v does not follow its parent", p.key)
				}
			}
		})
	})
}
