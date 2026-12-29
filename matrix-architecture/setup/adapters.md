# Building the Adapter Foundation

An adapter foundation is the shared code that accepts invocations from a specific interface based on capability declarations. Build it once per interface. Once in place, adding a new capability should only require registering one mapping.

## What the Foundation Handles

1. Authenticate the caller and construct an actor.
2. Convert the incoming payload into capability input.
3. Invoke the capability.
4. Convert the result or error into the interface's format.
5. Log unexpected errors and return a response that hides internal details.

Leave input validation and permission checks to shared entry point logic. Duplicating them in adapters leads to drift when only one side is updated.

## Differences Across Interfaces

| Interface | How to Build the Actor | How to Represent Errors | Caveats |
|---|---|---|---|
| Web API | From session or token | Status code and body | Distinguish authentication failure from insufficient permissions |
| CLI | From the invoking user's credentials | Exit code and stderr | Write only the result to stdout |
| MCP | From connection credentials | Tool execution error result | Description and input schema are passed directly to the model |
| Scheduled job | Use a dedicated actor | Error logging and alerting | Decide how to handle overlaps with the previous run |
| Webhook | Verify the signature and use an actor representing the sender | Response letting the sender decide whether to retry | Duplicate deliveries will occur |
| Event subscriber | Use a dedicated actor or the original user | Retry or quarantine (dead-letter) | Duplicate events will occur |

For MCP, the declared description helps the model choose tools. Include not only what the capability does, but also when to use it. Since mutating business data is declared as well, read-only annotations can be derived from it automatically.

## Input and Output Conversion

If the external shape matches the capability's input and output, map them automatically from the declaration. Write manual mappings only when:

- Values come from multiple places (for example, assembling input from URL path parameters, query strings, and request body).
- Maintaining compatibility for a published API (keep conversion from legacy field names or formats in the adapter and pass only the new shape to the capability).
- Presentation formatting is required (format currencies, dates, etc., in the adapter).

## Error Conversion

Keep the mapping from errors to interface representations in one place per interface. Provide a default mapping for unmapped errors so adding a new error to a capability does not make it look like an unexpected error.

## Number of Capabilities per Invocation

Invoke at most one capability per trigger as a rule:

- If calling a second capability or computing its input depends on the first capability's result, that is a business decision—combine them into one capability.
- You may invoke multiple independent read-only capabilities when simply assembling data for a single screen.

## Signs of Leaking Business Decisions

Move the following out of adapters and into capabilities:

- Direct access to databases or external services (other than what is required for authentication).
- Choosing which capability to call based on input values or actor attributes.
- Recalculating result values.
- Defining input defaults or limits only for a specific interface.

A useful test is: "Would another interface calling this operation need the same behavior?" If yes, it does not belong in the adapter.

## Testing

In foundation tests, verify authentication failure, input conversion, declared errors, and unexpected errors—including verifying that unexpected errors do not leak internal details in the response.

For individual capability wiring, test conversion only when a manual mapping was written.
