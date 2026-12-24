# Check the Lexicons in lexicons/ for syntax, best practices, and style.
.PHONY: lint-lexicons
lint-lexicons:
	goat lex lint --lint-level info

.PHONY: test
test:
	go test -coverprofile cover.out -shuffle on ./...

# The local test network, in Docker. Docker Desktop's command is not always on the PATH.
TESTNET_COMPOSE = PATH="$$PATH:$$HOME/.docker/bin" docker compose --env-file testnet/addresses.env -f testnet/compose.yaml

# Start the test network, and return when it takes requests.
.PHONY: testnet-up
testnet-up:
	$(TESTNET_COMPOSE) up --build --detach --wait

# Stop the test network. All its data goes with it.
.PHONY: testnet-down
testnet-down:
	$(TESTNET_COMPOSE) down --volumes

# Check that the running test network does what samsin needs.
.PHONY: testnet-smoke
testnet-smoke:
	./testnet/smoke.sh

# Check the prototype against the running test network. The tests need nothing else, and make new accounts on each run.
.PHONY: test-testnet
test-testnet: lint-lexicons
	go test -count 1 -shuffle on -tags testnet ./...

# Write a conversation with everything in it into a new account on the running test network, and say how to read it.
.PHONY: testnet-example
testnet-example:
	./testnet/example.sh

# Check the prototype with real models, against the running test network. It needs the keys in .env, takes
# about eight minutes, and a few more if the servers at Modal have to start, and costs about half a dollar at the
# providers and one to two dollars at Modal.
.PHONY: test-live
test-live:
	set -a && . ./.env && set +a && go test -count 1 -shuffle on -timeout 60m -tags testnet,live -run Live $(TEST_LIVE_FLAGS) ./cmd/samsin
