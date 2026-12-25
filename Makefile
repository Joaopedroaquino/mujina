# Everything that a change needs before it is ready. "make check" is what runs on every pull request.

.PHONY: check test quick lint fmt build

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
