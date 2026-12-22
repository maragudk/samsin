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
