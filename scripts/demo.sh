#!/bin/sh
# Copies the shop of examples/shop.sql, in a Postgres that only exists meanwhile, and shows the same
# customers on both sides. With --report, it only writes the report.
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
go run ./cmd/mujina "$server/production" "$server/shop"

if [ "${1:-}" != --report ]; then
	for database in production shop; do
		echo "  $database"
		sql --dbname "$database" --command "SELECT id, name, email, phone, birth_date, plan FROM customers ORDER BY id DESC LIMIT 4"
	done
	sql --command "SELECT datname AS database, pg_size_pretty(pg_database_size(datname)) AS size FROM pg_database WHERE datname IN ('production', 'shop')"
fi
