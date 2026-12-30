---
name: "matrix-architecture"
description: "Use when designing, implementing, modifying, migrating, or reviewing code in projects that use or are considering Matrix Architecture (vertical feature capabilities crossed by horizontal reusables). Also use in such projects when asked for advice on adding features, deciding whether to share code, splitting modules, or planning testing strategies."
---

# Matrix Architecture

Matrix Architecture is a design approach that assumes AI agents will read and write the code. Instead of dividing code by technical layer, it divides code into vertical slices by feature. The goal is to localize the context needed for one change within a single slice.

The name comes from its two axes: vertical capabilities crossed by horizontal reusables.

## When to Apply

Apply this skill only when at least one of the following holds:

- The user explicitly asks to use Matrix Architecture, or asks about adopting or migrating to it.
- `CLAUDE.md`, `AGENTS.md`, `README`, or similar project documentation states that the project uses it.
- The existing codebase is already structured into capability declarations and reusables.

Otherwise, follow the project's existing architecture. If you believe Matrix Architecture would be beneficial, limit yourself to suggesting it and do not apply it without explicit approval.

## Trade-off

While this design localizes code context, it makes coupling through data less visible in the code structure. A database change can cause inconsistencies between capabilities that never call each other. This is an inherent trade-off of the architecture; choose detection and migration mechanisms that fit your toolchain.

## Terminology

| Term | Meaning |
|---|---|
| Capability | A vertical slice that provides one feature, corresponding to a slice in Vertical Slice Architecture. |
| Procedure | The core implementation of a capability—from receiving input to returning a value, including any internal modules if split. Excludes the entry point declaration and shared entry point logic. |
| Reusable | Cross-cutting code called from multiple capabilities, such as logging, authentication/authorization, middleware, domain logic, and pure general-purpose helpers. |
| Adapter | Thin code that connects a trigger—such as a Web API, CLI, MCP server, scheduled job, webhook, or event subscriber—to a capability. |
| Actor | The user or system that invokes a capability. Written as `actor` in code. |
| Matrix | The mapping between capabilities and reusables, derived from entry point declarations and static analysis. |

## Decision Criterion

When unsure about a design decision, decide with the following question:

> When changing this capability, does this reduce the number of files and lines an agent needs to read?

If yes, adopt it; if it increases them, do not. Use this question for module splitting and abstraction. When the answer conflicts with general design conventions, prioritize the answer to this question.

Do not use this question for code sharing—use the "Duplicate or Reusable?" criteria instead. Consistency bugs take priority over reading volume.

## Writing Capabilities

### One Operation per Capability

Make one operation, as seen by its caller, into one capability. Rather than grouping into something like "order management", split into `create-order`, `cancel-order`, and `list-orders`. Operations that are never called on their own, such as reserving inventory, should not be separate capabilities; write them inside the procedure that needs them. When multiple capabilities need the same logic, evaluate it using "Duplicate or Reusable?".

If the project has no layout convention, use the following standard layout, adapting file names and extensions to the language's conventions:

```text
src/
  capabilities/
    create-order/
      index.ts        # Entry point declaration and procedure
      index.test.ts
  reusables/
    capability-entry/   # Shared entry point logic
    tax/
      index.ts
      index.test.ts
  adapters/
    http/
    cli/
    jobs/
```

### Write as a Single Procedure

Write the following steps as a single top-to-bottom procedure without splitting into technical layers:

1. Receive parameters
2. Access databases, storage, or external services
3. Execute logic
4. Perform side effects
5. Return a value

Reorder these steps as needed for the feature. Aim for a state where reading the capability's implementation is enough to understand what it does, without tracing through multiple layers or interfaces.

### Standardize Only the Entry Point

Every capability declares the following at its entry point:

- Name
- Description
- Input schema
- Output type or schema
- Possible errors
- Required permission
- Read and write targets (`reads` / `writes`)

In `reads` and `writes`, list every table, storage target, and external service accessed directly by the procedure. If access targets vary conditionally, list all possible targets. Do not list targets accessed via reusables here, because reusables declare their own.

Make it clear from the entry point declaration alone whether the capability mutates business data, including mutations through reusables, since a capability may mutate data via a reusable even when its own `writes` is empty. Choose the representation that fits your implementation.

