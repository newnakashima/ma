import assert from "node:assert/strict";
import { after, test } from "node:test";
import { audit } from "../../reusables/audit/index.ts";
import { AccessLog } from "../../test-support/access-log.ts";
import { openTestDb } from "../../test-support/db.ts";
import { createOrder } from "./index.ts";

const actor = { id: "user-1", permissions: ["order:create"] };

/** 報告される失敗を想定していないテストで使う。報告されたらテストを失敗させる。 */
const reportUnexpected = (cause: unknown) => {
  throw cause;
};

const log = new AccessLog();
after(() => log.assertMatches(createOrder, audit));

async function setup(item: { price: number; stock: number }) {
  const { db, raw } = await openTestDb(log);
  await raw.query(`INSERT INTO items (id, price, stock) VALUES ('item-1', $1, $2)`, [
    item.price,
    item.stock,
  ]);
  return {
    db,
    stock: async () => (await raw.query<{ stock: number }>(`SELECT stock FROM items`))[0].stock,
    orders: () => raw.query(`SELECT user_id, item_id, quantity, total FROM orders`),
    outcomes: async () =>
      (await raw.query<{ outcome: string }>(`SELECT outcome FROM audit_logs`)).map((r) => r.outcome),
  };
}

test("在庫を減らし、税込の合計額で注文を作成する", async () => {
  const { db, stock, orders, outcomes } = await setup({ price: 500, stock: 3 });

  const result = await createOrder.execute(
    { itemId: "item-1", quantity: 2 },
    { db, actor, reportUnexpected },
  );

  assert.deepEqual(result, { ok: true, value: { orderId: 1, total: 1100 } });
  assert.equal(await stock(), 1);
  assert.deepEqual(await orders(), [
    { user_id: "user-1", item_id: "item-1", quantity: 2, total: 1100 },
  ]);
  assert.deepEqual(await outcomes(), ["OK"]);
});

test("在庫が足りなければ OUT_OF_STOCK を返し、何も書き込まない", async () => {
  const { db, stock, orders, outcomes } = await setup({ price: 500, stock: 1 });

  const result = await createOrder.execute(
    { itemId: "item-1", quantity: 2 },
    { db, actor, reportUnexpected },
  );

  assert.deepEqual(result, { ok: false, error: "OUT_OF_STOCK" });
  assert.equal(await stock(), 1);
  assert.deepEqual(await orders(), []);
  assert.deepEqual(await outcomes(), ["OUT_OF_STOCK"]);
});

test("商品がなければ ITEM_NOT_FOUND を返す", async () => {
  const { db } = await setup({ price: 500, stock: 1 });

  const result = await createOrder.execute(
    { itemId: "unknown", quantity: 1 },
    { db, actor, reportUnexpected },
  );

  assert.deepEqual(result, { ok: false, error: "ITEM_NOT_FOUND" });
});

test("権限がなければ FORBIDDEN を返し、何も書き込まない", async () => {
  const { db, stock } = await setup({ price: 500, stock: 3 });

  const result = await createOrder.execute(
    { itemId: "item-1", quantity: 1 },
    { db, actor: { id: "user-2", permissions: [] }, reportUnexpected },
  );

  assert.deepEqual(result, { ok: false, error: "FORBIDDEN" });
  assert.equal(await stock(), 3);
});

test("注文の保存に失敗したら、在庫の引き当ても取り消す", async () => {
  // 税込の合計額が integer の上限を超えるため、在庫を減らした後の INSERT が失敗する
  const { db, stock, orders, outcomes } = await setup({ price: 2_000_000_000, stock: 3 });

  await assert.rejects(
    createOrder.execute({ itemId: "item-1", quantity: 1 }, { db, actor, reportUnexpected }),
    /out of range/,
  );

  assert.equal(await stock(), 3);
  assert.deepEqual(await orders(), []);
  assert.deepEqual(await outcomes(), ["UNEXPECTED"]);
});
