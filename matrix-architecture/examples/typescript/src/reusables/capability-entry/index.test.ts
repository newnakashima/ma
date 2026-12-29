import assert from "node:assert/strict";
import { test } from "node:test";
import { z } from "zod";
import { openTestDb } from "../../test-support/db.ts";
import { CapabilityError, defineCapability } from "./index.ts";

const actor = { id: "user-1", permissions: ["sample:run"] };

/** 報告される失敗を想定していないテストで使う。報告されたらテストを失敗させる。 */
const reportUnexpected = (cause: unknown) => {
  throw cause;
};

function sample(run: () => Promise<{ done: boolean }>, mutates = false) {
  return defineCapability({
    name: "sample",
    description: "共通処理を確認するためのケイパビリティ",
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

test("権限または入力が不正なら、手続きを実行しない", async () => {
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

test("宣言済みのエラーは結果として返す", async () => {
  const { db } = await openTestDb();
  const capability = sample(async () => {
    throw new CapabilityError("DECLARED");
  });

  assert.deepEqual(await capability.execute({ value: 1 }, { db, actor, reportUnexpected }), {
    ok: false,
    error: "DECLARED",
  });
});

test("宣言していないエラーは、想定外のエラーとして投げる", async () => {
  const { db } = await openTestDb();
  const capability = sample(async () => {
    throw new CapabilityError("UNDECLARED");
  });

  await assert.rejects(
    capability.execute({ value: 1 }, { db, actor, reportUnexpected }),
    /UNDECLARED/,
  );
});

test("業務データを変更すると宣言したケイパビリティだけ、監査ログに残す", async () => {
  const { db, raw } = await openTestDb();
  const run = async () => ({ done: true });

  await sample(run).execute({ value: 1 }, { db, actor, reportUnexpected });
  assert.deepEqual(await raw.query(`SELECT * FROM audit_logs`), []);

  await sample(run, true).execute({ value: 1 }, { db, actor, reportUnexpected });
  assert.deepEqual(await raw.query(`SELECT capability, actor_id, outcome FROM audit_logs`), [
    { capability: "sample", actor_id: "user-1", outcome: "OK" },
  ]);
});

test("監査ログに残せなくても、手続きの結果を返し、失敗を報告する", async () => {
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

test("監査ログに残せなくても、想定外のエラーの原因を投げる", async () => {
  const { db, raw } = await openTestDb();
  await raw.query(`DROP TABLE audit_logs`);
  const reported: unknown[] = [];
  const original = new Error("手続きの失敗");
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

test("手続き本体を外部に公開しない", () => {
  assert.equal("run" in sample(async () => ({ done: true })), false);
});
