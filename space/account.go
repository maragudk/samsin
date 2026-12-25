// Package space reads and writes the private Space of an assistant, in a person's own atproto account.
//
// The records in the Space are the only state. A record is checked against its Lexicon, samsin's rules, and the form of
// its key before it is written. The parts of a [Conversation] are always what their records say, also right after they are
// written.
package space

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"maragu.dev/samsin/lexicons"
)

const (
	spaceType              = "org.samsin.alpha.space.assistant"
	assistantCollection    = "org.samsin.alpha.assistant"
	personaCollection      = "org.samsin.alpha.persona"
	modelCollection        = "org.samsin.alpha.model"
	toolsCollection        = "org.samsin.alpha.tools"
	conversationCollection = "org.samsin.alpha.conversation.meta"
	partCollection         = "org.samsin.alpha.conversation.part"
)

// Account of a person, with a session open at its PDS.
type Account struct {
	DID    string
	Handle string

	client    *atclient.APIClient
	validator *lexicons.Validator
	clock     *syntax.TIDClock
}

type LogInOptions struct {
	// Host is the URL of the PDS.
	Host     string
	Handle   string
	Password string
	// Log is optional. It gets a line for each request, without credentials.
	Log *slog.Logger
}

// LogIn to an account with its password.
func LogIn(ctx context.Context, opts LogInOptions) (*Account, error) {
	validator, err := lexicons.NewValidator()
	if err != nil {
		return nil, err
	}

	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	opts.Log.Debug("Opening a session at the PDS", "host", opts.Host, "handle", opts.Handle)
	loginCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client, err := atclient.LoginWithPasswordHost(loginCtx, opts.Host, opts.Handle, opts.Password, "", nil)
	if err != nil {
		return nil, fmt.Errorf("error opening a session for %v at %v: %w", opts.Handle, opts.Host, err)
	}
	client.Client = &http.Client{Timeout: 2 * time.Minute, Transport: &loggingTransport{log: opts.Log}}

	return &Account{
		DID:       client.AccountDID.String(),
		Handle:    opts.Handle,
		client:    client,
		validator: validator,
		// Two programs that write in the same microsecond get different keys, unless they also draw the same clock ID.
		clock: syntax.NewTIDClock(rand.UintN(1024)),
	}, nil
}

// Spaces of the account's assistants.
func (a *Account) Spaces(ctx context.Context) ([]*Space, error) {
	var spaces []*Space
	var cursor string
	for {
		res, err := comatproto.SpaceListSpaces(ctx, a.client, cursor, 100, a.DID, spaceType)
		if err != nil {
			return nil, fmt.Errorf("error listing Spaces: %w", err)
		}
		for _, view := range res.Spaces {
			s, err := a.open(ctx, view.Space)
			if err != nil {
				return nil, err
			}
			spaces = append(spaces, s)
		}
		if res.Cursor == nil || *res.Cursor == "" {
			return spaces, nil
		}
		cursor = *res.Cursor
	}
}

// CreateSpace for an assistant. It is empty until [Space.CreateAssistant] and [Space.CreatePersona] are called.
func (a *Account) CreateSpace(ctx context.Context) (*Space, error) {
	res, err := comatproto.SpaceCreateSpace(ctx, a.client, &comatproto.SpaceCreateSpace_Input{
		SpaceType: spaceType,
		Policy:    &comatproto.SpaceCreateSpace_Input_Policy{PersonalspacePolicy: &comatproto.PersonalspacePolicy{}},
	})
	if err != nil {
		return nil, fmt.Errorf("error creating a Space: %w", err)
	}
	return a.open(ctx, res.Space)
}

func (a *Account) open(ctx context.Context, address string) (*Space, error) {
	if _, err := syntax.ParseSpaceRef(address); err != nil {
		return nil, fmt.Errorf("error reading the address of a Space: %w", err)
	}
	res, err := comatproto.SpaceGetSpace(ctx, a.client, address)
	if err != nil {
		return nil, fmt.Errorf("error reading who has access to the Space %v: %w", address, err)
	}
	s := &Space{
		Address:  address,
		Personal: res.Policy != nil && res.Policy.PersonalspacePolicy != nil,
		account:  a,
		blobs:    map[string][]byte{},
		// It is not read from the records. A blob that one of them names can be named with any type.
		blobTypes: map[string]string{},
	}

	if s.AssistantName, err = s.readName(ctx, assistantCollection); err != nil {
		return nil, err
	}
	if s.PersonName, err = s.readName(ctx, personaCollection); err != nil {
		return nil, err
	}
	return s, nil
}

// isNotFound reports whether the PDS answered that there is no such record.
func isNotFound(err error) bool {
	var apiErr *atclient.APIError
	return errors.As(err, &apiErr) && apiErr.Name == "RecordNotFound"
}

type loggingTransport struct {
	log *slog.Logger
}

// RoundTrip satisfies [http.RoundTripper]. It logs no headers, since they hold the credentials.
func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	res, err := http.DefaultTransport.RoundTrip(req)
	attrs := []any{"method", req.Method, "url", req.URL.String(), "bytes", req.ContentLength, "duration", time.Since(start)}
	if err != nil {
		t.log.Debug("Request to the PDS failed", append(attrs, "error", err)...)
		return nil, err
	}
	t.log.Debug("Request to the PDS", append(attrs, "status", res.StatusCode)...)
	return res, nil
}
