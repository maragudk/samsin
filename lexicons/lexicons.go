// Package lexicons holds the samsin Lexicons and validates records against them.
//
// The Lexicon files are embedded, so validation needs neither the network nor the files on disk. The atproto Lexicons
// they refer to come from [atprotolex].
package lexicons

import (
	"embed"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"

	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"maragu.dev/samsin/atprotolex"
)

//go:embed org
var files embed.FS

// Validator checks records against a set of Lexicons.
type Validator struct {
	catalog *lexicon.BaseCatalog
}

// NewValidator for the Lexicons embedded in this package.
func NewValidator() (*Validator, error) {
	catalog := lexicon.NewBaseCatalog()
	if err := catalog.LoadEmbedFS(files); err != nil {
		return nil, fmt.Errorf("error loading embedded Lexicons: %w", err)
	}
	if err := atprotolex.AddTo(catalog); err != nil {
		return nil, fmt.Errorf("error loading atproto Lexicons: %w", err)
	}
	return &Validator{catalog: catalog}, nil
}

// NewValidatorFromDir for the Lexicons in the .json files under the directory at path, and the atproto Lexicons in
// [atprotolex] that the directory does not have.
func NewValidatorFromDir(path string) (*Validator, error) {
	catalog := lexicon.NewBaseCatalog()
	if err := catalog.LoadDirectory(path); err != nil {
		return nil, fmt.Errorf("error loading Lexicons from %v: %w", path, err)
	}
	if err := atprotolex.AddTo(catalog); err != nil {
		return nil, fmt.Errorf("error loading atproto Lexicons: %w", err)
	}
	return &Validator{catalog: catalog}, nil
}

// Validate a record, given as JSON, against the record Lexicon with the given NSID.
// The record must be strict JSON (valid UTF-8 and escapes, no duplicate names), follow the atproto data model, and
// carry the NSID as its $type.
func (v *Validator) Validate(nsid string, record []byte) error {
	if _, err := syntax.ParseNSID(nsid); err != nil {
		return fmt.Errorf("error validating record: %w", err)
	}
	// The atproto data model needs valid text, and a record with a name given twice is ambiguous.
	if !jsontext.Value(record).IsValid() {
		return errors.New("error parsing record: not strict JSON")
	}
	data, err := atdata.UnmarshalJSON(record)
	if err != nil {
		return fmt.Errorf("error parsing record: %w", err)
	}
	if err := lexicon.ValidateRecord(v.catalog, data, nsid, 0); err != nil {
		return fmt.Errorf("error validating record as %v: %w", nsid, err)
	}
	return nil
}

// ValidateKey of a record against the kind of key that the record Lexicon with the given NSID asks for.
func (v *Validator) ValidateKey(nsid, key string) error {
	schema, err := v.catalog.Resolve(nsid)
	if err != nil {
		return fmt.Errorf("error validating record key: %w", err)
	}
	record, ok := schema.Def.(lexicon.SchemaRecord)
	if !ok {
		return fmt.Errorf("error validating record key: %v is not a record", nsid)
	}
	if _, err := syntax.ParseRecordKey(key); err != nil {
		return fmt.Errorf("error validating record key: %w", err)
	}
	switch literal, isLiteral := strings.CutPrefix(record.Key, "literal:"); {
	case isLiteral:
		if key != literal {
			return fmt.Errorf("error validating record key: the key of %v is %q, not %q", nsid, literal, key)
		}
	case record.Key == "tid":
		if _, err := syntax.ParseTID(key); err != nil {
			return fmt.Errorf("error validating record key: the key of %v is a TID, and %q is not: %w", nsid, key, err)
		}
	default:
		return fmt.Errorf("error validating record key: the key of %v is of an unknown kind: %q", nsid, record.Key)
	}
	return nil
}
