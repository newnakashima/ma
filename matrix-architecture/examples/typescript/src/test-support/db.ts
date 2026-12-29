import { readFile } from "node:fs/promises";
import { PGlite } from "@electric-sql/pglite";
import type { Db, Queryable } from "../reusables/capability-entry/index.ts";
import type { AccessLog } from "./access-log.ts";

type Connection = Pick<PGlite, "query">;

const schema = await readFile(new URL("../../schema.sql", import.meta.url), "utf8");

/**
 * テストごとに独立した DB を作る。並列に実行してもデータが干渉しない。
 * log を渡すと、execute を通るクエリのアクセス先を記録する。
 */
export async function openTestDb(log?: AccessLog): Promise<{
  /** ケイパビリティに渡す接続。アクセス先を記録する。 */
  db: Db;
  /** テストの準備と検証に使う接続。アクセス先を記録しない。 */
  raw: Queryable;
}> {
  const pg = await PGlite.create();
  await pg.exec(schema);

  const connect = (connection: Connection, log?: AccessLog): Queryable => ({
    async query<T>(sql: string, params: unknown[] = []) {
      if (log) {
        const plan = await connection.query<{ "QUERY PLAN": unknown }>(
          `EXPLAIN (FORMAT JSON) ${sql}`,
          params,
        );
        log.addPlan(plan.rows[0]["QUERY PLAN"]);
      }
      return (await connection.query<T>(sql, params)).rows;
    },
  });

  return {
    db: {
      ...connect(pg, log),
      transaction: (fn) => pg.transaction((tx) => fn(connect(tx, log))),
    },
    raw: connect(pg),
  };
}
