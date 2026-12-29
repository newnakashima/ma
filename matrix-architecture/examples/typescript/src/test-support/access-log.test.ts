import assert from "node:assert/strict";
import { test } from "node:test";
import { AccessLog } from "./access-log.ts";
import { openTestDb } from "./db.ts";

test("rejects mutates: false when a write occurs via a reusable", async () => {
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

test("requires reads declaration for non-lookup reads even on a written table", async () => {
  const log = new AccessLog();
  const { db } = await openTestDb(log);
  const declaration = { mutates: true, reads: [], writes: ["items"] };

  await db.query(`UPDATE items SET stock = 0 WHERE id = 'item-1'`);
  log.assertMatches(declaration);

  await db.query(`SELECT stock FROM items`);
  assert.throws(() => log.assertMatches(declaration), /Undeclared data access/);
  log.assertMatches({ ...declaration, reads: ["items"] });
});
