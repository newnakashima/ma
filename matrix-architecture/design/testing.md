# Test Environments, Isolation, and Fault Injection

## Contents

- Choosing External Environments
- Fake Servers
- Prerequisite Data
- Isolation
- What to Verify in Capability Tests
- Fault Injection
- When Using Mocks

## Choosing External Environments

When picking a substitute, inspect how it differs from the real environment and check whether those differences affect the capability under test. Where they do, use the real environment for that part.

| Target | Candidates | Examples of What Substitutes Cannot Verify |
|---|---|---|
| RDB | A server matching the production product and version, or an embedded compatible engine | PGlite has only one connection, so it cannot verify lock contention or concurrency |
| Storage, queues | Compatible servers or official emulators | Permission configurations, delivery delays, or duplicates |
| External services (e.g., payments) | Official sandboxes | Reviews or limits that occur only in production |
| Email | A test server where received messages can be inspected | Whether messages actually reach external recipients |
| External services without substitutes | A custom fake server | Responses that have not been recorded |

Do not substitute a different product. Using SQLite in place of PostgreSQL changes types, constraints, and locking behavior, hiding SQL errors.

Current time and random values are not external environments, so fixed values may be injected.

## Fake Servers

- Replace at the communication boundary. For an HTTP API, build an HTTP server and swap only the base URL so the capability runs the exact same client code as in production.
- Base responses on recordings from the real service. Writing responses from documentation alone embeds assumptions just like mocks do.
- If you can connect to the real service, periodically run the same tests against it to detect response drift.

## Prerequisite Data

Create prerequisite data directly inside the test. Calling another capability to set up data makes the test fragile to changes in that capability and widens the reading scope.

- Specify only the values relevant to the test outcome and let helper defaults fill in the rest.
- Directly inserted data can represent impossible states; keep DB constraints enabled so invalid setup data is caught.
- Cross-capability invariant tests are the exception: invoke every operation through its entry point.

## Isolation

Assign each test a scope where data cannot collide:

| Approach | Best Suited For | Caveats |
|---|---|---|
| Create a DB or schema per test | Fast-starting compatible engines or template-based DB cloning | Measure creation overhead |
| Create a DB per parallel worker and clear it before each test | Environments where DB creation is slow | Tests sharing a DB must run sequentially |
| Use unique IDs per test | Shared sandboxes or environments that cannot be split | Assertions counting all rows cannot be used |

As a rule, do not wrap an entire test in a transaction and roll it back at the end. Capabilities manage their own transactions, so commit/rollback behavior diverges from production and deferred constraints checked at commit time are not verified.

## What to Verify in Capability Tests

- Return values and persisted state on success.
- Every declared error at least once. If an error cannot be triggered, consider removing it from the declaration.
- Rejection when the caller lacks permission or targets another user's data.
- Rollback of earlier writes when a failure occurs partway through.
- Preservation of invariants under concurrent execution when operations can overlap (run against an environment supporting multiple connections).

## Fault Injection

Inject faults at the communication boundary. Swapping out client code bypasses retry logic and disconnect handling.

| Fault | How to Trigger | What to Verify |
|---|---|---|
| Connection failure | Connect to an unused port | No writes persist |
| Slow response | Add delay in an intermediate proxy or fake server | Times out within the configured limit |
| Response lost after processing | Complete processing in the fake server, then drop the connection | Retries do not double-process |
| Write failure partway through | Use prerequisite data that violates a constraint | Earlier writes are rolled back |

The third fault is easy to overlook: the caller sees a failure, yet the remote side completed the work. Always test this for irreversible operations such as payments or message delivery.

## When Using Mocks

When none of a real environment, substitute, or fake server can be used, document the reason next to the test. Also state what the mock fails to verify and how it will be verified instead.

```ts
// Reason for mock: The printer control API only runs on on-premise hardware, and recording responses is not permitted.
// Not verified: Mapping to actual hardware error codes. Verified on real hardware before release.
```
