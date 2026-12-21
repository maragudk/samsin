package lexicons

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/bluesky-social/indigo/atproto/syntax"
)

const (
	assistantNSID        = "org.samsin.alpha.assistant"
	personaNSID          = "org.samsin.alpha.persona"
	modelNSID            = "org.samsin.alpha.model"
	conversationMetaNSID = "org.samsin.alpha.conversation.meta"
	partNSID             = "org.samsin.alpha.conversation.part"
)

// CheckRules that a record, given as JSON, follows the rules that the record Lexicon with the given NSID states in its
// descriptions and cannot express in its schema. A record type without such rules passes.
//
// For a part, the rules are that it has clear content, opaque content, or both; that by is the address of an assistant
// or a persona; and that conversation, model, parent, and a tool result's call each name a record of the type
// their descriptions give.
//
// CheckRules expects a record that [Validator.Validate] accepts, and does not repeat what the schema checks. Another
// app's validator checks only the schema, so a record that CheckRules rejects can still reach other apps.
func CheckRules(nsid string, record []byte) error {
	if nsid != partNSID {
		return nil
	}

	var p struct {
		Conversation string     `json:"conversation"`
		Parent       *strongRef `json:"parent"`
		By           string     `json:"by"`
		Model        strongRef  `json:"model"`
		Kind         struct {
			Type string     `json:"$type"`
			Call *strongRef `json:"call"`
		} `json:"kind"`
		ClearContent  jsontext.Value `json:"clearContent"`
		OpaqueContent jsontext.Value `json:"opaqueContent"`
	}
	if err := json.Unmarshal(record, &p); err != nil {
		return fmt.Errorf("error parsing record: %w", err)
	}

	var errs []error
	if isAbsent(p.ClearContent) && isAbsent(p.OpaqueContent) {
		errs = append(errs, errors.New("a part has clear content, opaque content, or both, and this has neither"))
	}
	errs = append(errs, names("by", p.By, assistantNSID, personaNSID))
	errs = append(errs, names("conversation", p.Conversation, conversationMetaNSID))
	errs = append(errs, names("model", p.Model.URI, modelNSID))
	if p.Parent != nil {
		errs = append(errs, names("parent", p.Parent.URI, partNSID))
	}
	if p.Kind.Type == partNSID+"#toolResult" && p.Kind.Call != nil {
		errs = append(errs, names("call", p.Kind.Call.URI, partNSID))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("error checking rules of %v: %w", nsid, err)
	}
	return nil
}

type strongRef struct {
	URI string `json:"uri"`
}

func isAbsent(v jsontext.Value) bool {
	return len(v) == 0 || v.Kind() == 'n'
}

// names checks that the address in the field names a record in one of the collections.
func names(field, address string, collections ...string) error {
	collection, rkey, err := recordOf(address)
	if err != nil {
		return fmt.Errorf("%v: %w", field, err)
	}
	for _, c := range collections {
		if collection == c && rkey != "" {
			return nil
		}
	}
	return fmt.Errorf("%v names %q, which is not a record in %v", field, address, strings.Join(collections, " or "))
}

// recordOf the address: its collection and record key, each empty if the address has none.
func recordOf(address string) (string, string, error) {
	uri, err := syntax.ParseAnyATURI(address)
	if err != nil {
		return "", "", err
	}
	if uri.IsSpaceURI() {
		u, err := syntax.ParseSpaceURI(address)
		if err != nil {
			return "", "", err
		}
		return u.Collection().String(), u.RecordKey().String(), nil
	}
	u, err := syntax.ParseATURI(address)
	if err != nil {
		return "", "", err
	}
	return u.Collection().String(), u.RecordKey().String(), nil
}
