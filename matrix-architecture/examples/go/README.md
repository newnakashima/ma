# Go Example

A runnable implementation of `create-order` from `SKILL.md`. Function names, syntax, and library choices are just one example; prefer your project's existing conventions.

## Reading Order

| File | What It Demonstrates |
|---|---|
| `internal/capabilities/createorder/create_order.go` | Entry point declaration and a top-to-bottom procedure |
| `internal/capabilities/createorder/create_order_test.go` | Entry-point tests verifying return values, side effects, and concurrent execution |
| `internal/reusables/capability/capability.go` | Permission and input validation, error classification, and implicit audit logging |
| `internal/adapters/httpapi/httpapi.go` | Thin adapter handling only authentication and I/O conversion |
| `internal/testsupport/access_log.go` | Verifying declared `Reads` / `Writes` against actual accesses |

`internal/reusables/audit/` is an example of an implicitly applied reusable, and `internal/reusables/tax/` is an example of a reusable called explicitly from a procedure.

## How It Expresses the Design in Go

- **Input and output schemas** are the `Input` and `Output` structs next to the declaration. Constraints that types cannot express go in `Input.Valid`.
- **Errors** are return values. A `capability.Error` is a declared or common error; any other error is unexpected. Returning an error from the `pgx.BeginFunc` callback rolls back the transaction.
- **The procedure cannot be called directly** because it is stored in an unexported field. Callers must use `Execute` or `ExecuteJSON`.
- **Omitted declarations** become zero values in Go, so `capability.Define` panics when the name or permission is missing.

## How to Run

Requires Go 1.26 or later and a PostgreSQL server for testing. Copy this directory to another location, then start a server, for example with Docker:

```bash
docker run --rm -d --name matrix-example-db -e POSTGRES_PASSWORD=test -p 127.0.0.1:5432:5432 postgres:16
until docker exec matrix-example-db pg_isready -h 127.0.0.1 -U postgres; do sleep 0.5; done
export TEST_DATABASE_URL='postgres://postgres:test@127.0.0.1:5432/postgres?sslmode=disable'
go vet ./...
go test ./...
```

The `until` line waits for the server to finish initializing. When you are done, stop and remove the server with `docker stop matrix-example-db`.

Each test creates its own PostgreSQL schema and drops it at the end, so tests can run in parallel on one server. Never point `TEST_DATABASE_URL` to a production database.

Run tests for a single capability with:

```bash
go test ./internal/capabilities/createorder
```

## What Is Not Included

- **Matrix generation**: The comment block above `Capability` in `create_order.go` is a sample of generated output.
- **Dependency checks**: Nothing enforces the dependency direction rules. See `setup/dependency-rules.md`.
- **Bootstrap code**: Connecting to a production DB and starting an HTTP server are omitted. Pass the connection pool and authentication function to `httpapi.NewHandler`.
