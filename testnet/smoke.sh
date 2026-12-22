#!/bin/bash
# Checks that the running test network does what samsin needs. Start it with `make testnet-up`.
#
# It needs only Docker, and curl and jq, which come with macOS. It makes two new accounts on each
# run, so it can run any number of times against one network. It stops at the first check that fails.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:$HOME/.docker/bin"

# shellcheck source=addresses.env
source testnet/addresses.env

readonly space_type=org.samsin.alpha.space.assistant
# The made-up account in the addresses under examples/, and the key of its Space.
readonly example_did=did:plc:k3m7q2xw5vjd4nrf6tyhb2lc
readonly space_key=3n56a2av7k22b
readonly image=site/og.png

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

checks=0
ok() { checks=$((checks + 1)); echo "ok    $1"; }
fail() {
  echo "FAIL  $1" >&2
  exit 1
}
# Like fail, for when the PDS's last response says what went wrong.
fail_response() {
  echo "FAIL  $1" >&2
  echo "      The PDS answered $status: $(head -c 500 "$tmp/body")" >&2
  exit 1
}
trap 'echo "FAIL  line $LINENO: $BASH_COMMAND" >&2' ERR

compose() { docker compose --env-file testnet/addresses.env -f testnet/compose.yaml "$@"; }

# Calls the PDS as the holder of a token, or without credentials if the token is empty. Sets $status
# and leaves the body in $tmp/body.
status=
request() {
  local token=$1 nsid=$2
  shift 2
  if [ -n "$token" ]; then set -- -H "authorization: Bearer $token" "$@"; fi
  : > "$tmp/body"
  status=$(curl -sS --max-time 20 -o "$tmp/body" -w '%{http_code}' "$@" "$PDS_URL/xrpc/$nsid") ||
    fail "$nsid: no answer from $PDS_URL"
}

# get TOKEN NSID [NAME=VALUE...]
get() {
  local token=$1 nsid=$2 args=(-G) param
  shift 2
  for param in "$@"; do args+=(--data-urlencode "$param"); done
  request "$token" "$nsid" "${args[@]}"
}

# post TOKEN NSID JSON
post() { request "$1" "$2" -H 'content-type: application/json' --data-binary "$3"; }

field() { jq -er "$1" "$tmp/body"; }

expect_ok() { [ "$status" = 200 ] || fail_response "$1"; }

# expect_error STATUS ERROR WHAT
expect_error() {
  [ "$status" = "$1" ] && [ "$(jq -r .error "$tmp/body")" = "$2" ] || fail_response "$3: wanted $1 $2"
}

create_account() {
  post "" com.atproto.server.createAccount \
    "$(jq -nc --arg h "$1" '{handle: $h, email: ($h + "@example.com"), password: "hunter2"}')"
  expect_ok "create the account $1"
}

# --- The environment ---

[ -n "$(compose ps --status running --quiet testnet)" ] || fail "the network is not running. Start it with: make testnet-up"

for port in "$PLC_PORT" "$PDS_PORT"; do
  [ "$(compose port testnet "$port")" = "127.0.0.1:$port" ] || fail "port $port is not published on 127.0.0.1 only"
done
ok "the ports are published on 127.0.0.1 only"

lookup=$(compose exec -T testnet node -e \
  'require("dns").lookup("example.com", (err) => console.log(err ? "no answer" : "resolved"))')
[ "$lookup" = "no answer" ] || fail "a public name resolves inside the container: $lookup"
ok "no public name resolves inside the container"

# --- Accounts ---

run=$RANDOM
create_account "alice-$run.test"
did=$(field .did)
create_account "bob-$run.test"

post "" com.atproto.server.createSession "$(jq -nc --arg h "alice-$run.test" '{identifier: $h, password: "hunter2"}')"
expect_ok "open a session"
[ "$(field .did)" = "$did" ] || fail "the session is for another account"
alice=$(field .accessJwt)
post "" com.atproto.server.createSession "$(jq -nc --arg h "bob-$run.test" '{identifier: $h, password: "hunter2"}')"
expect_ok "open a session for the second account"
bob=$(field .accessJwt)
ok "an account can be created, and a session opened with its password"

