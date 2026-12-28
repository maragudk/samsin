#!/bin/bash
# Writes a conversation with everything in it into a new account on the running test network, with the
# scripted stand-in for a model, and says how to read it.
set -euo pipefail
cd "$(dirname "$0")/.."

# shellcheck source=addresses.env
source testnet/addresses.env

handle="example-$(xxd -p -l 4 /dev/urandom).test"
curl -q --noproxy '*' -sS --fail-with-body --max-time 20 -o /dev/null -H 'content-type: application/json' \
  --data-binary "{\"handle\":\"$handle\",\"email\":\"$handle@example.com\",\"password\":\"hunter2\"}" \
  "$PDS_URL/xrpc/com.atproto.server.createAccount" || {
  echo "The test network does not make an account. Start it with: make testnet-up" >&2
  exit 1
}

export SAMSIN_PDS=$PDS_URL SAMSIN_HANDLE=$handle SAMSIN_PASSWORD=hunter2
# A text that is too long for a record, and that the PDS takes for an image.
cars="BMW makes cars.$(printf ' Beep beep.%.0s' {1..2500})"
out=$(go run ./cmd/samsin -assistant Pip -person Robin << END
Hello, Pip.
$cars
time
sums
fail
long
draw
cut
/model pendulum-2b
Are you still there?
/file testdata/media/harbour.png
END
)
# The end of it as another run of the program reads it from the records, with the name of the file that was sent.
out+=$(printf '\n\nOpened again:\n\n' && go run ./cmd/samsin < /dev/null)
echo "$out"
if grep -q 'error: ' <<< "$out"; then
  echo "The conversation is not complete, since something in it failed." >&2
  exit 1
fi

cat << END

That conversation is in the account's private Space. To go on with it:

export SAMSIN_PDS=$SAMSIN_PDS SAMSIN_HANDLE=$SAMSIN_HANDLE SAMSIN_PASSWORD=$SAMSIN_PASSWORD
go run ./cmd/samsin
END
