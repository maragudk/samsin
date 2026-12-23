package space

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/bluesky-social/indigo/api/agnostic"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"maragu.dev/samsin/llm"
)

// Space of one assistant.
type Space struct {
	Address string
	// Personal is true if nobody but the person, and the apps they let in, can read the Space.
	Personal bool
	// AssistantName is empty if the Space has no assistant yet.
	AssistantName string
	// PersonName is empty if the Space has no persona yet.
	PersonName string

	account *Account
	blobs   map[string][]byte
}

// readName of the assistant or the persona, or an empty string if there is no such record.
func (s *Space) readName(ctx context.Context, collection string) (string, error) {
	res, err := agnostic.SpaceGetRecord(ctx, s.account.client, collection, s.account.DID, "self", s.Address)
	if isNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("error reading %v: %w", collection, err)
	}
	var r named
	if err := json.Unmarshal(*res.Value, &r); err != nil {
		return "", fmt.Errorf("error reading %v: %w", collection, err)
	}
	return r.Name, nil
}

// CreateAssistant with the name, in a Space that has none.
func (s *Space) CreateAssistant(ctx context.Context, name string) error {
	if err := s.createNamed(ctx, assistantCollection, name); err != nil {
		return err
	}
	s.AssistantName = name
	return nil
}

// CreatePersona of the person with the name, in a Space that has none.
func (s *Space) CreatePersona(ctx context.Context, name string) error {
	if err := s.createNamed(ctx, personaCollection, name); err != nil {
		return err
	}
	s.PersonName = name
	return nil
}

func (s *Space) createNamed(ctx context.Context, collection, name string) error {
	r, err := s.prepare(collection, "self", named{Type: collection, Name: name, CreatedAt: now()})
	if err != nil {
		return err
	}
	return s.write(ctx, r)
}

// modelLink to the record of the model, which is written if there is none with the same content.
func (s *Space) modelLink(ctx context.Context, info llm.Info) (strongRef, error) {
	want := modelRecord{Type: modelCollection, Name: info.Name, DisplayName: info.DisplayName, Provider: info.Provider}
	return findOrWrite(ctx, s, modelCollection, want, func(r *modelRecord) *string { return &r.CreatedAt })
}

// toolsLink to the record of the tool set, which is written if there is none with the same content. It is nil if there
// are no tools.
func (s *Space) toolsLink(ctx context.Context, tools []llm.Tool) (*strongRef, error) {
	if len(tools) == 0 {
		return nil, nil
	}
	want := toolsRecord{Type: toolsCollection}
	for _, t := range tools {
		schema, err := s.textContent(ctx, t.Schema, "application/json", false)
		if err != nil {
			return nil, err
		}
		want.Tools = append(want.Tools, toolRecord{Name: t.Name, Description: t.Description, Schema: schema})
	}
	link, err := findOrWrite(ctx, s, toolsCollection, want, func(r *toolsRecord) *string { return &r.CreatedAt })
	return &link, err
}

// findOrWrite a record that is the same as the one wanted, but for when it was created. The oldest is taken if there are
// several.
func findOrWrite[T any](ctx context.Context, s *Space, collection string, want T, createdAt func(*T) *string) (strongRef, error) {
	records, err := s.list(ctx, collection)
	if err != nil {
		return strongRef{}, err
	}
	for _, r := range slices.Backward(records) {
		var have T
		// A record with a member that this program does not know says something else than the one wanted.
		if err := json.Unmarshal(r.Value, &have, json.RejectUnknownMembers(true)); err != nil {
			continue
		}
		*createdAt(&have) = ""
		if reflect.DeepEqual(want, have) {
			return r.link(), nil
		}
	}

	*createdAt(&want) = now()
	r, err := s.prepare(collection, s.nextKey(), want)
	if err != nil {
		return strongRef{}, err
	}
	if err := s.write(ctx, r); err != nil {
		return strongRef{}, err
	}
	return r.link(), nil
}

// Summary of a conversation.
type Summary struct {
	Key   string
	Title string
	Parts int
	// Start of the first text in the conversation.
	Start string

	// latest is the key of the last record written for the conversation.
	latest string
}

// Conversations in the Space, the one last written to first.
func (s *Space) Conversations(ctx context.Context) ([]Summary, error) {
	metas, err := s.list(ctx, conversationCollection)
	if err != nil {
		return nil, err
	}
	parts, err := s.list(ctx, partCollection)
	if err != nil {
		return nil, err
	}

	byURI := map[string]*Summary{}
	var summaries []*Summary
	for _, r := range metas {
		var meta conversationRecord
		if err := json.Unmarshal(r.Value, &meta); err != nil {
			return nil, fmt.Errorf("error reading %v: %w", r.URI, err)
		}
		summary := &Summary{Key: r.key, Title: meta.Title, latest: r.key}
		byURI[r.URI] = summary
		summaries = append(summaries, summary)
	}
	for _, r := range slices.Backward(parts) {
		var p struct {
			Conversation string         `json:"conversation"`
			ClearContent jsontext.Value `json:"clearContent"`
		}
		// A record that cannot be read is trouble for its own conversation only, once that is opened.
		if err := json.Unmarshal(r.Value, &p); err != nil {
			continue
		}
		summary, ok := byURI[p.Conversation]
		if !ok {
			continue
		}
		summary.Parts++
		summary.latest = max(summary.latest, r.key)
		var c content
		if summary.Start == "" && json.Unmarshal(p.ClearContent, &c) == nil && c.Text != nil {
			summary.Start = *c.Text
		}
	}

	slices.SortFunc(summaries, func(a, b *Summary) int { return strings.Compare(b.latest, a.latest) })
	var result []Summary
	for _, summary := range summaries {
		result = append(result, *summary)
	}
	return result, nil
}

func (s *Space) nextKey() string {
	return s.account.clock.Next().String()
}

func now() string {
	return syntax.DatetimeNow().String()
}
