# TypeScript での実装例

SKILL.md の `create-order` を、実行できる形にした例である。関数名、記法、ライブラリの選択は一例であり、プロジェクトの既存の定義を優先する。

## 読む順序

| ファイル | 示していること |
|---|---|
| `src/capabilities/create-order/index.ts` | 入口の宣言と、上から順に読める手続き |
| `src/capabilities/create-order/index.test.ts` | 入口から呼び出し、返り値と副作用を確認するテスト |
| `src/reusables/capability-entry/index.ts` | 権限と入力の検証、エラーの変換、監査ログの暗黙の適用 |
| `src/adapters/http/index.ts` | 認証と入出力の変換だけを行うアダプタ |
| `src/test-support/access-log.ts` | `reads` / `writes` の宣言と、実際のアクセスの照合 |

`src/reusables/audit/` は暗黙に適用されるリユーザブルの例であり、`src/reusables/tax/` は手続きから明示的に呼び出すリユーザブルの例である。

## 実行方法

Node.js 22.18 以降を使う。このディレクトリを別の場所にコピーしてから実行する。

```bash
npm install
npm run typecheck
npm test
```

ケイパビリティ 1 つ分のテストは、次のコマンドで実行する。

```bash
node --test src/capabilities/create-order/index.test.ts
```

## 含めていないもの

- **マトリックスの生成**：`create-order` の冒頭にあるコメントは、生成結果の見本である。
- **起動処理**：本番の DB への接続と、HTTP サーバーの起動は含めていない。`createHttpHandler` に接続と認証の処理を渡して使う。
- **同時実行のテスト**：テストで使う PGlite は接続が 1 つのため、`FOR UPDATE` による競合の防止は確認していない。複数の接続を扱える PostgreSQL で確認する。
