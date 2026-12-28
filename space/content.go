package space

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"unicode/utf8"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/atclient"
	lexutil "github.com/bluesky-social/indigo/lex/util"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"

	"maragu.dev/samsin/llm"
)

// ErrUnstorable means that the PDS cannot hold a content, however often it is tried.
var ErrUnstorable = errors.New("it cannot be stored")

// ErrUnavailable means that the PDS did not give what was asked for, and may do so another time.
var ErrUnavailable = errors.New("the PDS did not give it")

// textContent holds the text in the record, or in a blob of the MIME type if it is too long for that. If mustBeUTF8 is
// set, it is an error if it is not, since it would then be read back as a file.
func (s *Space) textContent(ctx context.Context, text, mimeType string, mustBeUTF8 bool) (content, error) {
	if mustBeUTF8 && !utf8.ValidString(text) {
		return content{}, fmt.Errorf("error storing a text of %v bytes: %w, since it is not UTF-8", len(text), ErrUnstorable)
	}
	const maxTextBytes = 20480 // By the Lexicon.
	if len(text) <= maxTextBytes && utf8.ValidString(text) {
		return content{Type: textType, Text: &text}, nil
	}
	return s.blobContent(ctx, []byte(text), mimeType)
}

// blobContent holds the data in a blob, and says that it is of the MIME type. The PDS can give the blob another, by its
// first bytes, and that one is in the blob itself.
func (s *Space) blobContent(ctx context.Context, data []byte, mimeType string) (content, error) {
	if mimeType == "" {
		return content{}, fmt.Errorf("error storing %v bytes: %w, since nothing says what type they are", len(data), ErrUnstorable)
	}
	b, err := s.upload(ctx, data, mimeType)
	if err != nil {
		return content{}, err
	}
	return content{Type: blobType, Blob: &b, MIMEType: mimeType}, nil
}

func (s *Space) upload(ctx context.Context, data []byte, mimeType string) (blob, error) {
	var res struct {
		Blob blob `json:"blob"`
	}
	err := s.account.client.LexDo(ctx, lexutil.Procedure, mimeType, "com.atproto.repo.uploadBlob", nil, bytes.NewReader(data), &res)
	var apiErr *atclient.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusRequestEntityTooLarge {
		return blob{}, fmt.Errorf("error storing %v bytes of %v: %w, since it is larger than the PDS allows", len(data), mimeType, ErrUnstorable)
	}
	if err != nil {
		return blob{}, fmt.Errorf("error storing %v bytes of %v: %w", len(data), mimeType, err)
	}
	link := res.Blob.Ref.Link
	if hash, err := blobCID(data); err != nil {
		return blob{}, err
	} else if link != hash {
		return blob{}, fmt.Errorf("error storing %v bytes of %v: the PDS did not store them as they were sent", len(data), mimeType)
	}
	s.blobs[link] = data
	s.blobTypes[link] = res.Blob.MIMEType
	return res.Blob, nil
}

// blobTypeError means that the PDS refused a record, since the type in one of its blobs is not the one that the PDS has
// for that blob.
type blobTypeError struct {
	message string
	// has is the type that the PDS has, and named the one in the record. Both are empty if the message does not say.
	has, named string
}

func newBlobTypeError(message string) *blobTypeError {
	e := &blobTypeError{message: message}
	if m := regexp.MustCompile(`Expected: (\S.*), Got: (\S.*)$`).FindStringSubmatch(message); m != nil {
		e.has, e.named = m[1], m[2]
	}
	return e
}

func (e *blobTypeError) Error() string {
	return "the PDS disagrees about the type of a blob: " + e.message
}

