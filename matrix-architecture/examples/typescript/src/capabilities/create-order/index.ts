import { z } from "zod";
import { CapabilityError, defineCapability } from "../../reusables/capability-entry/index.ts";
import { calculateTaxIncluded } from "../../reusables/tax/index.ts";

// @matrix:begin 静的解析による生成。手で編集しない
// 認可: order:create を持つ実行者だけが呼び出せる
// 監査ログ: 実行者と結果を audit_logs に記録する
// @matrix:end
export const createOrder = defineCapability({
  name: "create-order",
  description: "在庫を引き当てて注文を作成する",
  input: z.object({
    itemId: z.string().min(1),
    quantity: z.int().positive(),
  }),
  output: z.object({ orderId: z.int(), total: z.int() }),
  errors: ["ITEM_NOT_FOUND", "OUT_OF_STOCK"],
  permission: "order:create",
  mutates: true,
  reads: ["items"],
  writes: ["items", "orders"],
  async run(input, { db, actor }) {
    return db.transaction(async (tx) => {
      const [item] = await tx.query<{ price: number; stock: number }>(
        `SELECT price, stock FROM items WHERE id = $1 FOR UPDATE`,
        [input.itemId],
      );
      if (!item) throw new CapabilityError("ITEM_NOT_FOUND");
      if (item.stock < input.quantity) throw new CapabilityError("OUT_OF_STOCK");

      await tx.query(`UPDATE items SET stock = stock - $1 WHERE id = $2`, [
        input.quantity,
        input.itemId,
      ]);

      // 税計算は全機能で一致している必要があるため、リユーザブルを使う
      const total = calculateTaxIncluded(item.price * input.quantity);

      const [order] = await tx.query<{ id: number }>(
        `INSERT INTO orders (user_id, item_id, quantity, total)
         VALUES ($1, $2, $3, $4) RETURNING id`,
        [actor.id, input.itemId, input.quantity, total],
      );
      return { orderId: order.id, total };
    });
  },
});
