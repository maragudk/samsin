package space

import (
	"errors"
	"fmt"
	"slices"
)

// linkedPart is what the order of a conversation depends on.
type linkedPart struct {
	key    string
	link   strongRef
	parent *strongRef
}

// chain returns the parts from the first to a last one, following the links from each part to its parent, and how many
// last parts there are. With more than one, the conversation has branches, and the chain is the one that ends in the part
// that was written last, by its key.
func chain[T any](parts []T, linked func(T) linkedPart) ([]T, int, error) {
	if len(parts) == 0 {
		return nil, 0, nil
	}

	byURI := map[string]T{}
	isParent := map[string]bool{}
	for _, p := range parts {
		l := linked(p)
		byURI[l.link.URI] = p
		if l.parent != nil {
			isParent[l.parent.URI] = true
		}
	}

	var last T
	var lastKey string
	var ends int
	for _, p := range parts {
		l := linked(p)
		if isParent[l.link.URI] {
			continue
		}
		ends++
		if l.key > lastKey {
			last, lastKey = p, l.key
		}
	}
	if ends == 0 {
		return nil, 0, errors.New("every part is the parent of another")
	}

	result := []T{last}
	for l := linked(last); l.parent != nil; {
		parent, ok := byURI[l.parent.URI]
		if !ok {
			return nil, 0, fmt.Errorf("%v names a parent that is not in the conversation: %v", l.link.URI, l.parent.URI)
		}
		parentLink := linked(parent)
		if parentLink.link.CID != l.parent.CID {
			return nil, 0, fmt.Errorf("%v names a parent that has changed since: %v", l.link.URI, l.parent.URI)
		}
		result = append(result, parent)
		if len(result) > len(parts) {
			return nil, 0, errors.New("the parents go round in a circle")
		}
		l = parentLink
	}
	slices.Reverse(result)
	return result, ends, nil
}