Build adapters from these declarations. Limit an adapter's responsibilities to authentication, input conversion, invoking the capability, and output conversion. Putting business decisions in an adapter causes behavior to diverge when the capability is called from another interface.

### Keep Validation and Authorization Responsibilities Clear

| Location | Responsibility |
|---|---|
| Adapter | Authenticate the caller and pass the actor to the capability. |
| Shared entry point logic | Validate the input schema and verify the declared permission. |
| Capability procedure | Check authorization against the target data (for example, ensuring a user can read only their own orders). |

Never delegate verification of the declared permission to adapters. If an adapter forgets to check, an unauthorized actor could invoke the capability.

### Example Implementation

Below is an example in TypeScript. `defineCapability` is just one approach; whether declarations use functions, classes, or decorators should match the project's language and existing conventions. What matters is that the required items are declared at the entry point and the split of validation and authorization responsibilities is preserved.

```ts
// @matrix:begin Generated by static analysis. Do not edit manually.
// Authorization: Callable only by actors with order:create
// Audit log: Records the actor and outcome in audit_logs
// @matrix:end
export const createOrder = defineCapability({
  name: "create-order",
  description: "Reserve inventory and create an order",
  input: CreateOrderInput,
  output: CreateOrderOutput,
  errors: ["ITEM_NOT_FOUND", "OUT_OF_STOCK"],
  permission: "order:create",
  mutates: true, // Whether business data is mutated, including via reusables
  reads: ["items"],
  writes: ["items", "orders"],
  async run(input, { db, actor }) {
    return db.transaction(async (tx) => {
      const [item] = await tx.query(
        `SELECT price, stock FROM items WHERE id = $1 FOR UPDATE`,
        [input.itemId],
      );
      if (!item) throw new CapabilityError("ITEM_NOT_FOUND");
      if (item.stock < input.quantity) throw new CapabilityError("OUT_OF_STOCK");

      await tx.query(`UPDATE items SET stock = stock - $1 WHERE id = $2`, [
        input.quantity,
        input.itemId,
      ]);

      // Use a reusable because tax calculation must be consistent across all features
      const total = calculateTaxIncluded(item.price * input.quantity);

      const [order] = await tx.query(
        `INSERT INTO orders (user_id, item_id, quantity, total)
         VALUES ($1, $2, $3, $4) RETURNING id`,
        [actor.id, input.itemId, input.quantity, total],
      );
      return { orderId: order.id, total };
    });
  },
});
```

When a procedure fails partway through, ensure no prior writes persist. In this example, expected errors are thrown as exceptions to trigger a rollback, and shared entry point logic converts them into declared errors. If failures are represented as return values, explicitly roll back, since most libraries commit transactions when no exception is thrown.

### Leave Internal Structure Free

You may split a capability's internals into modules however you like. For example, creating a module that abstracts DB access is fine if it shrinks the context needed for that capability.

Do not propagate that structure to other capabilities. A split that is optimal for one capability may not be optimal for another. When using an existing capability as a reference, follow only its entry point shape and decide the internal structure based on the feature at hand.

## Duplicate or Reusable?

When you find similar code, evaluate it in this order:

1. **If changing only one copy would cause a bug**, extract a reusable. Examples include tax calculation and permission checks that must always stay consistent.
2. **If it is technical logic applied uniformly across the codebase**, it may be a reusable. Examples include logging and middleware.
3. **If it is a pure general-purpose helper with no domain meaning**, it may be a reusable. Examples include date formatting and array chunking.
4. Otherwise, keep it duplicated. Code that merely looks similar today will evolve for different reasons.

Never use occurrence count or visual similarity as grounds for sharing. Sharing coincidentally similar code causes changes for one feature to ripple into unrelated features and expands the reading scope.

## Writing Reusables

Design reusables so they can be used without reading their implementation. If callers have to read the implementation every time, the context localized inside capabilities leaks outward.

