package main

// The ways to send a thought in plain text to a model, above all to another one than thought it.
const (
	thoughtsAsReasoning = "reasoning"
	thoughtsLeftOut     = "left-out"
	// thoughtsAsText sends a thought as if the assistant had said it: as a text before what came after it.
	thoughtsAsText = "text"
)

// settings say how a request is built from a stored conversation. The zero value is the plain way: the least that is
// stored, with made-up tool call IDs.
type settings struct {
	Model string
	// MaxOutput caps the answer, thinking included.
	MaxOutput int

	// OwnIDs uses the provider's IDs for tool calls instead of made-up ones.
	OwnIDs bool
	// Verbatim sends back what the provider sent, byte for byte, where it is from the same provider.
	Verbatim bool
	// NoCallIDs leaves out the IDs of tool calls and results, for Google, Hetzner, and Modal.
	NoCallIDs bool
	// IDs overrides the ID of single tool calls, by the key of the call.
	IDs map[string]string

	// ContentAsString sends a message as a plain string instead of a list with one text, where the API takes both.
	ContentAsString bool
	// OtherGrouping sends consecutive messages by the person the other way: apart where they are sent together, and
	// together where they are sent apart.
	OtherGrouping bool
	// ResultAsBlocks sends a tool result's content as a list with one text instead of a plain string, where the API
	// takes both.
	ResultAsBlocks bool
	// SplitResults sends each tool result in a message of its own instead of all of a turn's in one.
	SplitResults bool

	// Hetzner and Modal.

	// Thoughts is how to send the thoughts of single models, by the name of the model that thought them. A model that is
	// not in it has its thoughts sent as reasoning.
	Thoughts map[string]string
	// ThoughtName is the member a thought goes under. "" is "reasoning", as in the response.
	ThoughtName string
	// Effort is the reasoning effort. "" is "high", the model's default.
	Effort string
	// ImageDetail adds detail: "high" to images.
	ImageDetail bool
	// AudioAsURL sends a sound as a data URL, as an image is, instead of as its bytes and format.
	AudioAsURL bool
	// KeepThoughts asks a chat template that leaves out the thoughts of finished turns to keep them, or some of them.
	KeepThoughts bool

	// Anthropic.

	// OnMismatch is thinking.block_binding.prefix_mismatch_behavior. Unset leaves the choice to the model.
	OnMismatch string
	// ExplicitNotError adds is_error: false to tool results.
	ExplicitNotError bool
	// NoThoughtText leaves the readable text of a thought empty, as the API itself does by default.
	NoThoughtText bool

	// OpenAI.

	// ItemIDs is which item IDs to send: "" none, "own" OpenAI's, or "made-up".
	ItemIDs string
	// NoPhase leaves out the phase of the assistant's messages.
	NoPhase bool
	// NoSummary sends an empty summary with a reasoning item.
	NoSummary bool

	// Google.

	// ResultName is the member a tool result's text goes under, since Google takes only objects. "" is "output".
	ResultName string
	// DummySignature goes on a function call that starts a step and has no signature of Google's.
	DummySignature string
	// ThoughtSummaries sends back the readable thoughts too.
	ThoughtSummaries bool
}

// callID is the ID a tool call and its result go under: the record key of the call's part, unless s says otherwise.
func (s settings) callID(call piece) string {
	if id, ok := s.IDs[call.Key]; ok {
		return id
	}
	if s.OwnIDs || s.Verbatim {
		return call.ProviderID
	}
	return call.Key
}
