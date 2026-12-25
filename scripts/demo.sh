#!/bin/sh
# Copies the shop of examples/shop.sql, in a Postgres that only exists meanwhile, and shows the same
# customers on both sides. With --save, it writes what the commands said in a folder, for the images.
set -eu
cd "$(dirname "$0")/.."

container=$(docker run --detach --rm --env POSTGRES_PASSWORD=demo --publish 127.0.0.1::5432 "postgres:${POSTGRES:-16}" -c fsync=off)
trap 'docker rm --force --volumes "$container" >/dev/null' EXIT
trap 'exit 130' INT TERM
until docker exec "$container" pg_isready --quiet --host 127.0.0.1; do sleep 0.2; done

sql() { docker exec --interactive "$container" psql --no-psqlrc --quiet --username postgres "$@"; }
sql --command 'CREATE DATABASE production'
sql --dbname production <examples/shop.sql >/dev/null

server="postgres://postgres:demo@127.0.0.1:$(docker port "$container" 5432/tcp | head -n 1 | sed 's/.*://')"

if [ "${1:-}" = --save ]; then
	sql --dbname production --command 'TABLE last_customers' >"$2/before"
	CLICOLOR_FORCE=1 go run ./cmd/mujina "$server/production" "$server/shop" >"$2/report"
	sql --dbname shop --command 'TABLE last_customers' >"$2/after"
	exit
fi

go run ./cmd/mujina "$server/production" "$server/shop"
for database in production shop; do
	echo "  $database"
	sql --dbname "$database" --command 'TABLE last_customers'
done
sql --command "SELECT datname AS database, pg_size_pretty(pg_database_size(datname)) AS size FROM pg_database WHERE datname IN ('production', 'shop')"
