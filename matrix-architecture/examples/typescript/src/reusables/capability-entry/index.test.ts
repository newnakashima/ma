import assert from "node:assert/strict";
import { test } from "node:test";
import { z } from "zod";
import { openTestDb } from "../../test-support/db.ts";
import { CapabilityError, defineCapability } from "./index.ts";

const actor = { id: "user-1", permissions: ["sample:run"] };

/** Used in tests that do not expect reported failures; fails the test if called. */
const reportUnexpected = (cause: unknown) => {
  throw cause;
};

function sample(run: () => Promise<{ done: boolean }>, mutates = false) {
  return defineCapability({
    name: "sample",
    description: "Sample capability for testing shared entry point logic",
    input: z.object({ value: z.int() }),
    output: z.object({ done: z.boolean() }),
    errors: ["DECLARED"],
    permission: "sample:run",
    mutates,
    reads: [],
    writes: [],
    run,
  });
}

test("does not run procedure when permission or input is invalid", async () => {
  const { db } = await openTestDb();
  let called = false;
  const capability = sample(async () => ({ done: (called = true) }));

  assert.deepEqual(
    await capability.execute(
      { value: 1 },
      { db, actor: { id: "user-2", permissions: [] }, reportUnexpected },
    ),
    { ok: false, error: "FORBIDDEN" },
  );
  assert.deepEqual(await capability.execute({ value: "1" }, { db, actor, reportUnexpected }), {
    ok: false,
    error: "INVALID_INPUT",
  });
  assert.equal(called, false);
});

test("returns declared errors as results", async () => {
  const { db } = await openTestDb();
  const capability = sample(async () => {
    throw new CapabilityError("DECLARED");
  });

  assert.deepEqual(await capability.execute({ value: 1 }, { db, actor, reportUnexpected }), {
    ok: false,
    error: "DECLARED",
  });
});

test("throws undeclared errors as unexpected errors", async () => {
  const { db } = await openTestDb();
  const capability = sample(async () => {
    throw new CapabilityError("UNDECLARED");
  });

  await assert.rejects(
    capability.execute({ value: 1 }, { db, actor, reportUnexpected }),
    /UNDECLARED/,
  );
});

test("writes audit logs only for capabilities declared with mutates: true", async () => {
  const { db, raw } = await openTestDb();
  const run = async () => ({ done: true });

  await sample(run).execute({ value: 1 }, { db, actor, reportUnexpected });
  assert.deepEqual(await raw.query(`SELECT * FROM audit_logs`), []);

  await sample(run, true).execute({ value: 1 }, { db, actor, reportUnexpected });
  assert.deepEqual(await raw.query(`SELECT capability, actor_id, outcome FROM audit_logs`), [
    { capability: "sample", actor_id: "user-1", outcome: "OK" },
  ]);
});

test("returns the procedure result and reports failure if audit logging fails", async () => {
  const { db, raw } = await openTestDb();
  await raw.query(`DROP TABLE audit_logs`);
  const reported: unknown[] = [];

  const result = await sample(async () => ({ done: true }), true).execute(
    { value: 1 },
    { db, actor, reportUnexpected: (cause) => reported.push(cause) },
  );

  assert.deepEqual(result, { ok: true, value: { done: true } });
  assert.equal(reported.length, 1);
  assert.match(String(reported[0]), /audit_logs/);
});

test("rethrows the original unexpected error even if audit logging fails", async () => {
  const { db, raw } = await openTestDb();
  await raw.query(`DROP TABLE audit_logs`);
  const reported: unknown[] = [];
  const original = new Error("procedure failed");
  const capability = sample(async () => {
    throw original;
  }, true);

  await assert.rejects(
    capability.execute(
      { value: 1 },
      { db, actor, reportUnexpected: (cause) => reported.push(cause) },
    ),
    (cause) => cause === original,
  );
  assert.equal(reported.length, 1);
  assert.match(String(reported[0]), /audit_logs/);
});

test("does not expose the procedure body externally", () => {
  assert.equal("run" in sample(async () => ({ done: true })), false);
});