[ "$(curl -sS --max-time 20 "$PLC_URL/$did" | jq -r .id)" = "$did" ] || fail "the local PLC does not know $did"
ok "the account's identity is in the local PLC"

# --- A Space ---

post "$alice" com.atproto.space.createSpace "$(jq -nc --arg t "$space_type" --arg k "$space_key" \
  '{spaceType: $t, skey: $k, policy: {"$type": "com.atproto.personalspace.policy"}}')"
expect_ok "create a Space"
space=$(field .space)
[ "$space" = "at:space/$did/$space_type/$space_key" ] || fail "unexpected address for the Space: $space"
ok "a personal Space of type $space_type can be created"

# --- Records ---
#
# The Space and its records get the keys that the addresses in examples/ use, so the examples' links
# come true once the made-up account in them is replaced. A part's own content hash changes with
# that, so the hash in each strong link is replaced with the one the PDS gave the linked record.
# The examples' blobs do not exist either: each is replaced with one uploaded here.

echo '{}' > "$tmp/cids" # Content hash by record key.
echo '[]' > "$tmp/blobs"

# upload FILE MIME-TYPE: leaves the blob object in $tmp/blob
upload() {
  request "$alice" com.atproto.repo.uploadBlob -H "content-type: $2" --data-binary "@$1"
  expect_ok "upload $1"
  jq .blob "$tmp/body" > "$tmp/blob"
  [ "$(jq -r .mimeType "$tmp/blob")" = "$2" ] || fail "the PDS changed the blob's MIME type from $2"
  jq --arg f "$1" --slurpfile b "$tmp/blob" '. + [{file: $f, blob: $b[0]}]' "$tmp/blobs" > "$tmp/blobs.new"
  mv "$tmp/blobs.new" "$tmp/blobs"
}

# create COLLECTION KEY RECORD-FILE: writes a record
create() {
  jq -c --arg space "$space" --arg repo "$did" --arg collection "$1" --arg rkey "$2" \
    '{space: $space, repo: $repo, collection: $collection, rkey: $rkey, record: .}' "$3" > "$tmp/input"
  post "$alice" com.atproto.space.createRecord "@$tmp/input"
}

