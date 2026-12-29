import assert from "node:assert/strict";
import { test } from "node:test";
import { z } from "zod";
import { openTestDb } from "../../test-support/db.ts";
import { CapabilityError, defineCapability } from "./index.ts";

const actor = { id: "user-1", permissions: ["sample:run"] };

function sample(run: () => Promise<{ done: boolean }>, writes: string[] = []) {
  return defineCapability({
    name: "sample",
    description: "共通処理を確認するためのケイパビリティ",
    input: z.object({ value: z.int() }),
    output: z.object({ done: z.boolean() }),
    errors: ["DECLARED"],
    permission: "sample:run",
    reads: [],
    writes,
    run,
  });
}

test("権限または入力が不正なら、手続きを実行しない", async () => {
  const { db } = await openTestDb();
  let called = false;
  const capability = sample(async () => ({ done: (called = true) }));

  assert.deepEqual(
    await capability.execute({ value: 1 }, { db, actor: { id: "user-2", permissions: [] } }),
    { ok: false, error: "FORBIDDEN" },
  );
  assert.deepEqual(await capability.execute({ value: "1" }, { db, actor }), {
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

  assert.deepEqual(await capability.execute({ value: 1 }, { db, actor }), {
    ok: false,
    error: "DECLARED",
  });
});

test("宣言していないエラーは、想定外のエラーとして投げる", async () => {
  const { db } = await openTestDb();
  const capability = sample(async () => {
    throw new CapabilityError("UNDECLARED");
  });

  await assert.rejects(capability.execute({ value: 1 }, { db, actor }), /UNDECLARED/);
});

test("書き込みを宣言したケイパビリティだけ、監査ログに残す", async () => {
  const { db, raw } = await openTestDb();
  const run = async () => ({ done: true });

  await sample(run).execute({ value: 1 }, { db, actor });
  assert.deepEqual(await raw.query(`SELECT * FROM audit_logs`), []);

  await sample(run, ["items"]).execute({ value: 1 }, { db, actor });
  assert.deepEqual(await raw.query(`SELECT capability, actor_id, outcome FROM audit_logs`), [
    { capability: "sample", actor_id: "user-1", outcome: "OK" },
  ]);
});

test("手続き本体を外部に公開しない", () => {
  assert.equal("run" in sample(async () => ({ done: true })), false);
});
