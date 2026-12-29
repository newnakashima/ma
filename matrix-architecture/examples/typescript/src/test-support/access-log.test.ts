import assert from "node:assert/strict";
import { test } from "node:test";
import { AccessLog } from "./access-log.ts";
import { openTestDb } from "./db.ts";

test("リユーザブル経由の書き込みがあれば、変更しないという宣言を誤りとする", async () => {
  const log = new AccessLog();
  const { db } = await openTestDb(log);
  await db.query(`UPDATE items SET stock = 0`);

  const reusable = { reads: [], writes: ["items"] };
  log.assertMatches({ mutates: true, reads: [], writes: [] }, reusable);
  assert.throws(
    () => log.assertMatches({ mutates: false, reads: [], writes: [] }, reusable),
    /mutates/,
  );
});

test("書き込むテーブルでも、更新対象の行を探す以外の読み取りには reads の宣言を求める", async () => {
  const log = new AccessLog();
  const { db } = await openTestDb(log);
  const declaration = { mutates: true, reads: [], writes: ["items"] };

  await db.query(`UPDATE items SET stock = 0 WHERE id = 'item-1'`);
  log.assertMatches(declaration);

  await db.query(`SELECT stock FROM items`);
  assert.throws(() => log.assertMatches(declaration), /宣言にないアクセス/);
  log.assertMatches({ ...declaration, reads: ["items"] });
});
