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
