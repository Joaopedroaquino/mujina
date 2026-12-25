# For whoever works on Mujina with an agent

Mujina makes a small copy of a Postgres database, with nobody in it. One command, no configuration. **What it does not recognise as harmless, it hides.**

It is a Go program with one dependency, pgx. Read this page, then only the package that you are going to change. Each one says what it is for in its first lines.

## Commands

```bash
make quick   # the tests that need nothing but Go. Run it all the time
make check   # lint, and every test with a Postgres in Docker. Run it before you finish
make fmt     # formats
make demo    # copies a made up shop, and shows both sides

go test ./internal/judge -run TestColumns                    # one test
POSTGRES=18-alpine scripts/test.sh ./internal/postgres       # another version of Postgres
```

## Where things are

| Package             | What it does                                             | Touches the world |
| ------------------- | -------------------------------------------------------- | ----------------- |
| `internal/schema`   | Describes a database as plain data                       | no                |
| `internal/judge`    | Decides, for each column, if it is harmless              | no                |
| `internal/mask`     | Turns a value into another one of the same shape         | no                |
| `internal/pick`     | Chooses rows, and every row that they point to           | no                |
| `internal/copier`   | Puts them together. Has the interfaces Source and Target | no                |
| `internal/postgres` | The only Source and the only Target                      | yes               |
| `internal/cli`      | Arguments, reports, exit codes                           | yes               |
| `tools/brand`       | Draws the images in `docs/assets`                        | yes               |

`golangci-lint` refuses an import that breaks this table. [docs/architecture.md](docs/architecture.md) says why it is like this.

## What must stay true

These are worth more than any feature. If a change needs to break one, stop and ask in an issue.

1. **Doubt hides.** The zero value of `mask.Action` is `Undecided`, the zero value of `schema.Family` is `Unknown`, and neither is ever copied. The last answer of `judge.Column` hides.
2. **The source is never written.** `postgres.Source` has no method that writes, and its transaction is read-only.
3. **The target is never somebody's database.** Only one that does not exist, that is empty, or that has the mark of Mujina.
4. **The same value becomes the same one, in every column.** That is what keeps references working, also the ones that nobody declared.
5. **No value from a database is shown.** Not in an error, a report, a log or a test. `schema.Facts` and `Verdict.List` have real values: they are for decisions.
6. **There is no half of a copy.** After an error, what was made is deleted, or Mujina says that it is there.

## Recipes

**A column got the wrong verdict.** Add a line to `internal/judge/testdata/columns.txt` and see `make quick` fail. If it is a word, add it to `internal/judge/words/<language>.txt`. If not, change a question in `internal/judge/judge.go`. Never make another line of `columns.txt` change its verdict without saying why.

**A new language.** Add `internal/judge/words/<code>.txt` with the parts `[person]`, `[secret]`, `[label]` and `[value]`, in lower case and without accents. Add some lines to `columns.txt`. Nothing else is needed.

**A type that Mujina does not know.** Add it to `families` in `internal/postgres/catalog.go`, with a family that `internal/mask` can hide. If none fits, add a `schema.Family`, and the linter shows every switch that has to know about it. Then add a column of that type to `internal/postgres/testdata/town.sql`.

**A new way to hide.** Add the `mask.Action`, the function and a test in `internal/mask`. It has to be a calculation: the same secret and the same value give the same result. The result has to fit where the original did.

**Something breaks with a real database.** Make the trap small, add it to `town.sql` with a comment that says what it is, see `TestTown` fail, and then fix it.

**Another database, like MySQL.** Implement `copier.Source` and `copier.Target` in a new package. If you have to change `judge`, `mask` or `pick`, something is in the wrong place. Open an issue first.

## How the code is

- Plain Go: small functions, errors with context, iterators for rows, no frameworks, no globals that change. A new dependency needs a very good reason.
- Comments say why, in short sentences. They do not repeat the code.
- A test says in its name what must be true. Prefer a table, a property or a trap over a mock.
- What people read follows [docs/brand.md](docs/brand.md): short, true, no exclamation marks. When something fails, say what happened to their data.

## When you finish

- `make check` passes, and you ran it. If you could not, say so.
- One thing per pull request, and small commits in English, as in `feat(judge): know the words of French`.
- No co-author lines and no "generated by" lines for tools. The person who sends the change answers for it.
- Never put real data in the repository, and never run Mujina against a database that you were not told to use. `mujina look` is there to look before.
