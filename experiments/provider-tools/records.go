package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"

	"maragu.dev/samsin/lexicons"
)

// maxText is how many bytes of text a record holds before the text goes into a blob, as in the Lexicons.
const maxText = 20480

// ref names a record by its address and the hash of its content.
type ref struct {
	URI string `json:"uri"`
	CID string `json:"cid"`
}

func (r ref) value() map[string]any {
	return map[string]any{"uri": r.URI, "cid": r.CID}
}

// store keeps the records of one conversation as JSON files, one for each record, and its blobs as files beside them.
// It stands in for an assistant's Space. Every record is checked against the Lexicons of its candidate before it is
// written. The rules that only prose holds are checked for the records of today's Lexicons alone, since a sketch has
// none written down.
type store struct {
	dir string
	// ns is what the names of the candidate's Lexicons start with, such as org.samsin.alpha.
	ns        string
	validator *lexicons.Validator
	keys      int
	// head is the last part written, which the next part names as its parent.
	head *ref
}

func newStore(dir, ns, sketches string) (*store, error) {
	var v *lexicons.Validator
	var err error
	if sketches == "" {
		v, err = lexicons.NewValidator()
	} else {
		v, err = lexicons.NewValidatorFromDir(sketches)
	}
	if err != nil {
		return nil, err
	}
	return &store{dir: dir, ns: ns, validator: v}, os.MkdirAll(dir, 0o700)
}

// uri is the address of a record in the made-up Space.
func (s *store) uri(collection, key string) string {
	// The account is made up.
	const did = "did:plc:k3m7q2xw5vjd4nrf6tyhb2lc"
	return fmt.Sprintf("at:space/%s/%s.space.assistant/3n56a2av7k22b/%s/%s.%s/%s", did, s.ns, did, s.ns, collection, key)
}

// tid is the n-th record key of a conversation, in the form of an atproto TID.
func tid(n int) string {
	const alphabet = "234567abcdefghijklmnopqrstuvwxyz"
	var tail strings.Builder
	for i := 3; i >= 0; i-- {
		tail.WriteByte(alphabet[n>>(5*i)&31])
	}
	return "3n56a6b" + tail.String() + "2b"
}

// link is a content hash in the form of a CID. It is the hash of the bytes given, with the codec given, which for a
// record is not what a PDS would compute: there the record is hashed as DAG-CBOR. It is good enough to name a file.
func link(codec uint64, data []byte) string {
	sum := sha256.Sum256(data)
	hash, err := multihash.Encode(sum[:], multihash.SHA2_256)
	if err != nil {
		panic(err)
	}
	return cid.NewCidV1(codec, hash).String()
}

// put writes a record of the collection, and returns its name. The record gets its $type and createdAt here.
func (s *store) put(collection string, record map[string]any) (ref, error) {
	s.keys++
	key := tid(s.keys)
	nsid := s.ns + "." + collection
	record["$type"] = nsid
	record["createdAt"] = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return ref{}, err
	}
	if err := s.validator.Validate(nsid, data); err != nil {
		return ref{}, fmt.Errorf("%s: %w", key, err)
	}
	if err := lexicons.CheckRules(nsid, data); err != nil {
		return ref{}, fmt.Errorf("%s: %w", key, err)
	}
	file := filepath.Join(s.dir, collection, key+".json")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return ref{}, err
	}
	return ref{URI: s.uri(collection, key), CID: link(cid.DagCBOR, data)}, os.WriteFile(file, data, 0o600)
}

// content is text in one of the two forms a record takes it in: held in the record, or in a blob beside it when it is
// longer than a record holds.
func (s *store) content(text, mimeType string) (map[string]any, error) {
	if len(text) <= maxText {
		return map[string]any{"$type": s.ns + ".defs#text", "text": text}, nil
	}
	hash := link(cid.Raw, []byte(text))
	file := filepath.Join(s.dir, "blobs", hash)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		return nil, err
	}
	return map[string]any{"$type": s.ns + ".defs#blob", "blob": map[string]any{
		"$type": "blob", "ref": map[string]any{"$link": hash}, "mimeType": mimeType, "size": len(text),
	}, "mimeType": mimeType}, nil
}

// read the text of a content, from the record or from its blob. It is "" for no content.
func (s *store) read(content json.RawMessage) (string, error) {
	if len(content) == 0 {
		return "", nil
	}
	var c struct {
		Text *string
		Blob *struct {
			Ref struct {
				Link string `json:"$link"`
			}
		}
	}
	if err := json.Unmarshal(content, &c); err != nil {
		return "", err
	}
	switch {
	case c.Text != nil:
		return *c.Text, nil
	case c.Blob != nil:
		data, err := os.ReadFile(filepath.Join(s.dir, "blobs", c.Blob.Ref.Link))
		return string(data), err
	}
	return "", errors.New("a content is neither text nor a blob")
}

// part is a part record as read back from the store.
type part struct {
	// Key is the record key, which is the ID of a tool call.
	Key string
	// ByPerson is whether the part is by the person. Otherwise it is by the assistant.
	ByPerson bool
	// Provider and Model are from the model record that the part names.
	Provider, Model string
	// Tools is the address of the tool set the part names, or "".
	Tools string
	// Kind is the name of the part's kind, without the Lexicon's name: message, thought, toolCall, and so on.
	Kind string
	// Name, ProviderType, Call, Caller, and Failed are the members of the kind. Call and Caller are record keys.
	Name, ProviderType, Call, Caller string
	Failed                           bool
	Clear, Opaque                    string
}

// parts reads the conversation back from the files: every part from the first to the head, in the order of the chain of
// parents, with what its model record says.
func (s *store) parts() ([]part, error) {
	if s.head == nil {
		return nil, nil
	}
	type stored struct {
		Parent *ref
		By     string
		Model  ref
		Tools  *ref
		Kind   struct {
			Type         string `json:"$type"`
			Name         string
			ProviderType string
			Call, Caller *ref
			Failed       bool
		}
		ClearContent, OpaqueContent json.RawMessage
	}
	var parts []part
	for at := s.head; at != nil; {
		var record stored
		if err := s.get(at.URI, &record); err != nil {
			return nil, err
		}
		var m struct{ Name, Provider string }
		if err := s.get(record.Model.URI, &m); err != nil {
			return nil, err
		}
		_, kind, _ := strings.Cut(record.Kind.Type, "#")
		p := part{Key: keyOf(at.URI), ByPerson: strings.Contains(record.By, ".persona/"), Provider: m.Provider, Model: m.Name,
			Kind: kind, Name: record.Kind.Name, ProviderType: record.Kind.ProviderType, Failed: record.Kind.Failed}
		if record.Tools != nil {
			p.Tools = record.Tools.URI
		}
		if record.Kind.Call != nil {
			p.Call = keyOf(record.Kind.Call.URI)
		}
		if record.Kind.Caller != nil {
			p.Caller = keyOf(record.Kind.Caller.URI)
		}
		var err error
		if p.Clear, err = s.read(record.ClearContent); err != nil {
			return nil, err
		}
		if p.Opaque, err = s.read(record.OpaqueContent); err != nil {
			return nil, err
		}
		parts = append([]part{p}, parts...)
		at = record.Parent
	}
	return parts, nil
}

// get reads the record at an address into v.
func (s *store) get(uri string, v any) error {
	elements := strings.Split(uri, "/")
	collection := strings.TrimPrefix(elements[len(elements)-2], s.ns+".")
	data, err := os.ReadFile(filepath.Join(s.dir, collection, elements[len(elements)-1]+".json"))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func keyOf(uri string) string {
	return uri[strings.LastIndex(uri, "/")+1:]
}
