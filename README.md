<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img alt="mujina, a badger in a kimono, with no eyes" src="docs/assets/logo-light.svg" width="420">
  </picture>
</p>

<p align="center"><b>Looks like your users. Has no face.</b></p>

<p align="center">A small, masked copy of your PostgreSQL database, for development, tests and staging.<br><a href="README.pt-BR.md">Português</a></p>

<p align="center">
  <a href="https://github.com/Joaopedroaquino/mujina/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/Joaopedroaquino/mujina/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/Joaopedroaquino/mujina/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/Joaopedroaquino/mujina?color=E8452C"></a>
  <a href="https://pkg.go.dev/github.com/Joaopedroaquino/mujina"><img alt="Go reference" src="https://pkg.go.dev/badge/github.com/Joaopedroaquino/mujina.svg"></a>
  <a href="LICENSE"><img alt="Apache 2.0" src="https://img.shields.io/badge/license-Apache_2.0-15171B"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo-dark.svg">
    <img alt="The last customers of a shop, one mujina command, and the same customers in the copy, with other names, e-mails and phones" src="docs/assets/demo-light.svg" width="826">
  </picture>
</p>

You need real data to work, and you should not have it. So people copy production to a laptop, or work with ten rows that they made up.

Mujina is one command, and there is nothing to configure:

```bash
mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/shop
```

Every name, e-mail and phone becomes another one of the same shape. The orders still belong to the same customers. The tables, the indexes and the constraints are the same. In the picture, 64 MB became 9.

**What Mujina does not recognise as harmless, it hides.** Other tools ask you to list what is personal, and the column that you forget is the one that leaks. Here, a column that you forget is a dull one.

## Try it without a database

With Docker and Go, this copies a made up shop and shows both sides:

```bash
git clone https://github.com/Joaopedroaquino/mujina && cd mujina && make demo
```

## Install

On macOS and Linux, this leaves the latest `mujina` in the current folder:

```bash
curl -L "https://github.com/Joaopedroaquino/mujina/releases/latest/download/mujina_$(uname -s)_$(uname -m).tar.gz" | tar xz mujina
```

For Windows, take it from the [releases](https://github.com/Joaopedroaquino/mujina/releases/latest). With Go:

```bash
go install github.com/Joaopedroaquino/mujina/cmd/mujina@latest
```

It also needs `pg_dump`, of the version of your server or newer. When there is none, it uses the one in Docker. The tests run on Postgres 14, 16 and 18.

## See before you copy

```bash
mujina look "$PRODUCTION_URL"
```

It says what would happen to each column, and why. It changes nothing. After a copy, the report has what is still readable, because that is what you have to check:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/report-dark.svg">
  <img alt="The report of a copy: 11,375 values hidden, and the columns that are still readable, with a reason for each" src="docs/assets/report-light.svg" width="826">
</picture>

If you do not agree with a column, say so. Write it down in `mujina.rules`, and the whole team agrees with you:

```
keep orders.notes      # only the kitchen writes here
hide products.sku      # it has the name of the supplier in it
```

## One customer, to find a bug

```bash
mujina "$PRODUCTION_URL" postgres://postgres:postgres@localhost/shop --only customers.id=42
```

The copy starts from that customer. It takes the orders that point to the customer, the items that point to those orders, and the products that they need. It stops there, so the orders of everybody else stay where they are. In the shop of the demo, with 40,000 customers, that is 16 rows.

- **It follows foreign keys.** When none connects a table to the customer, the last rows of that table come as usual, and the report says so.
- **`--rows` is still the limit of each table.** The report says where there was more.
- **You know who customer 42 is.** The name is hidden, but the dates and the statuses are of somebody that you chose. Do not share this copy.

It takes other columns too, as in `--only orders.id=7`, and more than one. When a foreign key has no index, Postgres reads that whole table to find the rows.

## How it works

1. **It reads, in one transaction that cannot write.** The copy is of a single moment. Nobody has to stop working.
2. **It decides about each column**, from the name, the type, the keys and a look at the values. The questions are in order, and the last answer is always to hide.
3. **It takes the last 1,000 rows of each table, and every row that they point to.** Nothing points to a row that was left behind.
4. **It changes each value into another one of the same shape.** The same value always becomes the same one, in every table, so what goes together stays together. E-mails end in `.zzz`, which does not exist, so a test never writes to a stranger.
5. **It builds the new database**, with the keys, the indexes and the triggers.

A 703 MB database of an airline becomes 9 MB in about 4 seconds, on a laptop.

## It cannot hurt production

- Every read happens in a read-only transaction, and it gives up on a lock after 5 seconds.
- The copy only goes to a database that does not exist, or that is empty. If you swap the two addresses by mistake, it stops.
- `--replace` only deletes a database that Mujina made.
- When something fails, there is no half of a copy. If it cannot be deleted, Mujina says so.

## What it does not do

**The copy is not anonymous.** Ids and dates of events stay, so whoever can see production can find who is who. The length of a name stays too. It is good for your laptop and for your tests. It is not good to publish. [SECURITY.md](SECURITY.md) says exactly what stays.

**It reads the names of columns in English, Portuguese, Spanish and French.** In another language, the text that it does not know is still hidden, but a salary that is a small number, or that repeats a lot, stays readable. The report shows it, and one line in `mujina.rules` hides it. [Your language](CONTRIBUTING.md#words) is one file.

It copies Postgres, and only Postgres, for now. If you want to write how each column changes, or to back up a whole database, [Greenmask](https://github.com/GreenmaskIO/greenmask) does much more.

## For scripts and agents

`--json` writes the report for a program to read, and `mujina look --json` does it without copying anything. No value from your database is ever in it. The exit code is 0 when the copy is made, 1 when it is not, 2 when the command is wrong, and 3 when the copy is made and something of the schema is not in it.

## Help

The best help is a column that Mujina got wrong. [One line in a file](internal/judge/testdata/columns.txt) is enough, and nobody else has to find it again. [CONTRIBUTING.md](CONTRIBUTING.md) says how, and [AGENTS.md](AGENTS.md) says the same to whoever writes code with an agent.

## The name

A _mujina_ is a Japanese badger. In a story that Lafcadio Hearn wrote down in 1904, it takes the shape of a person, well dressed, with everything in place but the face.

[Apache 2.0](LICENSE)
