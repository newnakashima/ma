import { z } from "zod";
import { audit } from "../audit/index.ts";

export interface Queryable {
  query<T>(sql: string, params?: unknown[]): Promise<T[]>;
}

export interface Db extends Queryable {
  /** fn が例外を投げると、それまでの書き込みを取り消す。 */
  transaction<T>(fn: (tx: Queryable) => Promise<T>): Promise<T>;
}

export interface Actor {
  id: string;
  permissions: readonly string[];
}

export interface Context {
  db: Db;
  actor: Actor;
  /** 呼び出しの結果を変えない失敗を、運用者に伝える。 */
  reportUnexpected(cause: unknown): void;
}

/** 入口の共通処理が返すエラー。ケイパビリティごとの宣言には書かない。 */
export type CommonError = "FORBIDDEN" | "INVALID_INPUT";

export type Result<T, E extends string> =
  | { ok: true; value: T }
  | { ok: false; error: E | CommonError };

/** 手続きの中で、宣言済みのエラーを伝えるために投げる。 */
export class CapabilityError extends Error {
  readonly code: string;

  constructor(code: string) {
    super(code);
    this.code = code;
  }
}

interface Declaration<I extends z.ZodType, O extends z.ZodType, E extends string> {
  name: string;
  description: string;
  input: I;
  output: O;
  errors: readonly E[];
  permission: string;
  /** 業務データを変更するか。リユーザブルを経由した変更も含める。 */
  mutates: boolean;
  reads: readonly string[];
  writes: readonly string[];
}

interface Definition<I extends z.ZodType, O extends z.ZodType, E extends string>
  extends Declaration<I, O, E> {
  run(input: z.output<I>, ctx: Context): Promise<z.input<O>>;
}

export interface Capability<
  I extends z.ZodType = z.ZodType,
  O extends z.ZodType = z.ZodType,
  E extends string = string,
> extends Declaration<I, O, E> {
  execute(input: unknown, ctx: Context): Promise<Result<z.output<O>, E>>;
}

/**
 * ケイパビリティを定義する。返り値に手続き本体を含めないため、
 * 権限と入力の検証を迂回して呼び出すことはできない。
 *
 * execute は、宣言済みのエラーを結果として返し、想定外のエラーを例外として投げる。
 * 業務データを変更すると宣言したケイパビリティには、監査ログを暗黙に適用する。
 * 監査ログに残せなかったときは、失敗を報告し、手続きの結果をそのまま伝える。
 * 書き込みが確定した後に例外を投げると、呼び出し元の再試行で二重に書き込まれるためである。
 */
export function defineCapability<
  I extends z.ZodType,
  O extends z.ZodType,
  const E extends string,
>({ run, ...declaration }: Definition<I, O, E>): Capability<I, O, E> {
  const { name, input, output, errors, permission, mutates } = declaration;

  async function check(
    rawInput: unknown,
    ctx: Context,
  ): Promise<Result<z.output<O>, E>> {
    if (!ctx.actor.permissions.includes(permission)) {
      return { ok: false, error: "FORBIDDEN" };
    }
    const parsed = input.safeParse(rawInput);
    if (!parsed.success) return { ok: false, error: "INVALID_INPUT" };

    try {
      return { ok: true, value: output.parse(await run(parsed.data, ctx)) };
    } catch (cause) {
      const declared =
        cause instanceof CapabilityError &&
        errors.find((code) => code === cause.code);
      if (!declared) throw cause;
      return { ok: false, error: declared };
    }
  }

  return {
    ...declaration,
    async execute(rawInput, ctx) {
      const record = (outcome: string) =>
        mutates
          ? audit
              .record(ctx.db, { capability: name, actorId: ctx.actor.id, outcome })
              .catch((cause: unknown) => ctx.reportUnexpected(cause))
          : undefined;

      let result: Result<z.output<O>, E>;
      try {
        result = await check(rawInput, ctx);
      } catch (cause) {
        await record("UNEXPECTED");
        throw cause;
      }
      await record(result.ok ? "OK" : result.error);
      return result;
    },
  };
}
