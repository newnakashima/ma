# Designing Entry Point Declarations and Shared Logic

How capabilities are defined depends on the language and project. This document describes the properties to preserve regardless of form, and the decisions you need to make. See `examples/typescript/src/reusables/capability-entry/index.ts` for a TypeScript example.

## Contents

- Properties to Preserve
- Ways to Express Declarations
- Order of Shared Processing
- Permissions and Actors
- Errors
- Passing External Environments
- Rollout Order

## Properties to Preserve

1. **Declarations are readable next to the procedure.** Putting declarations elsewhere increases the number of files needed to understand a feature.
2. **Declarations can be inspected without running the procedure.** Adapters and matrix generators enumerate declarations; importing them must not connect to databases or trigger side effects.
3. **Shared entry point logic cannot be bypassed.** Do not expose a way for external callers to run the procedure without going through validation.
4. **Mismatches between declarations and implementation are detectable.** Undeclared errors or return values not matching the declared output should be caught by type checking, runtime validation, or tests.
5. **Unaware of caller types.** Do not bring HTTP status codes or CLI exit codes into declarations or procedures.

## Ways to Express Declarations

| Form | Best Suited For | Caveats |
|---|---|---|
| Pass declaration and procedure to a function | Languages with strong type inference | Ensure the procedure body is not exported separately |
| Classes and interfaces | Projects where a framework handles dependency injection | Sharing behavior via inheritance forces readers to inspect parent classes |
| Decorators or annotations | Projects using frameworks built around them | Verify that validation still runs on direct calls |
| External schema definition files | Projects sharing I/O across multiple languages | Declarations and procedures are separated, so validate their correspondence |

If an existing framework already provides an equivalent mechanism, use it. Build a new mechanism only when the existing one cannot preserve the properties above.

## Order of Shared Processing

Check permissions and validate input before running the procedure. Check permissions first so unauthorized callers do not receive detailed input validation feedback.

## Permissions and Actors

- Make permission declarations mandatory. Capabilities callable by anyone should declare an explicit public value. Allowing omission makes it impossible to tell an oversight from an intentional public endpoint.
- Include the actor's identifier, type, and permissions. Exclude adapter-specific details such as authentication mechanism.
- Even for userless triggers such as scheduled jobs, pass a dedicated actor with only the required permissions instead of creating a bypass path.
- For asynchronous work triggered by a user action, decide whether it runs as the original user or as a system actor. When running as the original user, verify their permissions at execution time.

Declared permissions answer "May this actor invoke this operation?". Check "May this actor access this specific data?" inside the procedure. Including the actor in query predicates helps prevent missing checks:

```sql
SELECT id, total FROM orders WHERE id = $1 AND user_id = $2
```

Standardize across the project whether accessing another user's data returns "not found" or "forbidden". Return "not found" when you do not want to reveal whether the record exists.

## Errors

Divide errors into three categories:

| Category | Examples | Handling |
|---|---|---|
| Capability errors | Out of stock | Declare at the entry point and return as a result |
| Common errors | Forbidden, invalid input | Returned by shared entry point logic; do not declare per capability |
| Unexpected errors | DB disconnect, implementation bugs | Log and hide internal details from the caller |

Treat any undeclared error raised from a procedure as an unexpected error. Returning it like a declared error hides missing declarations.

Inside a procedure, errors may be represented as exceptions or return values. Either way, verify in tests that writes are rolled back when a failure occurs partway through.

## Passing External Environments

Pass DB connections and external service clients into the procedure from the outside. This is required both to point tests at test environments and to record accesses for verification against `reads` / `writes`.

Standardize naming in `reads` and `writes` across the project. Use table names as-is, and choose names that make the resource type clear for non-table targets. Using multiple names for the same target causes lookups in the matrix to miss dependencies.

## Rollout Order

1. Wire one capability and one adapter end-to-end from declaration to invocation.
2. Add a second capability with a different profile—ideally combining a mutating capability and a read-only one—to confirm the declaration shape fits.
3. Once the shape settles, roll it out to the remaining capabilities.

Do not design for every conceivable feature upfront. Shared entry point logic affects every capability, so add features only when needed.
