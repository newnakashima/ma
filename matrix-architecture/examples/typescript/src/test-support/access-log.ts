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
 * 実行されたクエリのアクセス先を集め、reads / writes の宣言と照合する。
 * SQL の文字列を解析せず、DB の実行計画から実際のテーブル名を得る。
 */
export class AccessLog {
  readonly reads = new Set<string>();
  readonly writes = new Set<string>();

  addPlan(queryPlan: unknown): void {
    for (const { Plan } of queryPlan as { Plan: PlanNode }[]) this.#visit(Plan);
  }

  /**
   * target は更新または削除の対象。対象の行を探すための読み取りは記録しない。
   * 更新文のサブクエリが対象と同じテーブルを読む場合は、区別できず記録から漏れる。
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

  /** ケイパビリティと、それが使うリユーザブルの宣言を渡す。 */
  assertMatches(capability: Declared & { mutates: boolean }, ...reusables: Declared[]): void {
    if (!capability.mutates) {
      assert.deepEqual([...this.writes], [], "変更しない宣言なのに書き込みがある。mutates を直す");
    }

    const declarations = [capability, ...reusables];
    const reads = new Set(declarations.flatMap((d) => d.reads));
    const writes = new Set(declarations.flatMap((d) => d.writes));

    const undeclared = [
      ...[...this.reads].filter((t) => !reads.has(t)).map((t) => `reads: ${t}`),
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
