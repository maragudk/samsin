package lexicons

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/bluesky-social/indigo/atproto/syntax"
)

// CheckRules that a record, given as JSON, follows the rules that the record Lexicon with the given NSID states in its
// descriptions and cannot express in its schema. A record type without such rules passes.
//
// For a part, the rules are that it has clear content, opaque content, or both; that by is the address of an assistant
// or a persona; that conversation, model, tools, parent, and a tool result's call each name a record of the type their
// descriptions give; that a part by a persona names no tool set; and that a tool call and a tool result name one.
//
// Rules that take more than the part itself are not checked, such as that a tool result names the same model and the
// same tool set as its call.
//
// Nor is the MIME type that a record gives beside a blob. The schema lets it be left out, and no description says more of
// its form than that it is one.
//
// CheckRules expects a record that [Validator.Validate] accepts, and does not repeat what the schema checks. The schema
// alone accepts records that CheckRules rejects.
func CheckRules(nsid string, record []byte) error {
	const partNSID = "org.samsin.alpha.conversation.part"
	if nsid != partNSID {
		return nil
	}

	var p struct {
		Conversation string     `json:"conversation"`
		Parent       *strongRef `json:"parent"`
		By           string     `json:"by"`
		Model        strongRef  `json:"model"`
		Tools        *strongRef `json:"tools"`
		Kind         struct {
			Type string `json:"$type"`
			// Call is read only for a tool result, since a kind the schema does not know may hold anything.
			Call jsontext.Value `json:"call"`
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
	errs = append(errs, names("by", p.By, "org.samsin.alpha.assistant", "org.samsin.alpha.persona"))
	errs = append(errs, names("conversation", p.Conversation, "org.samsin.alpha.conversation.meta"))
	errs = append(errs, names("model", p.Model.URI, "org.samsin.alpha.model"))
	isToolCallOrResult := p.Kind.Type == partNSID+"#toolCall" || p.Kind.Type == partNSID+"#toolResult"
	if p.Tools != nil {
		errs = append(errs, names("tools", p.Tools.URI, "org.samsin.alpha.tools"))
		if names("by", p.By, "org.samsin.alpha.persona") == nil {
			errs = append(errs, errors.New("a part by a person names no tool set, and this names one"))
		}
	} else if isToolCallOrResult {
		errs = append(errs, errors.New("a tool call and a tool result name a tool set, and this names none"))
	}
	if p.Parent != nil {
		errs = append(errs, names("parent", p.Parent.URI, partNSID))
	}
	if p.Kind.Type == partNSID+"#toolResult" && !isAbsent(p.Kind.Call) {
		var call strongRef
		if err := json.Unmarshal(p.Kind.Call, &call); err != nil {
			return fmt.Errorf("error parsing record: %w", err)
		}
		errs = append(errs, names("call", call.URI, partNSID))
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
	if strings.HasPrefix(address, "at:space/") {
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