# round_trip EXAMPLE KEY [BLOB-FILE MIME-TYPE]: writes an example, and reads it back
round_trip() {
  local collection
  collection=$(dirname "$1")
  echo null > "$tmp/blob"
  if [ $# -gt 2 ]; then upload "$3" "$4"; fi
  sed "s/$example_did/$did/g" "examples/$1" | jq --slurpfile cids "$tmp/cids" --slurpfile blob "$tmp/blob" '
    walk(
      if type == "object" and has("uri") and has("cid")
      then .cid = ($cids[0][.uri | split("/") | last] // error("link to an unwritten record: \(.uri)"))
      elif type == "object" and .["$type"] == "blob"
      then $blob[0] // error("the example has a blob, and none was given")
      else . end
    )' > "$tmp/record"

  create "$collection" "$2" "$tmp/record"
  expect_ok "write $1"
  [ "$(field .validationStatus)" = unknown ] || fail "$1: validationStatus is no longer 'unknown'"
  local cid
  cid=$(field .cid)
  jq --arg k "$2" --arg c "$cid" '.[$k] = $c' "$tmp/cids" > "$tmp/cids.new"
  mv "$tmp/cids.new" "$tmp/cids"

  get "$alice" com.atproto.space.getRecord "space=$space" "repo=$did" "collection=$collection" "rkey=$2"
  expect_ok "read $1"
  [ "$(field .cid)" = "$cid" ] || fail "$1 came back with another content hash"
  cmp -s <(jq -S . "$tmp/record") <(jq -S .value "$tmp/body") || fail_response "$1 came back changed"
  ok "written and read back unchanged: $1"
}

# The first is text and the second is random bytes, like the content the examples stand for.
jq -nc '{varieties: [range(2000) | "Grandad'"'"'s runner beans, packet \(.)"]}' > "$tmp/arguments.json"
head -c 3172 /dev/urandom > "$tmp/opaque"

part=org.samsin.alpha.conversation.part
round_trip org.samsin.alpha.assistant/assistant.json self
round_trip org.samsin.alpha.persona/persona.json self
round_trip org.samsin.alpha.model/brain.json 3n56a424bc22b
round_trip org.samsin.alpha.model/local-model.json 3n56a46uu422b
round_trip org.samsin.alpha.conversation.meta/titled.json 3n56a5tdd222b
round_trip $part/01-message.json 3n56a64uio22b
round_trip $part/02-message-image.json 3n56a6aokw22b "$image" image/png
round_trip $part/03-thought.json 3n56a6bt6s22b
round_trip $part/04-tool-call.json 3n56a6dk4m22b
round_trip $part/05-tool-call-blob.json 3n56a6dn6b22b "$tmp/arguments.json" application/json
round_trip $part/06-tool-result-failed.json 3n56a6ein622b
round_trip $part/07-tool-result.json 3n56a6fh5q22b
round_trip $part/08-message.json 3n56a6gh2222b "$tmp/opaque" application/octet-stream

get "$alice" com.atproto.space.listRecords "space=$space" "repo=$did" "collection=$part"
expect_ok "list the parts"
[ "$(field '.records | length')" = 8 ] || fail "the Space does not list 8 parts"
ok "the Space lists all 8 parts"

# --- Blobs ---

while IFS=$'\t' read -r file cid type; do
  request "$alice" com.atproto.space.getBlob -G -D "$tmp/headers" \
    --data-urlencode "space=$space" --data-urlencode "repo=$did" --data-urlencode "cid=$cid"
  expect_ok "fetch the blob of $file through the Space"
  cmp "$file" "$tmp/body" >&2 || fail "the blob of $file came back changed"
  # The PDS adds a charset to the type of a blob that is text.
  tr -d '\r' < "$tmp/headers" | grep -iE "^content-type: $type(; charset=utf-8)?$" > /dev/null ||
    fail "the blob of $file did not come back as $type"
  ok "a blob comes back through the Space byte for byte: $type, $(wc -c < "$file" | tr -d ' ') bytes"
done < <(jq -r '.[] | [.file, .blob.ref["$link"], .blob.mimeType] | @tsv' "$tmp/blobs")
image_cid=$(jq -r '.[0].blob.ref["$link"]' "$tmp/blobs")

# --- What the PDS checks, and what it does not ---

create $part 3n56a6zzzz22b examples/$part/01-message.json
expect_ok "write a part with links to records that do not exist"
post "$alice" com.atproto.space.deleteRecord "$(jq -nc --arg s "$space" --arg r "$did" --arg c $part \
  '{space: $s, repo: $r, collection: $c, rkey: "3n56a6zzzz22b"}')"
expect_ok "delete a part"
get "$alice" com.atproto.space.getRecord "space=$space" "repo=$did" "collection=$part" "rkey=3n56a6zzzz22b"
expect_error 400 RecordNotFound "read a deleted part"
ok "the PDS accepts links to records that do not exist, and deletes a record when asked"

create $part 3n56a6zzzz22b examples/$part/02-message-image.json
expect_error 400 BlobNotFound "write a part with a blob that was never uploaded"
ok "the PDS refuses a part whose blob was never uploaded"

post "$alice" com.atproto.space.createRecord "$(jq -c --arg s "$space" --arg r "$did" \
  '{space: $s, repo: $r, collection: .["$type"], validate: true, record: .}' examples/org.samsin.alpha.model/brain.json)"
expect_error 400 InvalidRequest "ask the PDS to validate a samsin record"
grep -q 'Unknown lexicon type' "$tmp/body" || fail "the PDS refused to validate for another reason"
ok "the PDS cannot validate samsin records: validationStatus is 'unknown', and asking for validation fails"

# --- Privacy ---

# refused TOKEN STATUS ERROR WHO: everything in the Space is refused to the holder of the token
refused() {
  local in_space=("space=$space" "repo=$did")
  get "$1" com.atproto.space.getRecord "${in_space[@]}" collection=org.samsin.alpha.assistant rkey=self
  expect_error "$2" "$3" "$4 reads a record"
  get "$1" com.atproto.space.getBlob "${in_space[@]}" "cid=$image_cid"
  expect_error "$2" "$3" "$4 fetches the image"
  local nsid
  for nsid in listRecords listBlobs listRepoOps getLatestCommit getRepo; do
    get "$1" "com.atproto.space.$nsid" "${in_space[@]}"
    expect_error "$2" "$3" "$4 calls $nsid"
  done
}
refused "" 401 AuthMissing "someone without credentials"
ok "without credentials, no record or blob in the Space can be read"
refused "$bob" 400 RepoNotFound "another account"
ok "another account cannot read the Space with its own session"

# The other way in is a Space credential, which the owner's PDS issues to those the policy lets read.
# The key is the public half of a P-256 key, taken from the did:key specification's examples.
credential() {
  get "$1" com.atproto.space.getDelegationToken "space=$space"
  expect_ok "get a delegation token"
  post "" com.atproto.space.authorizeSpaceSync "$(jq -c --arg s "$space" '{
    space: $s,
    credentialKey: "did:key:zDnaeTiq1PdzvZXUaMdezchcMJQpBdH2VN4pgrrEhMCCmwSbb",
    delegationToken: .token
  }' "$tmp/body")"
}
credential "$alice"
expect_ok "give the owner a credential for the Space"
credential "$bob"
expect_error 400 SpaceNotFound "another account asks for a credential for the Space"
ok "another account is refused a credential for the Space, which the owner is given"

get "" com.atproto.sync.getBlob "did=$did" "cid=$image_cid"
expect_error 400 BlobNotFound "fetch the image publicly"
get "" com.atproto.sync.listBlobs "did=$did"
expect_ok "list the account's public blobs"
[ "$(field '.cids | length')" = 0 ] || fail "the account's public blobs are not empty"
ok "the image is not among the account's public blobs"

# A public record is written last, so that when it shows up in the public repository and on the event
# stream, everything written before it would have shown up too.
marker="public-marker-$run"
post "$alice" com.atproto.repo.createRecord "$(jq -nc --arg r "$did" --arg m "$marker" \
  '{repo: $r, collection: "org.example.smoke", record: {"$type": "org.example.smoke", text: $m}}')"
expect_ok "write a public record"

get "" com.atproto.repo.describeRepo "repo=$did"
expect_ok "describe the public repository"
[ "$(field '.collections | join(" ")')" = org.example.smoke ] || fail "the public repository holds more than the public record"
for collection in $(ls examples); do
  get "" com.atproto.repo.listRecords "repo=$did" "collection=$collection"
  expect_ok "list public records in $collection"
  [ "$(field '.records | length')" = 0 ] || fail "$collection has public records"
done

# leaks FILE WHAT: looks for traces of the Space in public data
image_hash=$(shasum -a 256 "$image" | cut -d ' ' -f 1)
leaks() {
  local trace
  for trace in org.samsin "$space_key" "Grandad" "Found these in the shed" clockwork; do
    if grep -aqF "$trace" "$1"; then fail "$2 has a trace of the Space: $trace"; fi
  done
  # Not grep -q: it stops reading at a match, which makes the pipeline fail as if there were none.
  if xxd -p "$1" | tr -d '\n' | grep -F "$image_hash" > /dev/null; then fail "$2 has the image's hash"; fi
}

get "" com.atproto.sync.getRepo "did=$did"
expect_ok "export the public repository"
cp "$tmp/body" "$tmp/repo.car"
grep -aqF "$marker" "$tmp/repo.car" || fail "the public repository's export does not have the public record"
leaks "$tmp/repo.car" "the public repository"
ok "nothing from the Space is in the account's public repository"

# From cursor 0, the stream sends every event since the network started, then waits for more. curl
# asks for a WebSocket by hand, and the time limit ends it. The key is any 16 bytes in base64.
: > "$tmp/events"
curl -sS --http1.1 -N --max-time 3 -o "$tmp/events" \
  -H 'connection: Upgrade' -H 'upgrade: websocket' \
  -H 'sec-websocket-version: 13' -H 'sec-websocket-key: c2Ftc2luLXNtb2tlLWNoaw==' \
  "$PDS_URL/xrpc/com.atproto.sync.subscribeRepos?cursor=0" 2> /dev/null || [ $? = 28 ] || fail "read the event stream"
grep -aqF "$marker" "$tmp/events" || fail "the event stream does not have the public record"
leaks "$tmp/events" "the event stream"
ok "nothing from the Space is on the public event stream"

echo "All $checks checks passed."
