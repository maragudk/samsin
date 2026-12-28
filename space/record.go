package space

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"net/http"

	"github.com/bluesky-social/indigo/api/agnostic"
	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"

	"maragu.dev/samsin/lexicons"
)

// Record as it is in the Space.
type Record struct {
	URI   string         `json:"uri"`
	CID   string         `json:"cid"`
	Value jsontext.Value `json:"value"`

	collection string
	key        string
}

func (r Record) link() strongRef {
	return strongRef{URI: r.URI, CID: r.CID}
}

// strongRef names a record, and its content by hash.
type strongRef struct {
	URI string `json:"uri"`
	CID string `json:"cid"`
}

// named is an assistant or a persona.
type named struct {
	Type      string `json:"$type"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type conversationRecord struct {
	Type      string `json:"$type"`
	Title     string `json:"title,omitzero"`
	CreatedAt string `json:"createdAt"`
}

type modelRecord struct {
	Type        string `json:"$type"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitzero"`
	Provider    string `json:"provider"`
	CreatedAt   string `json:"createdAt"`
}

type toolsRecord struct {
	Type      string       `json:"$type"`
	Tools     []toolRecord `json:"tools"`
	CreatedAt string       `json:"createdAt"`
}

type toolRecord struct {
	Name        string  `json:"name"`
	Description string  `json:"description,omitzero"`
	Schema      content `json:"schema"`
}

// partRecord has its unions as raw JSON, since another app may have written a form that this one does not know.
type partRecord struct {
	Type          string         `json:"$type"`
	Conversation  string         `json:"conversation"`
	Parent        *strongRef     `json:"parent,omitzero"`
	By            string         `json:"by"`
	Model         strongRef      `json:"model"`
	Tools         *strongRef     `json:"tools,omitzero"`
	Kind          jsontext.Value `json:"kind"`
	ClearContent  jsontext.Value `json:"clearContent,omitzero"`
	OpaqueContent jsontext.Value `json:"opaqueContent,omitzero"`
	CreatedAt     string         `json:"createdAt"`
}

const (
	messageType    = partCollection + "#message"
	thoughtType    = partCollection + "#thought"
	toolCallType   = partCollection + "#toolCall"
	toolResultType = partCollection + "#toolResult"
)

type kind struct {
	Type string `json:"$type"`
	// Name of the tool in a tool call.
	Name string `json:"name,omitzero"`
	// Call that a tool result belongs to.
	Call   *strongRef `json:"call,omitzero"`
	Failed bool       `json:"failed,omitzero"`
}

const (
	textType = "org.samsin.alpha.defs#text"
	blobType = "org.samsin.alpha.defs#blob"
)

type content struct {
	Type string  `json:"$type"`
	Text *string `json:"text,omitzero"`
	Blob *blob   `json:"blob,omitzero"`
	// MIMEType of the blob, which the Lexicon requires beside one. The type inside the blob is up to the PDS, and does
	// not count.
	MIMEType string `json:"mimeType,omitzero"`
	// Name of the file that the blob came from, a string, or nil. In a text it can be anything, since a text has none.
	Name any `json:"name,omitzero"`
}

type blob struct {
	Type     string  `json:"$type"`
	Ref      blobRef `json:"ref"`
	MIMEType string  `json:"mimeType"`
	Size     int64   `json:"size"`
}

type blobRef struct {
	Link string `json:"$link"`
}

// prepare a record for writing: check it, and work out the address and content hash it will have.
func (s *Space) prepare(collection, key string, value any) (Record, error) {
	b, err := jsonv2.Marshal(value)
	if err != nil {
		return Record{}, fmt.Errorf("error encoding a record for %v: %w", collection, err)
	}
	if err := s.account.validator.Validate(collection, b); err != nil {
		return Record{}, err
	}
	if err := s.account.validator.ValidateKey(collection, key); err != nil {
		return Record{}, err
	}
	if err := lexicons.CheckRules(collection, b); err != nil {
		return Record{}, err
	}

	data, err := atdata.UnmarshalJSON(b)
	if err != nil {
		return Record{}, fmt.Errorf("error encoding a record for %v: %w", collection, err)
	}
	cbor, err := atdata.MarshalCBOR(data)
	if err != nil {
		return Record{}, fmt.Errorf("error encoding a record for %v: %w", collection, err)
	}
	hash, err := cid.NewPrefixV1(cid.DagCBOR, multihash.SHA2_256).Sum(cbor)
	if err != nil {
		return Record{}, fmt.Errorf("error hashing a record for %v: %w", collection, err)
	}

	return Record{URI: s.uri(collection, key), CID: hash.String(), Value: b, collection: collection, key: key}, nil
}

