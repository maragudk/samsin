package space

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/bluesky-social/indigo/api/agnostic"

	"maragu.dev/samsin/llm"
)

// Conversation in a Space.
type Conversation struct {
	Key   string
	Title string
	// Ends is how many parts have no part after them. More than one means that the conversation has branches.
	Ends int

	space *Space
	uri   string
	parts []part
	// unsettled is true if there may be parts in the Space that are not in parts.
	unsettled bool
}

// part of a conversation, as its record and as read from it.
type part struct {
	Record
	value partRecord
	llm.Part
}

func (p part) linked() linkedPart {
	return linkedPart{key: p.key, link: p.link(), parent: p.value.Parent}
}

// StartConversation with an optional title.
func (s *Space) StartConversation(ctx context.Context, title string) (*Conversation, error) {
	r, err := s.prepare(conversationCollection, s.nextKey(), conversationRecord{
		Type:      conversationCollection,
		Title:     title,
		CreatedAt: now(),
	})
	if err != nil {
		return nil, err
	}
	if err := s.write(ctx, r); err != nil {
		return nil, err
	}
	return &Conversation{Key: r.key, Title: title, space: s, uri: r.URI}, nil
}

// OpenConversation with the key, and read its parts. The error is [ErrUnavailable] if the PDS did not give all of it.
// Any other error comes back each time.
func (s *Space) OpenConversation(ctx context.Context, key string) (*Conversation, error) {
	meta, err := s.readConversationRecord(ctx, key)
	if err != nil {
		return nil, err
	}
	var value conversationRecord
	if err := json.Unmarshal(meta.Value, &value); err != nil {
		return nil, fmt.Errorf("error reading %v: %w", meta.URI, err)
	}

	c := &Conversation{Key: key, Title: value.Title, space: s, uri: meta.URI}
	parts, err := c.read(ctx)
	if err != nil {
		return nil, err
	}

	models, err := s.models(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		if err := c.add(ctx, p, models); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (s *Space) readConversationRecord(ctx context.Context, key string) (Record, error) {
	res, err := agnostic.SpaceGetRecord(ctx, s.account.client, conversationCollection, s.account.DID, key, s.Address)
	if isNotFound(err) {
		return Record{}, fmt.Errorf("there is no conversation %v", key)
	}
	if err != nil {
		return Record{}, fmt.Errorf("error reading the conversation %v: %w: %w", key, ErrUnavailable, err)
	}
	return Record{URI: res.Uri, CID: res.Cid, Value: []byte(*res.Value)}, nil
}

// read the records of the conversation's parts, in the order of the chain.
func (c *Conversation) read(ctx context.Context) ([]part, error) {
	records, err := c.space.list(ctx, partCollection)
	if err != nil {
		return nil, err
	}
	var parts []part
	for _, r := range records {
		// A record that cannot be read is trouble for its own conversation only.
		var in struct {
			Conversation string `json:"conversation"`
		}
		if err := json.Unmarshal(r.Value, &in); err != nil || in.Conversation != c.uri {
			continue
		}
		p := part{Record: r}
		if err := json.Unmarshal(r.Value, &p.value); err != nil {
			return nil, fmt.Errorf("error reading %v: %w", r.URI, err)
		}
		parts = append(parts, p)
	}
	parts, ends, err := chain(parts, part.linked)
	if err != nil {
		return nil, fmt.Errorf("error ordering the parts of the conversation %v: %w", c.Key, err)
	}
	c.Ends = ends
	return parts, nil
}

// models in the Space by their links. One that cannot be read is left out.
func (s *Space) models(ctx context.Context) (map[strongRef]llm.Info, error) {
	records, err := s.list(ctx, modelCollection)
	if err != nil {
		return nil, err
	}
	models := map[strongRef]llm.Info{}
	for _, r := range records {
		var m modelRecord
		if err := json.Unmarshal(r.Value, &m); err != nil {
			continue
		}
		models[r.link()] = llm.Info{Name: m.Name, DisplayName: m.DisplayName, Provider: m.Provider}
	}
	return models, nil
}

// add a part whose record is in the Space, after reading from the record what a model needs of it.
func (c *Conversation) add(ctx context.Context, p part, models map[strongRef]llm.Info) error {
	fail := func(err error) error {
		return fmt.Errorf("error reading %v: %w", p.URI, err)
	}

	model, ok := models[p.value.Model]
	if !ok {
		return fail(fmt.Errorf("it names a model that is not in the Space, cannot be read, or has changed since: %v", p.value.Model.URI))
	}
	p.Part = llm.Part{
		Key:      p.key,
		ByPerson: strings.Contains(p.value.By, "/"+personaCollection+"/"),
		Model:    model,
	}

	var k struct {
		Type string `json:"$type"`
	}
	if err := json.Unmarshal(p.value.Kind, &k); err != nil {
		return fail(err)
	}
	isText := false
	switch k.Type {
	case messageType:
		p.Kind = llm.Message
	case thoughtType:
		// A model that makes images can have some among its thoughts.
		p.Kind = llm.Thought
	case toolCallType:
		p.Kind = llm.ToolCall
		isText = true
	case toolResultType:
		p.Kind = llm.ToolResult
	default:
		// A kind from another app, or from a later version. It keeps its place in the chain, and all that is known is
		// whether it has opaque data.
		p.Kind = llm.Kind(k.Type)
		opaque, err := c.space.readContent(ctx, p.value.OpaqueContent, true)
		if err != nil {
			return fail(err)
		}
		if opaque != nil {
			p.Opaque = opaque.Text
		}
		c.parts = append(c.parts, p)
		return nil
	}

	var known kind
	if err := json.Unmarshal(p.value.Kind, &known); err != nil {
		return fail(err)
	}
	p.Tool, p.Failed = known.Name, known.Failed
	if p.Kind == llm.ToolResult {
		if known.Call == nil {
			return fail(errors.New("it names no tool call"))
		}
		call, ok := c.find(func(other part) bool { return other.Kind == llm.ToolCall && other.link() == *known.Call })
		if !ok {
			return fail(fmt.Errorf("it is the result of a call that does not come before it, or has changed since: %v", known.Call.URI))
		}
		p.Tool, p.Call = call.Tool, call.Key
	}

	var err error
	if p.Clear, err = c.space.readContent(ctx, p.value.ClearContent, isText); err != nil {
		return fail(err)
	}
	opaque, err := c.space.readContent(ctx, p.value.OpaqueContent, true)
	if err != nil {
		return fail(err)
	}
	if opaque != nil {
		p.Opaque = opaque.Text
	}
	c.parts = append(c.parts, p)
	return nil
}

func (c *Conversation) find(match func(part) bool) (part, bool) {
	for _, p := range c.parts {
		if match(p) {
			return p, true
		}
	}
	return part{}, false
}

// Parts in the order of the chain.
func (c *Conversation) Parts() []llm.Part {
	var parts []llm.Part
	for _, p := range c.parts {
		parts = append(parts, p.Part)
	}
	return parts
}

// OpenCalls are the tool calls since the person last said something that have no result yet.
func (c *Conversation) OpenCalls() []llm.Part {
	hasResult := map[string]bool{}
	start := len(c.parts)
	for start > 0 && !c.parts[start-1].ByPerson {
		start--
		hasResult[c.parts[start].Call] = true
	}
	var calls []llm.Part
	for _, p := range c.parts[start:] {
		if p.Kind == llm.ToolCall && !hasResult[p.Key] {
			calls = append(calls, p.Part)
		}
	}
	return calls
}

// AppendByPerson writes messages by the person at the end of the conversation, one part for each. accept is called with
// the content as it will be stored, before anything is written, and an error from it stops the write. It is called again
// for each new attempt, if the PDS disagrees about the type of a blob.
func (c *Conversation) AppendByPerson(ctx context.Context, accept func([]llm.Part) error, contents ...llm.Content) ([]llm.Part, error) {
	model, err := c.space.modelLink(ctx, llm.Info{Name: "brain", Provider: "human"})
	if err != nil {
		return nil, err
	}
	var drafts []draft
	for _, content := range contents {
		clear, err := c.space.content(ctx, content, llm.Message)
		if err != nil {
			return nil, err
		}
		drafts = append(drafts, draft{by: personaCollection, model: model, kind: kind{Type: messageType}, clear: clear})
	}
	return c.append(ctx, accept, drafts)
}

// AppendAnswer writes a whole answer by the assistant at the end of the conversation, one part for each piece. Either all
// of it is written, or nothing.
func (c *Conversation) AppendAnswer(ctx context.Context, info llm.Info, offered []llm.Tool, pieces []llm.Piece) ([]llm.Part, error) {
	model, err := c.space.modelLink(ctx, info)
	if err != nil {
		return nil, err
	}
	tools, err := c.space.toolsLink(ctx, offered)
	if err != nil {
		return nil, err
	}

	var drafts []draft
	for _, piece := range pieces {
		d := draft{by: assistantCollection, model: model, tools: tools}
		switch piece.Kind {
		case llm.Message:
			d.kind = kind{Type: messageType}
		case llm.Thought:
			d.kind = kind{Type: thoughtType}
		case llm.ToolCall:
			d.kind = kind{Type: toolCallType, Name: piece.Tool}
		default:
			return nil, fmt.Errorf("error writing an answer: a model does not make a part of the kind %q", piece.Kind)
		}
		if piece.Clear != nil {
			if d.clear, err = c.space.content(ctx, *piece.Clear, piece.Kind); err != nil {
				return nil, err
			}
		}
		if piece.Opaque != "" {
			opaque, err := c.space.textContent(ctx, piece.Opaque, "application/octet-stream", false)
			if err != nil {
				return nil, err
			}
			d.opaque = &opaque
		}
		drafts = append(drafts, d)
	}
	return c.append(ctx, nil, drafts)
}

// AppendResult writes what a tool returned at the end of the conversation. The result is by the same assistant as its
// call, and names the same model and tool set.
func (c *Conversation) AppendResult(ctx context.Context, callKey, output string, failed bool) (llm.Part, error) {
	call, ok := c.find(func(p part) bool { return p.Kind == llm.ToolCall && p.Key == callKey })
	if !ok {
		return llm.Part{}, fmt.Errorf("error writing a result: there is no tool call %v", callKey)
	}
	clear, err := c.space.textContent(ctx, output, "text/plain", true)
	if err != nil {
		return llm.Part{}, err
	}
	parts, err := c.append(ctx, nil, []draft{{
		by:    assistantCollection,
		model: call.value.Model,
		tools: call.value.Tools,
		kind:  kind{Type: toolResultType, Call: new(call.link()), Failed: failed},
		clear: &clear,
	}})
	if err != nil {
		return llm.Part{}, err
	}
	return parts[0], nil
}

// content for the record of a part.
func (s *Space) content(ctx context.Context, c llm.Content, kind llm.Kind) (*content, error) {
	var stored content
	var err error
	switch {
	case c.File != nil:
		stored, err = s.blobContent(ctx, c.File.Data, c.File.MIMEType)
	case kind == llm.ToolCall:
		stored, err = s.textContent(ctx, c.Text, "application/json", false)
	case c.Name != "" && utf8.ValidString(c.Text):
		// It was a file, and only a blob can have the name.
		stored, err = s.blobContent(ctx, []byte(c.Text), "text/plain")
	default:
		stored, err = s.textContent(ctx, c.Text, "text/plain", kind == llm.Message)
	}
	if stored.Blob != nil && c.Name != "" {
		stored.Name = c.Name
	}
	return &stored, err
}

// draft of a part that is not written yet.
type draft struct {
	by     string
	model  strongRef
	tools  *strongRef
	kind   kind
	clear  *content
	opaque *content
}

// append the drafts to the conversation, all of them or none, each with the one before it as its parent.
func (c *Conversation) append(ctx context.Context, accept func([]llm.Part) error, drafts []draft) ([]llm.Part, error) {
	if len(drafts) == 0 {
		return nil, nil
	}
	if c.unsettled {
		return nil, fmt.Errorf("error writing to the conversation %v: %w. Open the conversation again to see", c.Key, errUnknownOutcome)
	}

	var blobs []*blob
	for _, d := range drafts {
		for _, stored := range []*content{d.clear, d.opaque} {
			if stored != nil && stored.Blob != nil {
				blobs = append(blobs, stored.Blob)
			}
		}
	}
	var added []llm.Part
	err := c.space.agreeOnBlobs(blobs, func() error {
		var err error
		added, err = c.write(ctx, accept, drafts)
		return err
	})
	return added, err
}

// write the drafts with the types that are in their blobs, if accept takes them. See [Conversation.append].
func (c *Conversation) write(ctx context.Context, accept func([]llm.Part) error, drafts []draft) ([]llm.Part, error) {
	var parent *strongRef
	if n := len(c.parts); n > 0 {
		parent = new(c.parts[n-1].link())
	}

	var records []Record
	var parts []part
	for _, d := range drafts {
		value := partRecord{
			Type:         partCollection,
			Conversation: c.uri,
			Parent:       parent,
			By:           c.space.uri(d.by, "self"),
			Model:        d.model,
			Tools:        d.tools,
			CreatedAt:    now(),
		}
		var err error
		if value.Kind, err = json.Marshal(d.kind); err != nil {
			return nil, fmt.Errorf("error encoding a part: %w", err)
		}
		if d.clear != nil {
			if value.ClearContent, err = json.Marshal(d.clear); err != nil {
				return nil, fmt.Errorf("error encoding a part: %w", err)
			}
		}
		if d.opaque != nil {
			if value.OpaqueContent, err = json.Marshal(d.opaque); err != nil {
				return nil, fmt.Errorf("error encoding a part: %w", err)
			}
		}

		r, err := c.space.prepare(partCollection, c.space.nextKey(), value)
		if err != nil {
			return nil, err
		}
		parent = new(r.link())
		records = append(records, r)
		parts = append(parts, part{Record: r})
	}

	// From here on the parts are what their records say, as they would be if they were read back later.
	models, err := c.space.models(ctx)
	if err != nil {
		return nil, err
	}
	extended := &Conversation{Key: c.Key, space: c.space, uri: c.uri, parts: c.parts[:len(c.parts):len(c.parts)]}
	for _, p := range parts {
		if err := json.Unmarshal(p.Value, &p.value); err != nil {
			return nil, fmt.Errorf("error reading %v: %w", p.URI, err)
		}
		if err := extended.add(ctx, p, models); err != nil {
			return nil, err
		}
	}
	added := extended.Parts()[len(c.parts):]
	if accept != nil {
		if err := accept(added); err != nil {
			return nil, err
		}
	}

	if err := c.space.write(ctx, records...); err != nil {
		c.unsettled = errors.Is(err, errUnknownOutcome)
		return nil, err
	}
	c.parts = extended.parts
	c.Ends = max(c.Ends, 1)
	return added, nil
}

// Records of the conversation as they are in the Space now: its own, and then its parts in the order of the chain.
func (c *Conversation) Records(ctx context.Context) ([]Record, error) {
	meta, err := c.space.readConversationRecord(ctx, c.Key)
	if err != nil {
		return nil, err
	}
	parts, err := (&Conversation{Key: c.Key, space: c.space, uri: c.uri}).read(ctx)
	if err != nil {
		return nil, err
	}
	records := []Record{meta}
	for _, p := range parts {
		records = append(records, p.Record)
	}
	return records, nil
}
