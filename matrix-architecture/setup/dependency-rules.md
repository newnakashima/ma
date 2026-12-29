# Setting Up Dependency Checks

Dependency direction rules will not be upheld by documentation alone. Make violations fail automatically with error messages that explain how to fix them.

## Rules to Check

| Violation | How to Fix |
|---|---|
| A capability depends on another capability | Extract parts that must always stay consistent into a reusable, or write the needed procedure inside this capability |
| A capability depends on an adapter | Receive the needed values through input or the actor |
| A reusable depends on a capability or adapter | Accept the needed values as arguments; if the logic is specific to one feature, move it back to the capability |
| An adapter depends on another adapter | Extract shared authentication or I/O logic into a reusable |
| An adapter accesses a DB or external service directly | Move the logic to a capability; route authentication lookups through a reusable |
| Code outside a capability directory imports an internal module of that capability | Import only the entry point |
| Circular dependencies between reusables | Extract the common part or merge them into one |

Apply the same rules to type-only imports. Importing types from another capability means changing one capability's I/O forces you to inspect the other.

Forbid dynamic imports with paths constructed at runtime, as neither dependency checks nor matrix generation can trace them.

Exempt the following from these rules:

- Cross-capability invariant tests
- Startup bootstrap code that creates connections and configuration and passes them to adapters

## Enforcement Mechanisms

Choose the first viable option in this order:

1. **Use language features.** Rules expressible via package or module visibility catch violations at compile time.
2. **Use an existing linter/checker.** Examples include `dependency-cruiser` (JavaScript/TypeScript), `import-linter` (Python), and `ArchUnit` (JVM).
3. **Write a small script.** Suitable when the layout is simple and import syntax is limited.

Make checks runnable with the exact same command locally and in CI. Agents fix issues based on local command output; checks that only run in CI slow down fixes.

## Error Messages

Include the violation location, the reason for the rule, and the available fixes. When multiple fixes exist, explain how to choose between them.

```text
src/capabilities/cancel-order/index.ts:3
  Capability cancel-order imports another capability create-order.
  This import is forbidden because understanding one capability would require reading the other.

  How to fix:
  - If changing only one copy would cause a bug, extract the shared logic into src/reusables/ and call it from both.
  - Otherwise, write the required logic directly inside cancel-order.
```

Showing only "Rule violation" tempts agents to route the import through another path just to pass the check.

## Handling Existing Violations

Record existing violations in a baseline allowlist and fail only on violations not in the list. Remove entries as violations are resolved, and fail when stale entries remain so the list stays accurate.

As a rule, do not add new entries to make checks pass. When an exception is unavoidable, record the reason and the condition for removing it.

## What Cannot Be Checked Automatically

Dependency direction checks cannot detect the following; verify them during code review:

- Business decisions written inside adapters.
- Capability-specific branches inside reusables.
- Logic that must stay consistent left duplicated.
- Coincidentally similar logic extracted into a reusable.
