# Chapter 13 practice range (local only)

A deliberately leaky copy of the chapter's accounts service. It is a practice target for **your own machine**:
it refuses to listen on anything but loopback and refuses non-loopback clients. Never point it, or the
techniques in the chapter, at a system you do not own or have written permission to test.

## 1. A local Postgres 14+ on 127.0.0.1:55432 with a database named `acl`

Any local Postgres works. With Docker:

```sh
docker run --rm -d --name acl-pg -e POSTGRES_PASSWORD=postgres -p 55432:5432 postgres:16
createdb -h 127.0.0.1 -p 55432 -U postgres acl
psql -h 127.0.0.1 -p 55432 -U postgres -d acl -f schema.sql
psql -h 127.0.0.1 -p 55432 -U postgres -d acl -f rls.sql
export DATABASE_URL=postgres://postgres:postgres@127.0.0.1:55432/acl
```

Or with a Homebrew/local server already listening on 55432:

```sh
createdb -h 127.0.0.1 -p 55432 acl
psql -h 127.0.0.1 -p 55432 -d acl -f schema.sql
psql -h 127.0.0.1 -p 55432 -d acl -f rls.sql
```

`schema.sql` creates the two roles the range needs (idempotently):

| role | password | purpose |
| --- | --- | --- |
| `meridian_app` | `app` | the limited application role (SELECT/INSERT/UPDATE, no DELETE) |
| `meridian_owner` | `owner` | table owner; the tests connect as the local superuser via `DATABASE_URL` |

The tests use `DATABASE_URL` (owner/superuser) and `APP_DATABASE_URL` (the limited app role),
falling back to `postgres://abbey@127.0.0.1:55432/acl` and
`postgres://meridian_app:app@127.0.0.1:55432/acl` respectively. **If no Postgres is reachable,
every DB-backed test skips** — `go test ./...` stays green, and the output tells you how to start the database.

## 2. Start the range

```sh
go run ./cmd/range            # http://127.0.0.1:8613, list the labs at /labs
```

## 3. Find each flaw, submit the flag at /verify?lab=<id>&flag=<flag>

## 4. Then fix it: the same three flaws, as a failing test

```sh
go test -run TestFixLab .          # goes green when the v0 routes stop leaking
go test -run TestFixLabWindow .    # goes green when the v0 profile route decides and writes atomically
```

One heads-up: with the database up, a bare `go test ./...` also runs these two and reports them failing until you fix the handlers — that failure is your to-do list, not a broken setup.

Labs: `bola`, `list`, `tenant`, `window` (a permission change in flight: `go test -run TestFixLabWindow .` is its fix half). `run.sh` reproduces every number in the chapter.
