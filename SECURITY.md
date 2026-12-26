# Security

## Reporting a problem

Please use **Security > Report a vulnerability** on GitHub instead of opening a public issue. A column that stayed readable is not a vulnerability by itself: open an issue about it, with made up values.

## What Mujina does to stay safe

- **The source is only read.** Everything happens in one transaction that Postgres itself does not allow to write. A lock that takes more than 5 seconds makes Mujina give up, and not your users wait.
- **It never writes over somebody's database.** The copy goes to a database that did not exist, or that was empty. `--replace` only deletes a database with the mark that Mujina leaves on its own copies.
- **What nobody decided about is not copied.** A new type, or a type that nothing hides, is left out. When it cannot be left out, Mujina stops before it creates anything, and asks.
- **Values are never written anywhere but in the copy.** Not in the report, not in `--json`, not in a file. An error from Postgres may have a value of the copy in it.
- **It does not lead back to production.** Foreign servers, their passwords, subscriptions and publications are left out.
- **Nothing leaves your machine.** No account, no telemetry, no requests of its own. Docker downloads an image if you have neither `pg_dump` nor that image.

## What stays in the copy

This is on purpose, and it is why **the copy is not anonymous**. Under laws such as the GDPR and the LGPD, it is probably still personal data. Take care of it as such.

- **Ids.** Whoever can also see production can find who each row is.
- **When things happened**, how many of them, and which rows go together. Somebody with 312 orders still has 312.
- **Who you asked for, with `--only`.** You typed the number of the customer, so you know who it is. The dates, the groups and the small numbers that stay are about that person. Do not share a copy like this. Prefer an id to an e-mail: what you type stays in the history of your shell.
- **Groups**, as a status or a country, and small numbers, as a quantity.
- **A number with a name that Mujina cannot read.** It knows names in English, Portuguese, Spanish and French. A `gehalt` or a `stipendio` that is small, or that repeats a lot, looks like a quantity, and stays.
- **The shape of what was hidden.** The length, the spaces, the vowels and the amount of digits stay. In a town with one Maximiliano, that is enough.
- **The names of the fields inside JSON.** The values are hidden, and so are names with digits, spaces or an `@`. A name like `ana` used as a field stays.
- **The code of the database.** Functions, views, triggers and defaults are copied as they are. If there is a password or an address in one of them, it is in the copy too. A trigger that calls another service will call it from the copy.

The report of every copy has the columns that can still be read. Read it the first time, and every time that the schema changes.

## The secret

Mujina decides what each value becomes with a random secret, and forgets it when it ends. With `MUJINA_SECRET`, you choose it, to get the same copy again. Whoever has the secret can check a guess: "is this row Ana?". Treat it as a password.

An address that you type is in the history of your shell, and other people on the same machine may see it while Mujina runs. Put it in a variable, and use a user of Postgres that can only read.
