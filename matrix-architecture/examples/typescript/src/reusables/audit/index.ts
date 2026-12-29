interface AuditEntry {
  capability: string;
  actorId: string;
  outcome: string;
}

interface AuditDb {
  query(sql: string, params?: unknown[]): Promise<unknown>;
}

/**
 * Audit logging. Implicitly applied by shared entry point logic to all capabilities declared as mutating business data.
 * Recorded outside the procedure's transaction so failed invocations are also logged.
 * Throws an exception if recording fails.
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