- Make the purpose, side effects, and failure modes clear from types and a short description alone.
- Always make general-purpose helpers pure functions, and keep domain logic pure whenever possible.
- Reusables that access databases, storage, or external services must declare `reads` and `writes` in the same form as capabilities.
- Reusables called from a capability procedure that write to the DB must not start their own transaction; they should accept the caller's transaction as an argument.
- Keep dependencies between reusables shallow.
- Do not add branches or flags for a specific capability. If those become necessary, move that logic back into the capability.

For reusables applied implicitly by convention, insert the applied effects as comments in each capability's source via static analysis (the `@matrix:begin` to `@matrix:end` block in the example above). Never edit generated comments by hand; modify the configuration or override callback and regenerate them.

## Dependency Direction

| Caller | Allowed to Call | Forbidden to Call |
|---|---|---|
| Adapter | Capabilities, reusables related to authentication or I/O | Other adapters |
| Capability | Reusables, databases and external services | Other capabilities, adapters |
| Reusable | Other reusables, databases and external services | Capabilities, adapters |

Calling one capability directly from another forces readers to read the other capability to understand the first. When an operation spans multiple features, create a new capability and write the required procedure inside it. Extract only the parts that must always stay consistent with existing capabilities into reusables and call them from both.

When coordinating through events, write the subscriber as an adapter that invokes another capability. Because this coupling does not appear in direct call graphs, track it in the matrix.

Enforce these rules in lint or CI. Include both the violation and how to fix it in error messages so an agent can fix violations on the spot.

## Matrix

Derive the mapping between capabilities and reusables from the code using these sources:

- **Reusables**: Static analysis of imports/calls and convention-based implicit application.
- **Reads and writes**: Combine each capability's `reads` / `writes` with the `reads` / `writes` of the reusables it uses.
- **Events**: Static analysis of event publication and subscription points.

Do not determine reads and writes via static SQL analysis, as it misses dynamically constructed queries. Instead, verify declarations in tests against actual accesses.

Represented as a table, the matrix looks like this:

| Capability | Authz | Audit Log | Tax | Reads | Writes | Events |
|---|---|---|---|---|---|---|
| create-order | ✓ | ✓ | ✓ | items | items, orders, audit_logs | |
| list-orders | ✓ | | | orders | | |
| ship-order | ✓ | ✓ | | orders | orders, audit_logs | publishes: order-shipped |
| notify-shipment | ✓ | ✓ | | orders | email-service, audit_logs | subscribes: order-shipped |

- Reading a row shows everything that capability depends on.
- Reading a reusable's column shows which capabilities are affected by changing it.
- Reading tables, external services, and events reveals coupling that does not appear in direct call relationships.

Never maintain the matrix by hand. Whether to commit it as a file or generate it on demand depends on your setup. If committed, verify in CI that it matches the code.

In projects without matrix generation tooling, gather the same information from entry point declarations and code search. When generation or dependency-checking tooling does not exist, skip the regeneration and check steps in the workflows below and note that they were skipped in your report. Do not build the tooling unless asked.

## Testing

Write capability-level tests for capabilities, and separate tests for reusables. Capability tests invoke the capability through its entry point and verify return values and side effects. Do not assert on how internal modules are called, so internal structure remains free to change.

For adapters, write tests that verify authentication, input conversion, and output conversion. Business behavior is verified in capability tests—do not repeat it in adapter tests.

In capability tests, record executed queries and external calls and compare them against the declared `reads` / `writes`, including declarations of the reusables used:

- Fail the test if any undeclared access occurs.
- If a declared target is never accessed, check whether the declaration is unnecessary or test coverage is missing.
- When access targets vary conditionally, test every path, because missing declarations on unexecuted paths cannot be detected.

In projects without access verification tooling, compare declarations against the implementation manually.

Avoid mocking external environments whenever possible. Mocks reproduce the implementer's assumptions and fail to catch SQL mistakes or constraint violations. Choose the first viable option in this order:

1. Use the real external environment (for example, connect to a real PostgreSQL server).
2. Use a working substitute (such as PGlite, official sandboxes, or emulators).
3. Use a custom fake server.
4. Use a mock, and document in the test why the three options above cannot be used.

Always connect to test environments, never production.

- Make it possible to run the tests for a single capability with one command.
- Ensure parallel test runs do not interfere with each other's data.
- Inject faults that are hard to trigger in real environments (such as timeouts or disconnects) at the communication boundary.

