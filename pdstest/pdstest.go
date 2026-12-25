// Package pdstest has accounts on the local test network for tests, and plain calls to its PDS.
package pdstest

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Account on the test network, with a session of its own.
type Account struct {
	Host     string
	Handle   string
	Password string
	DID      string
	Token    string
}

// Host is the URL of the test network's PDS.
func Host(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "testnet", "addresses.env"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(b)) {
		if host, ok := strings.CutPrefix(line, "PDS_URL="); ok {
			return strings.TrimSpace(host)
		}
	}
	t.Fatal("there is no PDS_URL in testnet/addresses.env")
	return ""
}

// NewAccount with a random handle.
func NewAccount(t *testing.T) Account {
	t.Helper()
	a := Account{Host: Host(t), Handle: "t" + strings.ToLower(rand.Text()[:12]) + ".test", Password: "hunter2"}
	status, body := Post(t, "", "com.atproto.server.createAccount", map[string]any{
		"handle": a.Handle, "email": a.Handle + "@example.com", "password": a.Password,
	})
	if status != http.StatusOK {
		t.Fatalf("creating an account got %v: %s", status, body)
	}
	var res struct{ DID, AccessJwt string }
	unmarshal(t, body, &res)
	a.DID, a.Token = res.DID, res.AccessJwt
	return a
}

// Get from the PDS as the holder of the token, or without credentials if it is empty.
func Get(t *testing.T, token, nsid string, params map[string]string) (int, []byte) {
	t.Helper()
	query := url.Values{}
	for name, value := range params {
		query.Set(name, value)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, Host(t)+"/xrpc/"+nsid+"?"+query.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return do(t, token, req)
}

// Post JSON to the PDS as the holder of the token, or without credentials if it is empty.
func Post(t *testing.T, token, nsid string, body any) (int, []byte) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, Host(t)+"/xrpc/"+nsid, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	return do(t, token, req)
}

// Upload a blob to the account as the MIME type, and return the reference that the PDS answers with.
func (a Account) Upload(t *testing.T, data []byte, mimeType string) map[string]any {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, a.Host+"/xrpc/com.atproto.repo.uploadBlob", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mimeType)
	status, body := do(t, a.Token, req)
	if status != http.StatusOK {
		t.Fatalf("uploading a blob got %v: %s", status, body)
	}
	var res struct{ Blob map[string]any }
	unmarshal(t, body, &res)
	return res.Blob
}

func do(t *testing.T, token string, req *http.Request) (int, []byte) {
	t.Helper()
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the test network does not answer. Start it with: make testnet-up. %v", err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, b
}

// Record in a Space, as the PDS lists it.
type Record struct {
	Collection string
	RKey       string
	CID        string
	Value      json.RawMessage
}

// Space of the account, which must have exactly one.
func (a Account) Space(t *testing.T) string {
	t.Helper()
	status, body := Get(t, a.Token, "com.atproto.space.listSpaces", nil)
	var res struct{ Spaces []struct{ Space string } }
	unmarshal(t, body, &res)
	if status != http.StatusOK || len(res.Spaces) != 1 {
		t.Fatalf("want one Space, and the PDS answered %v: %s", status, body)
	}
	return res.Spaces[0].Space
}

// Records in the Space, in all collections.
func (a Account) Records(t *testing.T, space string) []Record {
	t.Helper()
	var records []Record
	params := map[string]string{"space": space, "repo": a.DID, "limit": "100"}
	for {
		status, body := Get(t, a.Token, "com.atproto.space.listRecords", params)
		if status != http.StatusOK {
			t.Fatalf("listing records got %v: %s", status, body)
		}
		var res struct {
			Cursor  string
			Records []Record
		}
		unmarshal(t, body, &res)
		records = append(records, res.Records...)
		if res.Cursor == "" {
			return records
		}
		params["cursor"] = res.Cursor
	}
}

// Blob in the Space.
func (a Account) Blob(t *testing.T, space, cid string) []byte {
	t.Helper()
	status, body := Get(t, a.Token, "com.atproto.space.getBlob", map[string]string{"space": space, "repo": a.DID, "cid": cid})
	if status != http.StatusOK {
		t.Fatalf("fetching the blob %v got %v: %s", cid, status, body)
	}
	return body
}

// EventsUntil the marker is on the PDS's public event stream: everything on the stream from its start up to there.
func EventsUntil(t *testing.T, marker string) []byte {
	t.Helper()
	con, err := net.Dial("tcp", strings.TrimPrefix(Host(t), "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = con.Close() }()
	if err := con.SetDeadline(time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	// Asks for a WebSocket by hand, and then only reads. The key is any 16 bytes.
	req, err := http.NewRequest(http.MethodGet, Host(t)+"/xrpc/com.atproto.sync.subscribeRepos?cursor=0", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "c2Ftc2luLXNtb2tlLWNoaw==")
	if err := req.Write(con); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(con)
	res, err := http.ReadResponse(r, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("the event stream did not open: %v", res.Status)
	}

	var events []byte
	buffer := make([]byte, 64*1024)
	for !bytes.Contains(events, []byte(marker)) {
		n, err := r.Read(buffer)
		events = append(events, buffer[:n]...)
		if err != nil {
			t.Fatalf("the event stream ended before %q was on it: %v", marker, err)
		}
	}
	return events
}

func unmarshal(t *testing.T, b []byte, into any) {
	t.Helper()
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatalf("error reading %s: %v", b, err)
	}
}
