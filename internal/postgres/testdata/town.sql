-- A town full of traps. Everybody in it is made up.
--
-- Each table here is something that broke a copy once, or that would. When you find another one, add it
-- here, and say in a comment what the trap is.

CREATE SCHEMA billing;
CREATE EXTENSION citext;
CREATE EXTENSION hstore;

CREATE TYPE mood AS ENUM ('happy', 'sad');
CREATE DOMAIN email_address AS text CHECK (VALUE ~ '^[^@]+@[^@]+$');
CREATE DOMAIN phones AS email_address[];
CREATE FUNCTION shout(text) RETURNS text LANGUAGE sql IMMUTABLE AS $$ SELECT upper($1) $$;

-- Trap: an e-mail is the key, others point to it, and upper case does not matter.
CREATE TABLE people (
	email citext PRIMARY KEY,
	name text NOT NULL,
	loud text GENERATED ALWAYS AS (upper(name)) STORED,
	password text,
	mood mood NOT NULL DEFAULT 'happy',
	born date,
	joined timestamptz NOT NULL DEFAULT now(),
	cpf bigint UNIQUE,
	balance numeric(10, 2) NOT NULL CHECK (balance BETWEEN 0 AND 150),
	home point,
	last_ip inet,
	settings jsonb NOT NULL DEFAULT '{}',
	aliases text[],
	others phones,
	secret_id uuid DEFAULT gen_random_uuid(),
	photo bytea,
	boss citext REFERENCES people
);
CREATE UNIQUE INDEX people_loud ON people (shout(name), cpf);

-- Trap: names with capitals, spaces, quotes and accents.
CREATE TABLE "Order Items" (
	"Id" int GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	"Endereço ""de"" entrega" text,
	"select" int
);

-- Trap: a partitioned table, with partitions inside partitions, and a key with two columns.
CREATE TABLE billing.events (
	id bigserial,
	day date NOT NULL,
	kind text NOT NULL,
	who citext REFERENCES people,
	payload json,
	PRIMARY KEY (id, day, kind)
) PARTITION BY RANGE (day);
CREATE TABLE billing.events_2024 PARTITION OF billing.events FOR VALUES FROM ('2024-01-01') TO ('2025-01-01') PARTITION BY LIST (kind);
CREATE TABLE billing.events_2024_in PARTITION OF billing.events_2024 FOR VALUES IN ('login');
CREATE TABLE billing.events_2024_out PARTITION OF billing.events_2024 DEFAULT;
CREATE TABLE billing.events_2025 PARTITION OF billing.events FOR VALUES FROM ('2025-01-01') TO ('2026-01-01');

-- Trap: a reference with two columns that may be NULL, to a table with rows in many places.
CREATE TABLE billing.notes (
	id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	event_id bigint, event_day date, event_kind text,
	body text,
	FOREIGN KEY (event_id, event_day, event_kind) REFERENCES billing.events
);

-- Trap: two tables that point to each other, and one that points to itself.
CREATE TABLE teams (id serial PRIMARY KEY, captain int, status text NOT NULL, country char(2));
CREATE TABLE players (id serial PRIMARY KEY, team int REFERENCES teams, mentor int REFERENCES players, position text CHECK (position IN ('left', 'right')));
ALTER TABLE teams ADD FOREIGN KEY (captain) REFERENCES players;

-- Trap: a parent and a child table. The child is not a partition.
CREATE TABLE vehicles (id int PRIMARY KEY, plate text);
CREATE TABLE trucks (load int) INHERITS (vehicles);

-- Trap: no key, no rows, and only values that nobody can hide.
CREATE TABLE diary (wrote text, at timestamp, felt tsrange);
CREATE TABLE nothing (id int PRIMARY KEY, x text);
CREATE TABLE odd (id int PRIMARY KEY, flags bit(3), tree xml);

