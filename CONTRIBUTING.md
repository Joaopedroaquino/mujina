# Contributing to Mujina

You don't need permission. Pick something small. Finish it. Small things that are finished add up.

People and agents work here in the same way. [AGENTS.md](AGENTS.md) has the short version, with a recipe for each kind of change.

## Setup

You need Go 1.26, Docker and [golangci-lint](https://golangci-lint.run) 2.

```bash
make quick   # the tests that need nothing but Go, in a second
make check   # everything: lint, and the tests with a Postgres in Docker
make demo    # copies a made up shop, and shows both sides
```

[docs/architecture.md](docs/architecture.md) explains how the pieces fit, and [docs/brand.md](docs/brand.md) how Mujina looks and sounds.

## Tell us about a column

This is the most useful thing that you can do, and it takes one line. Run `mujina look` on a database that you know. If a column is wrong, add it to [`internal/judge/testdata/columns.txt`](internal/judge/testdata/columns.txt):

```
keep      | shipments.carrier               | text             | few: DHL, FedEx, UPS
```

Run `make quick` and see it fail. Then find out why:

- **It is a word.** Add it to the file of its language, in [`internal/judge/words`](internal/judge/words).
- **It is a kind of column that nobody thought of.** Change a question in [`internal/judge/judge.go`](internal/judge/judge.go).

A column that stayed readable and should not is a bug. A column that was hidden for nothing is a nuisance. When you cannot have both, hide.

**Never write real data**, not in a test, not in an issue. Make up the values.

## Words

Each file in [`words`](internal/judge/words) is a language, and all of them are used at once. Write in lower case, without accents. There are four parts:

| Part       | What goes in it                                                                             |
| ---------- | ------------------------------------------------------------------------------------------- |
| `[person]` | The name of a **text** column about somebody, or that somebody wrote: `name`, `notes`       |
| `[secret]` | The name of a column that is hidden **even when it is a number or a day**: `cpf`, `salary`  |
| `[label]`  | The name of a column that puts rows into groups: `status`, `country`                        |
| `[value]`  | What is written in those columns: `paid`, `pending`                                         |

A word matches a whole word of the name, and its plural. `birth*` also matches what starts with it, and `*name` what ends with it. A few words together, as in `tax id`, match in that order.

There is no French, German, Italian or Japanese yet. A new language is a good first contribution.

## Add a trap

[`internal/postgres/testdata/town.sql`](internal/postgres/testdata/town.sql) is a town where everything that can go wrong does. If a real database broke Mujina, make the trap small and add it there.

## Commits and pull requests

- Write commits in English, in the [Conventional Commits](https://www.conventionalcommits.org) style: `fix(mask): keep the scheme of an address`.
- Keep each commit small and each pull request about one thing.
- Name branches after what they do: `feat/mysql`, `fix/empty-arrays`.
- If an agent wrote it, you still answer for it. Read it before you send it.
- Issues in Portuguese are welcome.

By contributing, you agree that your work is licensed under [Apache 2.0](LICENSE).
