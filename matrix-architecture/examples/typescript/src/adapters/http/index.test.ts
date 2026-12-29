import assert from "node:assert/strict";
import { test } from "node:test";
import { openTestDb } from "../../test-support/db.ts";
import { createHttpHandler } from "./index.ts";

async function setup() {
  const { db, raw } = await openTestDb();
  await raw.query(`INSERT INTO items (id, price, stock) VALUES ('item-1', 500, 1)`);

  const unexpected: unknown[] = [];
  const handle = createHttpHandler({
    db,
    authenticate: async (request) =>
      request.headers.get("authorization") === "Bearer test-token"
        ? { id: "user-1", permissions: ["order:create"] }
        : undefined,
    reportUnexpected: (cause) => unexpected.push(cause),
  });

  const post = async (body: string, token = "test-token") => {
    const response = await handle(
      new Request("http://localhost/orders", {
        method: "POST",
        headers: { authorization: `Bearer ${token}` },
        body,
      }),
    );
    return { status: response.status, body: await response.json() };
  };
  return { post, raw, unexpected };
}

test("リクエストを入力に変換し、結果をレスポンスに変換する", async () => {
  const { post } = await setup();

  assert.deepEqual(await post(`{"itemId":"item-1","quantity":1}`), {
    status: 200,
    body: { orderId: 1, total: 550 },
  });
});

test("認証できなければ 401 を返す", async () => {
  const { post } = await setup();

  assert.deepEqual(await post(`{"itemId":"item-1","quantity":1}`, "wrong"), {
    status: 401,
    body: { error: "UNAUTHENTICATED" },
  });
});

test("エラーを対応するステータスに変換する", async () => {
  const { post } = await setup();

  assert.equal((await post(`not json`)).status, 400);
  assert.equal((await post(`{"itemId":"unknown","quantity":1}`)).status, 404);
  assert.equal((await post(`{"itemId":"item-1","quantity":2}`)).status, 409);
});

test("想定外のエラーは報告し、詳細を返さない", async () => {
  const { post, raw, unexpected } = await setup();
  await raw.query(`UPDATE items SET price = 2000000000`);

  assert.deepEqual(await post(`{"itemId":"item-1","quantity":1}`), {
    status: 500,
    body: { error: "INTERNAL" },
  });
  assert.equal(unexpected.length, 1);
});
