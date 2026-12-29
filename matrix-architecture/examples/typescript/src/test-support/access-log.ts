import assert from "node:assert/strict";

interface Declared {
  reads: readonly string[];
  writes: readonly string[];
}

interface PlanNode {
  "Node Type": string;
  "Relation Name"?: string;
  Operation?: string;
  Plans?: PlanNode[];
}

/**
 * Collects actual tables accessed by executed queries and verifies them against `reads` / `writes` declarations.
 * Obtains table names from DB query execution plans instead of parsing SQL strings.
 */
export class AccessLog {
  readonly reads = new Set<string>();
  readonly writes = new Set<string>();

  addPlan(queryPlan: unknown): void {
    for (const { Plan } of queryPlan as { Plan: PlanNode }[]) this.#visit(Plan);
  }

  /**
   * `target` is the table being updated or deleted; reads solely to locate target rows are ignored.
   * If a subquery in an UPDATE reads the same table as the target, it cannot be distinguished and is not recorded.
   */
  #visit(node: PlanNode, target?: string): void {
    const table = node["Relation Name"];
    if (node["Node Type"] === "ModifyTable") {
      if (table) this.writes.add(table);
      target = node.Operation === "Insert" ? undefined : table;
    } else if (table && table !== target) {
      this.reads.add(table);
    }
    node.Plans?.forEach((child) => this.#visit(child, target));
  }

  /** Pass the capability along with the declarations of reusables it uses. */
  assertMatches(capability: Declared & { mutates: boolean }, ...reusables: Declared[]): void {
    if (!capability.mutates) {
      assert.deepEqual([...this.writes], [], "Writes occurred despite mutates being false. Fix mutates.");
    }

    const declarations = [capability, ...reusables];
    const reads = new Set(declarations.flatMap((d) => d.reads));
    const writes = new Set(declarations.flatMap((d) => d.writes));

    const undeclared = [
      ...[...this.reads].filter((t) => !reads.has(t)).map((t) => `reads: ${t}`),
      ...[...this.writes].filter((t) => !writes.has(t)).map((t) => `writes: ${t}`),
    ];
    assert.deepEqual(undeclared, [], "Undeclared data access detected. Add it to the entry point declaration.");

    const unused = [
      ...[...reads].filter((t) => !this.reads.has(t)).map((t) => `reads: ${t}`),
      ...[...writes].filter((t) => !this.writes.has(t)).map((t) => `writes: ${t}`),
    ];
    assert.deepEqual(unused, [], "Declared data access was never exercised. Remove the declaration or add a test.");
  }
}
