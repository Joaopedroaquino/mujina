-- A small shop, to try Mujina without a database of your own. Everybody in it is made up.
-- scripts/demo.sh loads it and copies it.

SELECT setseed(0.5);

CREATE TYPE plan AS ENUM ('free', 'pro');

CREATE TABLE customers (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	name text NOT NULL,
	email text NOT NULL UNIQUE,
	phone text,
	birth_date date,
	plan plan NOT NULL,
	settings jsonb NOT NULL,
	created_at timestamptz NOT NULL
);

CREATE TABLE products (sku text PRIMARY KEY, title text NOT NULL, price numeric(10, 2) NOT NULL CHECK (price > 0));

CREATE TABLE orders (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	customer_id bigint NOT NULL REFERENCES customers,
	status text NOT NULL,
	address text NOT NULL,
	created_at timestamptz NOT NULL
);
CREATE INDEX ON orders (customer_id);

CREATE TABLE order_items (
	order_id bigint REFERENCES orders,
	sku text REFERENCES products,
	quantity int NOT NULL,
	PRIMARY KEY (order_id, sku)
);

CREATE VIEW last_customers AS SELECT id, name, email, phone, plan FROM customers ORDER BY id DESC LIMIT 4;

INSERT INTO customers (name, email, phone, birth_date, plan, settings, created_at)
SELECT first || ' ' || last, lower(first || '.' || last) || i || '@example.com',
	'+55 11 9' || lpad((random() * 99999999)::int::text, 8, '0'), date '1955-01-01' + (random() * 18000)::int,
	CASE WHEN random() < 0.2 THEN 'pro' ELSE 'free' END::plan,
	jsonb_build_object('theme', 'dark', 'newsletter', random() < 0.5, 'city', 'Recife'),
	timestamptz '2024-01-01' + i * interval '13 minutes'
FROM (
	SELECT i, (ARRAY['Ana', 'Rui', 'Marina', 'Pedro', 'Helena', 'Caio', 'Teresa', 'Otto'])[1 + (random() * 7)::int] AS first,
		(ARRAY['Souza', 'Lima', 'Prado', 'Costa', 'Nunes', 'Moura', 'Teixeira', 'Rocha'])[1 + (random() * 7)::int] AS last
	FROM generate_series(1, 40000) i
) people;

INSERT INTO products SELECT 'P' || lpad(i::text, 3, '0'), 'Lamp number ' || i, 10 + (random() * 9000)::int / 100.0 FROM generate_series(1, 300) i;

INSERT INTO orders (customer_id, status, address, created_at)
SELECT 1 + (random() * 39999)::int, (ARRAY['paid', 'shipped', 'delivered', 'canceled'])[1 + (random() * 3)::int],
	'Rua ' || (ARRAY['das Flores', 'do Sol', 'da Aurora'])[1 + (random() * 2)::int] || ', ' || (random() * 900)::int,
	timestamptz '2025-01-01' + i * interval '3 minutes'
FROM generate_series(1, 150000) i;

INSERT INTO order_items
SELECT id, 'P' || lpad((1 + (id * n * 7) % 300)::text, 3, '0'), 1 + (random() * 4)::int
FROM orders, generate_series(1, 2) n ON CONFLICT DO NOTHING;

ANALYZE;
