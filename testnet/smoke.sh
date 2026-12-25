#!/bin/bash
# Checks that the running test network does what samsin needs.
#
# It needs only Docker, and what macOS ships (curl and jq among them). It makes two new accounts on
# each run, so it can run any number of times against one network. It stops at the first check that
# fails.
set -Eeuo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:$HOME/.docker/bin"

# shellcheck source=addresses.env
source testnet/addresses.env

readonly part=org.samsin.alpha.conversation.part
readonly space_key=3n56a2av7k22b # The key of the made-up Space in the addresses under examples/.

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'echo "FAIL  line $LINENO: $BASH_COMMAND" >&2' ERR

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

compose() { docker compose --env-file testnet/addresses.env -f testnet/compose.yaml "$@"; }

# curl, without the user's own configuration or proxy, neither of which has any business here.
local_curl() { curl -q --noproxy '*' -s "$@"; }

# Calls the PDS as the holder of a token, or without credentials if the token is empty. Sets $status
# and leaves the body in $tmp/body.
status=
request() {
  local token=$1 nsid=$2
  shift 2
  if [ -n "$token" ]; then set -- -H "authorization: Bearer $token" "$@"; fi
  : > "$tmp/body"
  status=$(local_curl -S --max-time 20 -o "$tmp/body" -w '%{http_code}' "$@" "$PDS_URL/xrpc/$nsid") ||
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

# field FILTER: prints a field of the last response, and fails if it is missing
field() { jq -er "$1" "$tmp/body"; }

expect_ok() { [ "$status" = 200 ] || fail_response "$1"; }

# expect FILTER WHAT: the last response succeeded, and the filter is true of it
expect() {
  expect_ok "$2"
  jq -e "$1" "$tmp/body" > /dev/null || fail_response "$2"
}

# expect_error STATUS ERROR WHAT
expect_error() {
  [ "$status" = "$1" ] || fail_response "$3: wanted $1 $2"
  jq -e --arg e "$2" '.error == $e' "$tmp/body" > /dev/null || fail_response "$3: wanted $1 $2"
}

# --- The environment ---

container=$(compose ps --all --quiet testnet)
[ -n "$container" ] || fail "the network is not running. Start it with: make testnet-up"
docker inspect "$container" | jq '.[0]' > "$tmp/container"
inspect() { jq -e --arg plc "$PLC_PORT" --arg pds "$PDS_PORT" "$1" "$tmp/container" > /dev/null; }

inspect '.State.Health.Status == "healthy"' || fail "the network is not healthy"
inspect '.NetworkSettings.Ports == ([$plc, $pds] | map({key: "\(.)/tcp", value: [{HostIp: "127.0.0.1", HostPort: .}]}) | from_entries)' ||
  fail "the published ports are not $PLC_PORT and $PDS_PORT, on 127.0.0.1 only"
ok "the network is healthy, and published on 127.0.0.1 only"

inspect '.Mounts == [] and .HostConfig.ReadonlyRootfs and (.HostConfig.Tmpfs | keys) == ["/tmp"]' ||
  fail "the container can store something outside memory"
ok "everything is stored in memory, so it is gone when the network stops"

# The first lookup shows that the second fails because of the name.
lookup=$(compose exec -T testnet node -e '
  const { lookup } = require("dns")
  lookup("localhost", (err) => {
    if (err) throw err
    lookup("example.com", (err) => console.log(err ? "no answer" : "resolved"))
  })')
[ "$lookup" = "no answer" ] || fail "a public name resolves inside the container"
ok "no public name resolves inside the container"

# --- Accounts ---

run=$(xxd -p -l 5 /dev/urandom)

# log_in HANDLE: creates the account and opens a session, and leaves the session in $tmp/body
log_in() {
  post "" com.atproto.server.createAccount \
    "$(jq -nc --arg h "$1" '{handle: $h, email: ($h + "@example.com"), password: "hunter2"}')"
  expect_ok "create the account $1"
  post "" com.atproto.server.createSession "$(jq -nc --arg h "$1" '{identifier: $h, password: "hunter2"}')"
  expect ".handle == \"$1\"" "open a session as $1"
}
log_in "bob-$run.test"
bob=$(field .accessJwt)
log_in "alice-$run.test"
alice=$(field .accessJwt)
did=$(field .did)
ok "an account can be created, and a session opened with its password"

local_curl -Sf --max-time 20 -o "$tmp/did.json" "$PLC_URL/$did" || fail "the local PLC does not know $did"
jq -e --arg did "$did" --arg pds "$PDS_URL" \
  '.id == $did and any(.service[]; .id == "#atproto_pds" and .serviceEndpoint == $pds)' "$tmp/did.json" > /dev/null ||
  fail "the local PLC does not say that $did is at $PDS_URL"
ok "the account's identity is in the local PLC, and points at the PDS"

# A public record is written before anything private, and another one after. When both show up in
# public data, everything written between them would have shown up too.

# write_public TEXT
write_public() {
  post "$alice" com.atproto.repo.createRecord "$(jq -nc --arg r "$did" --arg t "$1" \
    '{repo: $r, collection: "org.example.smoke", record: {"$type": "org.example.smoke", text: $t}}')"
  expect_ok "write a public record"
}
write_public "before-$run"

# --- A Space ---

space=at:space/$did/org.samsin.alpha.space.assistant/$space_key
post "$alice" com.atproto.space.createSpace "$(jq -nc --arg k "$space_key" '{
  spaceType: "org.samsin.alpha.space.assistant",
  skey: $k,
  policy: {"$type": "com.atproto.personalspace.policy"}
}')"
expect ".space == \"$space\"" "create a Space"
ok "a personal Space can be created: $space"

# --- Records ---
#
# The Space and its records get the keys that the addresses in examples/ use, so the examples' links
# come true once the made-up account in them is replaced. A part's own content hash changes with
# that, so the hash in each strong link is replaced with the one the PDS gave the linked record.
# The examples' blobs do not exist either: each is replaced with one uploaded here.

echo '{}' > "$tmp/cids" # Content hash by record address.

# upload FILE MIME-TYPE [SENT-AS]: leaves the blob object, with the MIME type, in $tmp/blob
upload() {
  request "$alice" com.atproto.repo.uploadBlob -H "content-type: ${3:-$2}" --data-binary "@$1"
  expect ".blob.mimeType == \"$2\"" "upload $1"
  jq .blob "$tmp/body" > "$tmp/blob"
}

# create COLLECTION KEY RECORD-FILE
create() {
  jq -c --arg space "$space" --arg repo "$did" --arg collection "$1" --arg rkey "$2" \
    '{space: $space, repo: $repo, collection: $collection, rkey: $rkey, record: .}' "$3" > "$tmp/input"
  post "$alice" com.atproto.space.createRecord "@$tmp/input"
}

# read_record COLLECTION KEY
read_record() {
  get "$alice" com.atproto.space.getRecord "space=$space" "repo=$did" "collection=$1" "rkey=$2"
}

# round_trip EXAMPLE KEY [BLOB-FILE MIME-TYPE [SENT-AS]]: writes an example, and its blob, and reads both back.
# MIME-TYPE is the one that the PDS gives the blob, and SENT-AS the one it is uploaded as, if that is another. The record
# says that the blob is what it was sent as.
round_trip() {
  local collection=${1%/*} uri cid example_did=did:plc:k3m7q2xw5vjd4nrf6tyhb2lc
  uri=$space/$did/$collection/$2
  echo null > "$tmp/blob"
  if [ $# -gt 2 ]; then upload "${@:3}"; fi
  sed "s/$example_did/$did/g" "examples/$1" | jq -S --slurpfile cids "$tmp/cids" --slurpfile blob "$tmp/blob" --arg type "${5:-${4:-}}" '
    walk(
      if type == "object" and has("uri") and has("cid")
      then .cid = ($cids[0][.uri] // error("link to an unwritten record: \(.uri)"))
      elif type == "object" and .["$type"] == "blob"
      then $blob[0] // error("the example has a blob, and none was given")
      elif type == "object" and .["$type"] == "org.samsin.alpha.defs#blob"
      then .mimeType = $type
      else . end
    )' > "$tmp/record"

  create "$collection" "$2" "$tmp/record"
  expect ".uri == \"$uri\" and .validationStatus == \"unknown\"" "write $1"
  cid=$(field .cid)
  jq --arg u "$uri" --arg c "$cid" '.[$u] = $c' "$tmp/cids" > "$tmp/cids.new"
  mv "$tmp/cids.new" "$tmp/cids"

  read_record "$collection" "$2"
  expect ".cid == \"$cid\"" "read $1"
  jq -S .value "$tmp/body" > "$tmp/value"
  cmp "$tmp/record" "$tmp/value" >&2 || fail_response "$1 came back changed"
  ok "written and read back unchanged: $1"

  if [ $# -gt 2 ]; then
    cid=$(jq -er '.ref["$link"]' "$tmp/blob")
    request "$alice" com.atproto.space.getBlob -G -D "$tmp/headers" \
      --data-urlencode "space=$space" --data-urlencode "repo=$did" --data-urlencode "cid=$cid"
    expect_ok "fetch the blob of $1 through the Space"
    cmp "$3" "$tmp/body" >&2 || fail "the blob of $1 came back changed"
    # The PDS adds a charset to the type of a blob that is text.
    tr -d '\r' < "$tmp/headers" | grep -i '^content-type: ' > "$tmp/type"
    grep -qixF -e "content-type: $4" -e "content-type: $4; charset=utf-8" "$tmp/type" ||
      fail "the blob of $1 came back with another type: $(cat "$tmp/type")"
    echo "$cid" >> "$tmp/blob_cids"
    shasum -a 256 "$3" | cut -d ' ' -f 1 >> "$tmp/blob_hashes"
    ok "its blob came back through the Space byte for byte: $4, $(wc -c < "$3" | tr -d ' ') bytes"
  fi
}

# JSON, and bytes that mean nothing, like the content the examples stand for. The bytes do not start
# at random, because the PDS goes by the first few to recognize a file's type. It takes this list for a film.
jq -nc '{varieties: [range(2000) | "Grandad'"'"'s runner beans, packet \(.)"]}' > "$tmp/arguments.json"
jq -nc '{type: "object", properties: ([range(400) | {key: "bed_\(.)", value: {type: "string", description: "What grows in bed \(.)."}}] | from_entries)}' > "$tmp/schema.json"
{ printf opaque; head -c 3166 /dev/urandom; } > "$tmp/opaque"
{ printf opaque; head -c 2898 /dev/urandom; } > "$tmp/opaque2"
{ printf 'The free seeds came today, with this list. '; printf 'Radish. %.0s' {1..3000}; } > "$tmp/list.txt"

round_trip org.samsin.alpha.assistant/assistant.json self
round_trip org.samsin.alpha.persona/persona.json self
round_trip org.samsin.alpha.model/brain.json 3n56a424bc22b
round_trip org.samsin.alpha.model/local-model.json 3n56a46uu422b
round_trip org.samsin.alpha.tools/allotment.json 3n56a4dngw22b
round_trip org.samsin.alpha.tools/blob-schema.json 3n56a4ifzq22b "$tmp/schema.json" application/json
round_trip org.samsin.alpha.conversation.meta/titled.json 3n56a5tdd222b
round_trip org.samsin.alpha.conversation.meta/untitled.json 3n56a5tdd222c
round_trip $part/01-message.json 3n56a64uio22b
round_trip $part/02-message-image.json 3n56a6aokw22b site/og.png image/png
round_trip $part/03-thought.json 3n56a6bt6s22b
round_trip $part/04-tool-call.json 3n56a6dk4m22b
round_trip $part/05-tool-call-blob.json 3n56a6dn6b22b "$tmp/arguments.json" application/json
round_trip $part/06-tool-result-failed.json 3n56a6ein622b
round_trip $part/07-tool-result.json 3n56a6fh5q22b
round_trip $part/08-message.json 3n56a6k7qk22b "$tmp/opaque" application/octet-stream
round_trip $part/09-message-long.json 3n56a7mc3s22b "$tmp/list.txt" video/quicktime text/plain
round_trip $part/10-message.json 3n56a7mkw222b "$tmp/opaque2" application/octet-stream

get "$alice" com.atproto.space.listRecords "space=$space" "repo=$did"
expect_ok "list the records in the Space"
jq -e --slurpfile cids "$tmp/cids" --arg repo "$space/$did" \
  '[.records[] | {key: "\($repo)/\(.collection)/\(.rkey)", value: .cid}] | length == 18 and from_entries == $cids[0]' \
  "$tmp/body" > /dev/null || fail_response "the Space does not list the 18 records written"
ok "the Space lists all 18 records"

# A model has no links, and neither has a tool set whose schemas are all text, so their content
# hashes are the same in every account.
jq -e --slurpfile cids "$tmp/cids" --arg brain "$space/$did/org.samsin.alpha.model/3n56a424bc22b" \
  '.model.cid == $cids[0][$brain]' examples/$part/01-message.json > /dev/null ||
  fail "the PDS computes another content hash for a model than the one in the examples"
jq -e --slurpfile cids "$tmp/cids" --arg tools "$space/$did/org.samsin.alpha.tools/3n56a4dngw22b" \
  '.tools.cid == $cids[0][$tools]' examples/$part/04-tool-call.json > /dev/null ||
  fail "the PDS computes another content hash for a tool set than the one in the examples"
ok "the PDS computes the content hashes that the examples have"

# --- What the PDS checks, and what it does not ---

create $part 3n56a6zzzz22b examples/$part/01-message.json
expect_ok "write a part with links to records that do not exist"
read_record $part 3n56a6zzzz22b
expect_ok "read a part with links to records that do not exist"
post "$alice" com.atproto.space.deleteRecord "$(jq -nc --arg s "$space" --arg r "$did" --arg c $part \
  '{space: $s, repo: $r, collection: $c, rkey: "3n56a6zzzz22b"}')"
expect_ok "delete a part"
read_record $part 3n56a6zzzz22b
expect_error 400 RecordNotFound "read a deleted part"
ok "the PDS accepts links to records that do not exist, and deletes a record when asked"

create $part 3n56a6zzzz22b examples/$part/02-message-image.json
expect_error 400 BlobNotFound "write a part with a blob that was never uploaded"
ok "the PDS refuses a part whose blob was never uploaded"

post "$alice" com.atproto.space.createRecord "$(jq -c --arg s "$space" --arg r "$did" \
  '{space: $s, repo: $r, collection: .["$type"], validate: true, record: .}' examples/org.samsin.alpha.model/brain.json)"
expect_error 400 InvalidRequest "ask the PDS to validate a samsin record"
grep -q 'Unknown lexicon type' "$tmp/body" || fail_response "the PDS refused to validate for another reason"
ok "the PDS cannot validate samsin records: validationStatus is 'unknown', and asking for validation fails"

# --- Privacy ---

# read_space TOKEN CHECK...: runs a check on the response to each way of reading the Space's data
read_space() {
  local token=$1 nsid cid
  shift
  for nsid in listRecords listBlobs listRepoOps getLatestCommit getRepo; do
    get "$token" "com.atproto.space.$nsid" "space=$space" "repo=$did"
    "$@" "$nsid"
  done
  get "$token" com.atproto.space.getRecord "space=$space" "repo=$did" collection=org.samsin.alpha.assistant rkey=self
  "$@" getRecord
  while read -r cid; do
    get "$token" com.atproto.space.getBlob "space=$space" "repo=$did" "cid=$cid"
    "$@" "getBlob $cid"
  done < "$tmp/blob_cids"
}
read_space "$alice" expect_ok
read_space "" expect_error 401 AuthMissing
ok "without credentials, nothing in the Space can be read, while its owner can read it all"
read_space "$bob" expect_error 400 RepoNotFound
ok "another account cannot read anything in the Space with its own session"

# The other way in is a Space credential, which the owner's PDS issues to those the policy lets read.

# ask_credential TOKEN
ask_credential() {
  get "$1" com.atproto.space.getDelegationToken "space=$space"
  expect '.token | length > 0' "get a delegation token"
  # The key is the public half of some P-256 key. Using the credential would take the other half.
  post "" com.atproto.space.authorizeSpaceSync "$(jq -c --arg s "$space" '{
    space: $s,
    credentialKey: "did:key:zDnaeTiq1PdzvZXUaMdezchcMJQpBdH2VN4pgrrEhMCCmwSbb",
    delegationToken: .token
  }' "$tmp/body")"
}
ask_credential "$alice"
expect '.credential | length > 0' "give the owner a credential for the Space"
ask_credential "$bob"
expect_error 400 SpaceNotFound "another account asks for a credential for the Space"
ok "another account is refused a credential for the Space, which the owner is given"

while read -r cid; do
  get "" com.atproto.sync.getBlob "did=$did" "cid=$cid"
  expect_error 400 BlobNotFound "fetch the blob $cid publicly"
done < "$tmp/blob_cids"
get "" com.atproto.sync.listBlobs "did=$did"
expect '.cids == []' "the account has no public blobs"
ok "no blob in the Space can be fetched publicly, or is listed as public"

write_public "after-$run"

get "" com.atproto.repo.describeRepo "repo=$did"
expect '.collections == ["org.example.smoke"]' "the public repository holds only the public records"
for dir in examples/*/; do
  collection=$(basename "$dir")
  get "" com.atproto.repo.listRecords "repo=$did" "collection=$collection"
  expect '.records == []' "there are no public records in $collection"
done

# Traces of the Space: names, its key, words from its records, and the hashes of its blobs.
printf '%s\n' org.samsin "$space_key" Grandad "Found these in the shed" clockwork get_frost_dates > "$tmp/traces"
[ "$(wc -l < "$tmp/blob_hashes")" -eq 6 ] || fail "not all six blobs were stored"

# expect_no_trace FILE WHAT: a public file has both public records, and no trace of the Space
expect_no_trace() {
  local marker found=0
  for marker in "before-$run" "after-$run"; do
    grep -aqF "$marker" "$1" || fail "$2 does not have the public record $marker"
  done
  grep -aoFf "$tmp/traces" "$1" > "$tmp/found" || found=$?
  [ $found = 1 ] || fail "$2 has a trace of the Space: $(head -1 "$tmp/found")"
  xxd -p "$1" | tr -d '\n' > "$tmp/hex"
  found=0
  grep -qFf "$tmp/blob_hashes" "$tmp/hex" || found=$?
  [ $found = 1 ] || fail "$2 has the hash of a blob in the Space"
}

get "" com.atproto.sync.getRepo "did=$did"
expect_ok "export the public repository"
expect_no_trace "$tmp/body" "the public repository"
ok "nothing from the Space is in the account's public repository"

# From cursor 0, the stream sends every event since the network started, then waits for more, so the
# time limit always ends it (exit code 28). curl asks for a WebSocket by hand, with 16 bytes as key.
code=0
local_curl --http1.1 -N --max-time 3 -D "$tmp/headers" -o "$tmp/events" \
  -H 'connection: Upgrade' -H 'upgrade: websocket' \
  -H 'sec-websocket-version: 13' -H 'sec-websocket-key: c2Ftc2luLXNtb2tlLWNoaw==' \
  "$PDS_URL/xrpc/com.atproto.sync.subscribeRepos?cursor=0" || code=$?
[ $code = 28 ] || fail "the event stream ended by itself: curl exited with $code"
grep -q '^HTTP/1.1 101 ' "$tmp/headers" || fail "the event stream did not open: $(head -1 "$tmp/headers")"
expect_no_trace "$tmp/events" "the event stream"
ok "nothing from the Space is on the public event stream"

echo "All $checks checks passed."
