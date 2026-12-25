#!/bin/sh
# Runs "go test" with a Postgres that only exists meanwhile, in Docker.
#
#   scripts/test.sh ./...
#   POSTGRES=18-alpine scripts/test.sh ./internal/postgres -run TestTown
#
# To use a Postgres of your own, put its address in MUJINA_TEST_POSTGRES. The tests make and delete
# databases there, and all of their names start with mujina_test_.
set -eu

if [ -n "${MUJINA_TEST_POSTGRES:-}" ]; then
	exec go test "$@"
fi

container=$(docker run --detach --rm --env POSTGRES_PASSWORD=test --publish 127.0.0.1::5432 \
	"postgres:${POSTGRES:-16}" -c fsync=off -c max_connections=200)
trap 'docker rm --force --volumes "$container" >/dev/null' EXIT
trap 'exit 130' INT TERM

port=$(docker port "$container" 5432/tcp | head -n 1 | sed 's/.*://')
until docker exec "$container" pg_isready --quiet --host 127.0.0.1; do sleep 0.2; done

MUJINA_TEST_POSTGRES="postgres://postgres:test@127.0.0.1:$port/postgres" go test "$@"
