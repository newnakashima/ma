import { readFile } from "node:fs/promises";
import { PGlite } from "@electric-sql/pglite";
import type { Db, Queryable } from "../reusables/capability-entry/index.ts";
import type { AccessLog } from "./access-log.ts";

type Connection = Pick<PGlite, "query">;

const schema = await readFile(new URL("../../schema.sql", import.meta.url), "utf8");

/**
 * Creates an isolated DB per test so parallel runs do not interfere with each other.
 * When `log` is provided, records tables accessed by queries executed through `db`.
 */
export async function openTestDb(log?: AccessLog): Promise<{
  /** Connection passed to the capability; records accessed tables. */
  db: Db;
  /** Connection used for test setup and assertions; does not record accesses. */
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
