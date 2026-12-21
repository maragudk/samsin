# Check the Lexicons in lexicons/ for syntax, best practices, and style.
.PHONY: lint-lexicons
lint-lexicons:
	goat lex lint --lint-level info

.PHONY: test
test:
	go test -coverprofile cover.out -shuffle on ./...