// errUnknownOutcome means that a write may or may not have been stored.
var errUnknownOutcome = errors.New("it is not known whether it was stored")

// write prepared records, all of them or none. If no answer comes back, the PDS is asked whether they are there. The error
// is [errUnknownOutcome] if it does not answer that either, and a [blobTypeError] if it refuses the type in a blob.
func (s *Space) write(ctx context.Context, records ...Record) error {
	input := &agnostic.SpaceApplyWrites_Input{Repo: s.account.DID, Space: s.Address}
	for _, r := range records {
		input.Writes = append(input.Writes, &agnostic.SpaceApplyWrites_Input_Writes_Elem{
			SpaceApplyWrites_Create: &agnostic.SpaceApplyWrites_Create{
				Collection: r.collection,
				Rkey:       &r.key,
				Value:      new(json.RawMessage(r.Value)),
			},
		})
	}
	res, err := agnostic.SpaceApplyWrites(ctx, s.account.client, input)
	var apiErr *atclient.APIError
	if errors.As(err, &apiErr) && apiErr.Name == "InvalidMimeType" {
		return fmt.Errorf("error writing to the Space: %w, since %w", ErrUnstorable, newBlobTypeError(apiErr.Message))
	}
	if err != nil && (apiErr == nil || apiErr.StatusCode >= http.StatusInternalServerError) {
		stored, checkErr := s.isStored(ctx, records[0])
		if checkErr != nil {
			return fmt.Errorf("error writing to the Space: %w: %w", errUnknownOutcome, err)
		}
		if stored {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("error writing to the Space: %w", err)
	}

	if len(res.Results) != len(records) {
		return fmt.Errorf("error writing to the Space: wrote %v records, and the PDS answered for %v", len(records), len(res.Results))
	}
	for i, r := range records {
		created := res.Results[i].SpaceApplyWrites_CreateResult
		if created == nil || created.Uri != r.URI || created.Cid != r.CID {
			return fmt.Errorf("error writing to the Space: the PDS did not store %v as it was sent", r.URI)
		}
	}
	return nil
}

func (s *Space) isStored(ctx context.Context, r Record) (bool, error) {
	res, err := agnostic.SpaceGetRecord(ctx, s.account.client, r.collection, s.account.DID, r.key, s.Address)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("error looking for %v: %w", r.URI, err)
	}
	return res.Cid == r.CID, nil
}

// list the records in a collection, the newest key first.
func (s *Space) list(ctx context.Context, collection string) ([]Record, error) {
	var records []Record
	var cursor string
	for {
		res, err := agnostic.SpaceListRecords(ctx, s.account.client, collection, cursor, false, 100, s.account.DID, s.Address)
		if err != nil {
			return nil, fmt.Errorf("error listing the records in %v: %w: %w", collection, ErrUnavailable, err)
		}
		for _, r := range res.Records {
			if r.Value == nil {
				return nil, fmt.Errorf("error listing the records in %v: %v has no value", collection, r.Rkey)
			}
			records = append(records, Record{
				URI:        s.uri(r.Collection, r.Rkey),
				CID:        r.Cid,
				Value:      jsontext.Value(*r.Value),
				collection: r.Collection,
				key:        r.Rkey,
			})
		}
		if res.Cursor == nil || *res.Cursor == "" {
			return records, nil
		}
		cursor = *res.Cursor
	}
}

func (s *Space) uri(collection, key string) string {
	return s.Address + "/" + s.account.DID + "/" + collection + "/" + key
}
