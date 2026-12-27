# How Mujina is built

The interesting part of Mujina only calculates. It takes the description of a database and some values, and says what to do. It does not know what Postgres is. Everything that reads or writes is at the edges, and it is as dull as possible.

```
                 judge ──▶ which columns are harmless, and why
                   │
   Source ──▶ copier ──▶ pick ──▶ which rows
  (postgres)       │
                   ├──▶ mask ──▶ what each value becomes
                   ▼
                 Target
                (postgres)
```

`copier` says what a Source and a Target are, and uses them without knowing which ones they are. `cli` is the only package that puts the real ones in their places. The linter checks it, in [`.golangci.yml`](../.golangci.yml).

## What happens in a copy

1. **Look.** `Source.Schema` reads the tables, and up to 10,000 rows of each one to learn how many distinct values a column has. Wide values are not even read. `judge.All` gives a verdict to each column.
2. **Stop, if somebody has to decide.** Nothing was created yet.
   With `--only`, the rows that somebody asked for are found here too. A wrong number is an error before the old copy is deleted.
3. **Create the target.** From here on, an error deletes it.
4. **Ask `pg_dump` how the database is built**, and split the answer into steps. What leads to other servers is left out.
5. **Pick.** The last rows of each table by its key, and then their parents, until nothing is missing. With `--only`, first what points to those rows, and then the parents.
6. **Build the tables**, without keys, indexes or triggers. The checks are put aside.
7. **Copy each table.** Rows are read, hidden and written one at a time, so the memory does not grow with the size of the rows.
8. **Finish.** Keys, indexes, references, triggers, the next number of each sequence, and the checks again.

## Why it is like this

**Why hide by default.** A list of what is personal is wrong on the day after somebody adds a column. When the default is to hide, the same mistake costs a dull column.

**Why the questions are in a list.** `judge.Column` asks them in order and the first answer wins. To know why a column got its verdict, read them from the top. There are no scores and no weights, because nobody can argue with a score.

**Why a group is only as good as its list.** `status` stays readable because its few values repeat a lot. But Mujina only looked at some of the rows. So the verdict carries the values that it saw, and any other value that shows up during the copy is hidden. Short codes work in the same way.

**Why both ends of a reference get the same verdict.** If only one were hidden, it would point to nothing. The end that hides the most wins, except when a value says in which partition a row is stored. Then it has to stay, and if its name is personal, somebody has to decide.

**Why values are numbers from a secret.** The new value comes from an HMAC of the old one, with a secret that is forgotten. Without a table of what became what, there is nothing to steal, and the same value still becomes the same one everywhere. `Masker` only remembers who owns each result, so that two people do not become the same.

**Why rows are addresses.** Picking rows needs to remember which ones were chosen, not what is in them. An address is the partition and the `ctid`. They do not move while the transaction is open.

**Why `--only` goes down first, and then only up.** An order points to a customer, and belongs to them. A product is only needed. From one customer of the demo there are 3 orders and 6 products. One step down from those products there are already 5,144 customers. So nothing that was taken because it is needed brings what points to it.

**Why `--only` is not SQL.** `table.column=value` is one value that Postgres reads as the type of the column. Nothing that is typed can run, and nobody has to learn how the tables are joined.

**Why everything is text.** Postgres already knows how to write and read every type as text. Mujina copies the ones that it never heard of without understanding them, when somebody says that they are harmless. For JSON and hstore, ordinary field names stay, but names that look like personal values and the text values inside them are hidden.

**Why `pg_dump`.** It knows every kind of thing that a schema can have. Writing it again would be most of the code, and most of the bugs.

**Why the checks wait.** A hidden balance may not respect `balance < 100`. That is not a reason to have no copy. The check comes back at the end, and if old rows break it, it only holds for the new ones. The report says so.

## What is known to be hard

- **A very long chain.** A row that points to the one before it, a million times, is followed one step at a time.
- **A foreign key without an index** makes `--only` read the whole table that has it, because that is the only way to find who points to a row.
- **A reference that nobody declared** is not followed by `--only`. The table counts as one that nothing connects, and the report has its name.
- **A table without a key** has no last rows. The first ones are taken, and the seed of its dates is the whole row.
- **A type that nothing hides** and that cannot be empty stops the copy, until a rule says that it is harmless. PostGIS is an example.
- **Materialized views** are created and not filled.
- **An undeclared reference** works when both columns are hidden, or both are kept. It breaks when one side is kept because it is a key and the other has a name that says nothing. A rule fixes it.

## How it is tested

| Where                        | What                                                                                                              |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `judge/testdata/columns.txt` | Columns that people have, and what must happen to each one                                                        |
| `mask`                       | Properties: the same shape, never the same value, never two owners. Random text and JSON, with Go's fuzzing        |
| `pick`                       | 200 random databases, with circles. Nothing points to a row that was left behind                                  |
| `copier`                     | The whole copy, with a town in memory                                                                             |
| `postgres/testdata/town.sql` | A real Postgres, and a town where everything that can go wrong does. Postgres 14, 16 and 18, in the CI   |
| `cli`                        | The arguments, the words and the exit codes                                                                       |