// agreeOnBlobs with the PDS: call write until it does not return a [blobTypeError], each time with the types in the blobs
// that the PDS has for them, as far as it is known. The blobs are those in the records that write makes and writes, all of
// them or none. A record with a blob that was uploaded is refused without this, if the PDS has another type for the blob
// than its answer to the upload said.
//
// The PDS keeps the type of the first upload of the same bytes, but answers a later one with the type that it would give
// them now. Nothing else tells the type that it keeps, but for the error when a record names another. The error names the
// two types and not the blob. If several blobs have the type that is wrong for one, each of them is given a parameter of
// its own for one attempt, as in "text/plain; blob=2". That attempt fails, since the blob that is wrong is still among
// them, and its error tells which blob it is about. Only if another process writes a record with that blob right before
// does it succeed, since the PDS then takes any type. The parameters are then in the blobs for good. That does no harm,
// since the type that a record gives beside its blob is the one that counts.
func (s *Space) agreeOnBlobs(blobs []*blob, write func() error) error {
	learned := map[string]bool{}  // Links of the blobs whose type an error has told.
	marked := map[string]string{} // Links, by the type with a parameter that the blob has for one attempt.
	for attempt := 0; ; attempt++ {
		for _, b := range blobs {
			b.MIMEType = s.blobTypes[b.Ref.Link]
			for mark, link := range marked {
				if link == b.Ref.Link {
					b.MIMEType = mark
				}
			}
		}
		err := write()
		wrong, ok := errors.AsType[*blobTypeError](err)
		// Two attempts are enough to learn the type of one blob.
		if !ok || wrong.has == "" || attempt >= 2*len(blobs) {
			return err
		}

		var suspects []string
		if link, ok := marked[wrong.named]; ok {
			suspects = []string{link}
		} else {
			for _, b := range blobs {
				if link := b.Ref.Link; b.MIMEType == wrong.named && !learned[link] && !slices.Contains(suspects, link) {
					suspects = append(suspects, link)
				}
			}
		}
		clear(marked)
		switch len(suspects) {
		case 0:
			return err
		case 1:
			s.blobTypes[suspects[0]], learned[suspects[0]] = wrong.has, true
		default:
			for i, link := range suspects {
				marked[fmt.Sprintf("%v; blob=%v", wrong.named, i+1)] = link
			}
		}
	}
}

// blobData returns the bytes of a blob. They are fetched once, since a blob's name is the hash of its bytes.
func (s *Space) blobData(ctx context.Context, link string) ([]byte, error) {
	if data, ok := s.blobs[link]; ok {
		return data, nil
	}
	data, err := comatproto.SpaceGetBlob(ctx, s.account.client, link, s.account.DID, s.Address)
	// The PDS refuses the request if it does not have the blob, or the link is none.
	if apiErr, ok := errors.AsType[*atclient.APIError](err); ok && apiErr.StatusCode == http.StatusBadRequest {
		return nil, fmt.Errorf("error fetching the blob %v: %w", link, err)
	}
	if err != nil {
		return nil, fmt.Errorf("error fetching the blob %v: %w: %w", link, ErrUnavailable, err)
	}
	if hash, err := blobCID(data); err != nil {
		return nil, err
	} else if hash != link {
		return nil, fmt.Errorf("error fetching the blob %v: the bytes that came back have another hash", link)
	}
	s.blobs[link] = data
	return data, nil
}

func blobCID(data []byte) (string, error) {
	hash, err := cid.NewPrefixV1(cid.Raw, multihash.SHA2_256).Sum(data)
	if err != nil {
		return "", fmt.Errorf("error hashing a blob: %w", err)
	}
	return hash.String(), nil
}

// readContent from a record, or nil if there is none. A blob is read as text if isText is set, or if its type is text/plain
// and it is UTF-8, and otherwise as a file. Its type is the one that the record gives beside it. It is an error if a
// field that the Lexicon requires is missing or empty, also the type of a blob that is read as text whatever its type.
// The content has the name that the record gives its blob, unless isText is set.
func (s *Space) readContent(ctx context.Context, value jsontext.Value, isText bool) (*llm.Content, error) {
	if len(value) == 0 || value.Kind() == 'n' {
		return nil, nil
	}
	var c content
	if err := json.Unmarshal(value, &c); err != nil {
		return nil, fmt.Errorf("error reading content: %w", err)
	}
	switch {
	case c.Type == textType && c.Text != nil:
		return &llm.Content{Text: *c.Text}, nil
	case c.Type == blobType && c.Blob != nil && c.MIMEType != "":
		name, ok := c.Name.(string)
		if c.Name != nil && !ok {
			return nil, errors.New("error reading content: the name of the blob is not a text")
		}
		data, err := s.blobData(ctx, c.Blob.Ref.Link)
		if err != nil {
			return nil, err
		}
		mimeType := mediaType(c.MIMEType)
		switch {
		case isText:
			return &llm.Content{Text: string(data)}, nil
		case mimeType == "text/plain" && utf8.Valid(data):
			return &llm.Content{Text: string(data), Name: name}, nil
		}
		return &llm.Content{File: &llm.File{MIMEType: mimeType, Data: data}, Name: name}, nil
	case c.Type == textType || c.Type == blobType:
		return nil, fmt.Errorf("error reading content: a field that the Lexicon requires of %q is missing or empty", c.Type)
	}
	return nil, fmt.Errorf("error reading content: %q is not a form this program knows", c.Type)
}

// mediaType of a MIME type is what it is in lower case and without parameters, or all of it if it is none.
func mediaType(mimeType string) string {
	// Parameters that cannot be read do not matter, and the type before them comes back with that error.
	mediaType, _, err := mime.ParseMediaType(mimeType)
	if err != nil && !errors.Is(err, mime.ErrInvalidMediaParameter) {
		return mimeType
	}
	return mediaType
}
