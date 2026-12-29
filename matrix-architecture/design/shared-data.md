# Multiple Capabilities Sharing Data

Code is split by capability, but data is not. Capabilities that touch the same table are coupled through the shape and meaning of that data even if they never call each other. This document explains how to manage that coupling safely.

## Contents

- Where to Place Invariants
- State Transitions
- Meaning of Read Conditions
- Schema Changes
- Event Coordination
- Testing Invariants

## Where to Place Invariants

An invariant must hold regardless of which capability writes the data. Because changing only one copy would cause a bug, do not leave invariants duplicated. Choose the first viable option in this order:

1. **Express with DB constraints.** Use `NOT NULL`, `CHECK`, `UNIQUE`, foreign keys, and similar constraints. Even if a new capability writes without knowing the condition, the DB rejects it.
2. **Express in a reusable.** Use this for conditions constraints cannot represent, such as state transitions or multi-row rules.
3. **Write inside the procedure.** Only when a single capability writes the data. As soon as a second writer appears, move the invariant to option 1 or 2.

Errors from DB constraint violations are often unsuitable to show to users. For conditions where you need to explain the reason to callers, check them inside the procedure as well and return a declared error. Because the constraint acts as the final safeguard, duplicating the check in the procedure is fine.

## State Transitions

States like an order's "created", "shipped", and "canceled" are updated independently by multiple capabilities. Writing allowed transitions in each procedure risks leaving some procedures stale when a new state is added.

- Consolidate allowed transitions in one place as a pure-function reusable.
- Write the work associated with each transition inside that capability's procedure. Only the cancel-order capability needs to know about restoring inventory on cancellation.
- Prevent concurrent operations from intervening between reading the current state and updating it. Lock the row before checking, or include the current state in the update condition.

## Meaning of Read Conditions

When a condition such as "active orders" appears in multiple capabilities, check whether its meaning must match across them:

- If divergence would cause a bug—such as invoice totals vs. invoice line items—consolidate the condition in a view or reusable.
- If each capability evolves for its own needs—such as an admin list vs. a customer-facing list—keep them duplicated. Two conditions can share a name while meaning different things.

## Schema Changes

Use the matrix to find all capabilities using the table, and create a transition period where the old and new shapes coexist. This lets you update and test capabilities one by one.

Changes that alter only the meaning of a column are easy to miss because types and tests may stay green. Instead of changing a column's meaning, add a new column with a new name.

## Event Coordination

For operations spanning multiple features, first determine whether they must succeed atomically:

- **Operations that must succeed together** belong in a single capability within one transaction—for example, creating an order and reserving inventory.
- **Operations that can succeed later** may be coordinated via events—for example, sending an email notification after shipment.

Events make it harder to see downstream behavior when reading the publishing procedure. Even when atomicity is not required, if the work is short and failure handling is the same, keeping it in one procedure narrows the reading scope.

When using events, preserve these properties:

- **Publication and writes never diverge.** Persist the event payload in a table within the same transaction as the business write and deliver it asynchronously (for example, via the outbox pattern). Declare that table in `writes` as well.
- **Delivering the same event twice produces the same result.** Most delivery systems allow duplicate delivery. Record processed events or make the operation idempotent.
- **Out-of-order delivery does not break state.** Verify the current state in the DB when handling the event instead of relying on delivery order.
- **Payloads stay stable.** Include only the fact that occurred and identifiers for the target entities. Including publisher internals couples subscribers to the publisher's implementation.

When changing an event payload, check subscribing capabilities in the matrix and—just like schema changes—provide a transition period where old and new shapes coexist.

## Testing Invariants

Capability-level tests alone cannot detect invariants that break when capabilities are combined. For important invariants that cannot be enforced by DB constraints, write tests that invoke multiple capabilities in sequence through their entry points.

For example, to verify that "reserved quantity plus remaining stock stays constant", call create, cancel, and create again in sequence and confirm the total never changes. Because these tests do not belong to any single capability, place them outside the capabilities directory. Whenever you add a new capability that writes to the same data, add it to these tests as well.
