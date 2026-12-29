# TypeScript Example

A runnable implementation of `create-order` from `SKILL.md`. Function names, syntax, and library choices are just one example; prefer your project's existing conventions.

## Reading Order

| File | What It Demonstrates |
|---|---|
| `src/capabilities/create-order/index.ts` | Entry point declaration and a top-to-bottom procedure |
| `src/capabilities/create-order/index.test.ts` | Entry-point tests verifying return values and side effects |
| `src/reusables/capability-entry/index.ts` | Permission and input validation, error conversion, and implicit audit logging |
| `src/adapters/http/index.ts` | Thin adapter handling only authentication and I/O conversion |
| `src/test-support/access-log.ts` | Verifying declared `reads` / `writes` against actual accesses |

`src/reusables/audit/` is an example of an implicitly applied reusable, and `src/reusables/tax/` is an example of a reusable called explicitly from a procedure.

## How to Run

Requires Node.js 22.18 or later. Copy this directory to another location before running:

```bash
npm install
npm run typecheck
npm test
```

Run tests for a single capability with:

```bash
node --test src/capabilities/create-order/index.test.ts
```

## What Is Not Included

- **Matrix generation**: The comment block at the top of `create-order` is a sample of generated output.
- **Bootstrap code**: Connecting to a production DB and starting an HTTP server are omitted. Pass the DB connection and authentication function to `createHttpHandler`.
- **Concurrency tests**: Because PGlite uses a single connection, contention prevention via `FOR UPDATE` is not verified here. Verify it against a PostgreSQL instance supporting multiple connections.
