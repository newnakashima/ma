# Matrix Generation and Access Verification

The purpose of the matrix is to identify which capabilities are affected by a change without reading the entire codebase. This document covers three mechanisms: matrix generation, generated comments, and access verification.

## Contents

- Rollout Order
- Collecting Information
- Output Format
- Inserting Generated Comments
- CI Verification
- Verifying Declared vs. Actual Accesses
- Limitations

## Rollout Order

Each stage is useful on its own, so adopt only as far as you need:

1. Collect entry point declarations to build columns for permissions, reads, and writes.
2. Analyze imports to add columns for reusables, and merge each reusable's `reads` / `writes`.
3. Verify declared accesses against actual accesses in tests.
4. Apply implicit application rules and generate comments.
5. Add event publication and subscription tracking.

Before step 3 is in place, `reads` / `writes` declarations are unverified; note this explicitly in the matrix output.

## Collecting Information

| Information | How to Collect |
|---|---|
| Name, permission, `reads` / `writes` | Load entry point declarations (assuming loading triggers no side effects) |
| Reusables called from procedures | Trace imports from procedures, transitively through reusables used by reusables |
| Implicitly applied reusables | Evaluate implicit application rules against declarations |
| Events | Locate calls to event publish functions and subscriber adapter registrations |

Use the language's parser or output from your dependency checker to analyze imports. Plain string search misses aliased imports and multiline statements.

Because imports are tracked at file granularity, placing multiple reusables in one file causes unused reusables to appear in the matrix. Keep each reusable in its own file.

Require event names to be string literals or constants. Event names constructed at runtime cannot be analyzed statically.

## Output Format

The matrix should answer three questions:

- What does this capability depend on?
- Which capabilities use this reusable?
- Which capabilities read from or write to this table or external service?

As the number of capabilities grows, reading the entire table consumes context on its own. Provide a way to query specific rows or columns and document how to use it in the project documentation. For human-readable tables with too many columns, omit pure general-purpose helpers.

Whether to commit the matrix to a file or compute it on demand depends on your workflow. If committed, sort rows and columns deterministically (for example, by name) so re-runs do not produce spurious diffs.

## Inserting Generated Comments

- Define start and end markers and rewrite only the block between them. If no markers exist, insert the block immediately before the entry point declaration.
- Make generation idempotent so repeated runs produce identical output.
- Keep output consistent with your code formatter: either run the formatter after generation or exclude generated blocks from formatting.
- If nothing applies implicitly, remove the markers as well.

## CI Verification

Regenerate committed artifacts (such as generated comments) in CI and fail if they differ from what is committed. Include the command to regenerate in the error message:

```text
Generated comments for create-order are out of date. Regenerate with the following command, review the diff, and commit:
  npm run matrix
```

The diff also acts as an impact summary. If an unexpected table or column appears, inspect the implementation.

## Verifying Declared vs. Actual Accesses

Record actual access targets during test runs and compare them against the union of declarations from the capability and the reusables it uses. Wrap the connection or client passed into the procedure; do not record accesses made by connections used for test setup or assertions.

### Databases

| Approach | What It Detects | Caveats |
|---|---|---|
| Extract table names from query execution plans | Undeclared accesses and unused declarations | Requires the DB to output machine-readable execution plans |
| Parse executed SQL queries | Undeclared accesses and unused declarations | Cannot resolve underlying tables behind views |
| Execute with a DB role granted permissions only on declared tables | Undeclared accesses | Cannot detect unused declarations |

All three inspect the final SQL at runtime, so they handle dynamically constructed queries.

See `examples/typescript/src/test-support/access-log.ts` for an example using query execution plans. When using PostgreSQL execution plans, note that:

- Views appear as their underlying tables.
- Foreign key checks and accesses performed by triggers do not appear. Add tables written by triggers to declarations manually and exclude them from automated matching.
- Tables the planner optimizes away (for example, always-false predicates) do not appear.

Updates and deletes also read the target table to locate rows to modify. Treat only that lookup read as covered by the write declaration. If the procedure reads values to make decisions, declare the table in `reads` even when it is also in `writes`; otherwise missing read declarations go undetected.

### Non-Database Targets

Wrap the client to record target destinations and operation types, or record received requests inside a fake server. Block requests to undeclared destinations in the test environment.

## Limitations

- Missing declarations on code paths not executed by tests cannot be detected.
- Column-level usage within a table is not tracked; when changing a column's meaning, inspect the capabilities identified in the matrix.
- Writes bypassing capabilities (such as admin scripts or other systems sharing the DB) do not appear in the matrix; document them separately.
