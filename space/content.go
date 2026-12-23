package space

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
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

// textContent holds the text in the record, or in a blob if it is too long for that. The type of a blob is up to the PDS,
// which can give a text the type of an image. If mustBePlain is set, nothing but the type text/plain says that the blob is
// text, and it is an error if it gets another, or if the text is not UTF-8.
func (s *Space) textContent(ctx context.Context, text, mimeType string, mustBePlain bool) (content, error) {
	if mustBePlain && !utf8.ValidString(text) {
		return content{}, fmt.Errorf("error storing a text of %v bytes: %w, since it is not UTF-8", len(text), ErrUnstorable)
	}
	const maxTextBytes = 20480 // By the Lexicon.
	if len(text) <= maxTextBytes && utf8.ValidString(text) {
		return content{Type: textType, Text: &text}, nil
	}
	b, err := s.upload(ctx, []byte(text), mimeType)
	if err != nil {
		return content{}, err
	}
	if mustBePlain && b.MIMEType != "text/plain" {
		return content{}, fmt.Errorf("error storing a text of %v bytes: %w, since the PDS takes it for %v", len(text), ErrUnstorable, b.MIMEType)
	}
	return content{Type: blobType, Blob: &b}, nil
}

// fileContent holds the file in a blob. The type is what the PDS makes of the file.
func (s *Space) fileContent(ctx context.Context, file llm.File) (content, error) {
	b, err := s.upload(ctx, file.Data, file.MIMEType)
	if err != nil {
		return content{}, err
	}
	return content{Type: blobType, Blob: &b}, nil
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
	if hash, err := blobCID(data); err != nil {
		return blob{}, err
	} else if res.Blob.Ref.Link != hash {
		return blob{}, fmt.Errorf("error storing %v bytes of %v: the PDS did not store them as they were sent", len(data), mimeType)
	}
	s.blobs[res.Blob.Ref.Link] = data
	return res.Blob, nil
}

// blobData returns the bytes of a blob. They are fetched once, since a blob's name is the hash of its bytes.
func (s *Space) blobData(ctx context.Context, link string) ([]byte, error) {
	if data, ok := s.blobs[link]; ok {
		return data, nil
	}
	data, err := comatproto.SpaceGetBlob(ctx, s.account.client, link, s.account.DID, s.Address)
	if err != nil {
		return nil, fmt.Errorf("error fetching the blob %v: %w", link, err)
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

// blobReading is how to read a blob.
type blobReading int

const (
	// textByType reads a blob as text if its type is text/plain and it is UTF-8, and otherwise as a file.
	textByType blobReading = iota
	// textByBytes reads it as text if it is UTF-8, whatever its type, and otherwise as a file.
	textByBytes
	// textAlways reads it as text.
	textAlways
)

// readContent from a record, or nil if there is none.
func (s *Space) readContent(ctx context.Context, value jsontext.Value, reading blobReading) (*llm.Content, error) {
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
	case c.Type == blobType && c.Blob != nil:
		data, err := s.blobData(ctx, c.Blob.Ref.Link)
		if err != nil {
			return nil, err
		}
		if reading == textAlways || utf8.Valid(data) && (reading == textByBytes || c.Blob.MIMEType == "text/plain") {
			return &llm.Content{Text: string(data)}, nil
		}
		return &llm.Content{File: &llm.File{MIMEType: c.Blob.MIMEType, Data: data}}, nil
	}
	return nil, fmt.Errorf("error reading content: %q is not a form this program knows", c.Type)
}
