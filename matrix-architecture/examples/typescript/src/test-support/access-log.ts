import assert from "node:assert/strict";

interface Declared {
  reads: readonly string[];
  writes: readonly string[];
}

interface PlanNode {
  "Node Type": string;
  "Relation Name"?: string;
  Plans?: PlanNode[];
}

/**
 * 実行されたクエリのアクセス先を集め、reads / writes の宣言と照合する。
 * SQL の文字列を解析せず、DB の実行計画から実際のテーブル名を得る。
 */
export class AccessLog {
  readonly reads = new Set<string>();
  readonly writes = new Set<string>();

  addPlan(queryPlan: unknown): void {
    for (const { Plan } of queryPlan as { Plan: PlanNode }[]) this.#visit(Plan);
  }

  #visit(node: PlanNode): void {
    const table = node["Relation Name"];
    if (table) {
      (node["Node Type"] === "ModifyTable" ? this.writes : this.reads).add(table);
    }
    node.Plans?.forEach((child) => this.#visit(child));
  }

  /** ケイパビリティと、それが使うリユーザブルの宣言を渡す。 */
  assertMatches(...declarations: Declared[]): void {
    const reads = new Set(declarations.flatMap((d) => d.reads));
    const writes = new Set(declarations.flatMap((d) => d.writes));

    // 更新対象の行を探すための読み取りは、書き込みの宣言に含まれるものとする
    const undeclared = [
      ...[...this.reads].filter((t) => !reads.has(t) && !writes.has(t)).map((t) => `reads: ${t}`),
      ...[...this.writes].filter((t) => !writes.has(t)).map((t) => `writes: ${t}`),
    ];
    assert.deepEqual(undeclared, [], "宣言にないアクセスがある。入口の宣言に追加する");

    const unused = [
      ...[...reads].filter((t) => !this.reads.has(t)).map((t) => `reads: ${t}`),
      ...[...writes].filter((t) => !this.writes.has(t)).map((t) => `writes: ${t}`),
    ];
    assert.deepEqual(unused, [], "一度もアクセスされない宣言がある。宣言を消すか、テストを足す");
  }
}