-- Trap: an hstore has field names, quoted text, nulls, and can be an array.
CREATE TABLE preferences (id int PRIMARY KEY, fields hstore NOT NULL, others hstore[], optional hstore, note text);
INSERT INTO preferences VALUES
    (1, hstore(ARRAY['display_name', 'mail', 'nothing', 'empty', 'literal_null', 'synthetic@example.com'],
               ARRAY[E'Dummy \n"Name" \\ path => comma,', 'synthetic@example.com', NULL, '', 'NULL', 'Dummy']),
        ARRAY[hstore('mail', 'synthetic@example.com'), NULL, ''::hstore], NULL, E'Dummy \n"Name" \\ path => comma,'),
    (2, ''::hstore, ARRAY[]::hstore[], ''::hstore, NULL);

-- Trap: characters that COPY reads as something else.
INSERT INTO people (email, name, password, born, joined, cpf, balance, home, last_ip, settings, aliases, others, photo)
SELECT 'person' || i || '@acme.com', 'Anastasia ' || chr(65 + i % 26) || E'\t\\N\n"' || i, 'secret1', date '1960-01-01' + i * 7, '2024-01-01', 10000000000 + i * 7919,
	i % 150 + 0.25, point(-23.5 - i / 100.0, -46.6), ('200.1.2.' || i % 250)::inet,
	jsonb_build_object('phone', '+55 11 9' || (10000000 + i), 'theme', 'midnight', 'ok', true, 'n', i),
	ARRAY['nickname' || i, 'a,b "c"', NULL], ARRAY['other' || i || '@acme.com']::phones, '\xdeadbeef'
FROM generate_series(1, 1000) i;
UPDATE people SET boss = upper('person' || (substr(email, 7, strpos(email, '@') - 7)::int / 2) || '@acme.com')
WHERE email <> 'person1@acme.com';

INSERT INTO "Order Items" ("Endereço ""de"" entrega", "select") SELECT 'Avenida ' || i, i FROM generate_series(1, 50) i;
INSERT INTO billing.events (day, kind, who, payload)
SELECT date '2024-01-01' + i % 700, CASE WHEN i % 3 = 0 THEN 'login' ELSE 'logout' END, 'person' || 1 + i % 1000 || '@acme.com', '{"b": 1, "a": "Anastasia"}'
FROM generate_series(1, 5000) i;
INSERT INTO billing.notes (event_id, event_day, event_kind, body)
SELECT id, CASE WHEN id % 5 > 0 THEN day END, kind, 'Anastasia called about ' || id FROM billing.events WHERE id % 10 < 8;
INSERT INTO teams (status, country) SELECT CASE WHEN i % 2 = 0 THEN 'active' ELSE 'archived' END, 'BR' FROM generate_series(1, 200) i;
INSERT INTO players (team, mentor, position) SELECT 1 + i % 200, nullif(i / 2, 0), 'left' FROM generate_series(1, 800) i;
UPDATE teams SET captain = id;
INSERT INTO vehicles SELECT i, 'PLATE' || i FROM generate_series(1, 30) i;
INSERT INTO trucks SELECT i, 'LORRY' || i, i FROM generate_series(100, 130) i;
INSERT INTO diary SELECT 'Dear diary ' || i, timestamp '2024-01-01' + i * interval '1 hour', tsrange('2024-01-01', NULL) FROM generate_series(1, 40) i;
INSERT INTO odd VALUES (1, B'101', NULL);

CREATE VIEW happy AS SELECT email, name FROM people WHERE mood = 'happy';
CREATE MATERIALIZED VIEW countries AS SELECT country, count(*) FROM teams GROUP BY 1;
CREATE FUNCTION no_poor() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'a trigger ran during the copy'; END $$;
CREATE TRIGGER no_poor BEFORE INSERT ON teams FOR EACH ROW EXECUTE FUNCTION no_poor();

-- Trap: a way to other servers, with a password in it.
CREATE EXTENSION postgres_fdw;
CREATE SERVER elsewhere FOREIGN DATA WRAPPER postgres_fdw OPTIONS (host 'production.example.com');
CREATE USER MAPPING FOR CURRENT_USER SERVER elsewhere OPTIONS (user 'app', password 'do-not-copy-me');
CREATE FOREIGN TABLE far_away (id int) SERVER elsewhere;
