interface AuditEntry {
  capability: string;
  actorId: string;
  outcome: string;
}

interface AuditDb {
  query(sql: string, params?: unknown[]): Promise<unknown>;
}

/**
 * 監査ログ。業務データを変更すると宣言したすべてのケイパビリティに、入口の共通処理が適用する。
 * 失敗した呼び出しも残すため、手続きのトランザクションの外で記録する。
 * 記録に失敗すると例外を投げる。
 */
export const audit = {
  reads: [],
  writes: ["audit_logs"],

  async record(db: AuditDb, entry: AuditEntry): Promise<void> {
    await db.query(
      `INSERT INTO audit_logs (capability, actor_id, outcome) VALUES ($1, $2, $3)`,
      [entry.capability, entry.actorId, entry.outcome],
    );
  },
};
