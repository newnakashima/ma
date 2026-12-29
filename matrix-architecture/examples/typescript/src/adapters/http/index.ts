import { createOrder } from "../../capabilities/create-order/index.ts";
import type { Actor, Capability, Db } from "../../reusables/capability-entry/index.ts";

/** HTTP の経路とケイパビリティの対応。ケイパビリティを追加したら、ここに 1 行足す。 */
const routes: Record<string, Capability> = {
  "POST /orders": createOrder,
};

/** エラーとステータスの対応。ここにないエラーは 422 とする。 */
const statusByError: Record<string, number> = {
  INVALID_INPUT: 400,
  FORBIDDEN: 403,
  ITEM_NOT_FOUND: 404,
  OUT_OF_STOCK: 409,
};

interface Dependencies {
  db: Db;
  authenticate(request: Request): Promise<Actor | undefined>;
  reportUnexpected(cause: unknown): void;
}

export function createHttpHandler({ db, authenticate, reportUnexpected }: Dependencies) {
  return async (request: Request): Promise<Response> => {
    const capability = routes[`${request.method} ${new URL(request.url).pathname}`];
    if (!capability) return failure(404, "ROUTE_NOT_FOUND");

    try {
      const actor = await authenticate(request);
      if (!actor) return failure(401, "UNAUTHENTICATED");

      // JSON として読めない本文は undefined とし、入口の共通処理で INVALID_INPUT にする
      const input: unknown = await request.json().catch(() => undefined);
      const result = await capability.execute(input, { db, actor, reportUnexpected });

      return result.ok
        ? Response.json(result.value)
        : failure(statusByError[result.error] ?? 422, result.error);
    } catch (cause) {
      reportUnexpected(cause);
      return failure(500, "INTERNAL");
    }
  };
}

function failure(status: number, error: string): Response {
  return Response.json({ error }, { status });
}