## Workflows

Before starting work, check the project's layout conventions, entry point definition style, test commands, and how the matrix is obtained. Follow any project-specific conventions.

### Adding a Capability

1. Define the feature as a single capability and write its entry point declaration.
2. Check the matrix for existing capabilities writing to the same tables or resources, and confirm invariants that must be upheld. Express invariants with DB constraints first, and put those that cannot be expressed as constraints into reusables.
3. Find existing reusables to use via the matrix or by reading their types and descriptions.
4. Write the logic as a single top-to-bottom procedure.
5. Write and run capability-level tests.
6. Connect to the required adapters and run adapter tests.
7. Regenerate any committed artifacts (such as generated comments) and run dependency checks.

### Modifying a Capability

1. Read the target capability and its tests. Do not read other capabilities unless needed.
2. If input, output, errors, or permission declarations change, check the connected adapters.
3. If the shape or meaning of written data changes, or new write targets are added, check the matrix for other capabilities using that data and verify invariants.
4. When fixing a bug, search for duplicated code with the same defect and judge for each occurrence whether it is also a bug in that feature.
5. Apply the changes, update `reads` / `writes` if access targets changed, and run the capability-level tests.
6. Regenerate any committed artifacts (such as generated comments) and run dependency checks.

### Extracting or Modifying a Reusable

1. When extracting, confirm necessity against the "Duplicate or Reusable?" criteria.
2. When modifying, check the reusable's column in the matrix to identify affected capabilities.
3. If a change is needed only for specific capabilities, do not modify the reusable; write the logic in those capabilities instead.
4. Run the reusable's own tests and the tests of affected capabilities.
5. Regenerate any committed artifacts (such as generated comments) and run dependency checks.

### Migrating from an Existing Codebase

1. Pick one feature rather than migrating everything at once.
2. Pin the current behavior with tests called from the outside.
3. Gather logic scattered across layers into a single capability.
4. Decide for each piece of shared code whether to inline it as duplication or make it a reusable.
5. Verify tests pass and delete the unused legacy code.
6. Move on to the next feature.

### Reviewing Code

1. Read the changed capability or reusable and its tests.
2. If data shape/meaning, reusables, or events changed, check affected capabilities in the matrix.
3. Check against every item in the "Completion Checklist".
4. Do not flag differing internal structure across capabilities or duplication of coincidentally similar code by itself.

## Completion Checklist

- Reading the capability's implementation is enough to understand what it does.
- Entry point declarations, including `reads` / `writes`, match the implementation.
- Declared permissions are verified in shared entry point logic, and authorization for target data is verified inside the procedure.
- Invariants are consistent with other capabilities writing to the same data.
- No business decisions have leaked into adapters.
- Dependency direction rules are followed.
- Every piece of shared code is either logic where changing only one copy causes a bug, uniformly applied technical logic, or a pure general-purpose helper.
- Tests pass, and any use of mocks has a documented reason.
- If generation tooling exists, committed generated artifacts (such as generated comments) are up to date.

## Reference Files

Read the following files only when working on the corresponding topic:

| Path | When to Read |
|---|---|
| `design/shared-data.md` | When multiple capabilities share data and you need to address invariants, state transitions, schema changes, or event coordination. |
| `design/implicit-reusables.md` | When dealing with convention-based implicit application of reusables or overriding them. |
| `design/testing.md` | When choosing external environment substitutes, isolating tests, or injecting faults. |
| `setup/capability-entry.md` | When deciding how to represent entry point declarations and shared entry point logic for validation, authorization, and error conversion. |
| `setup/adapters.md` | When building the adapter foundation for Web API, CLI, MCP, or other interfaces for the first time. |
| `setup/matrix-generation.md` | When building matrix generation, generated comments, and verification of `reads` / `writes` against actual accesses. |
| `setup/dependency-rules.md` | When setting up dependency checks in lint or CI. |
| `setup/migration.md` | When migrating from an existing codebase. |
| `examples/typescript/README.md` | When you need a runnable TypeScript implementation example. |
| `examples/go/README.md` | When you need a runnable Go implementation example. |
