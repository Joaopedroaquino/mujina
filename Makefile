# Everything that a change needs before it is ready. "make check" is what runs on every pull request.

.PHONY: check test quick lint fmt build demo images

check: lint test

# All the tests, with a Postgres in Docker. It takes some seconds.
test:
	scripts/test.sh -race ./...

# The tests that need nothing but Go.
quick:
	go test ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

build:
	go build -o mujina ./cmd/mujina

# Copies a made up shop, and shows the same customers on both sides.
demo:
	scripts/demo.sh

# Draws docs/assets again, with a real report of the demo.
images:
	CLICOLOR_FORCE=1 scripts/demo.sh --report | go run ./tools/brand
